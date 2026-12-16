package app

// Row-bound sealing for secrets that live in a table row: mail-account
// credentials, passkeys, TOTP secrets and push subscriptions.
//
// Credentials used to be sealed with sealSecret, which binds them to nothing:
// anyone able to write the database (without SECRET_KEY) could repoint
// email_accounts.host at a server they control, or swap ciphertexts between
// rows, and the next sync would unseal the password and send it there in
// LOGIN. A credential is now sealed with additional data naming the owner,
// the account row, and every field that decides where the secret is sent
// (provider, IMAP/JMAP host and port, username, SMTP host and port). If any
// of them changes the ciphertext no longer authenticates, so the secret is
// never released toward a destination it was not stored for.
//
// Binding is switched on deliberately, not by deploying: until
// `lullmail reseal-secrets` (or rotate-secret-key) has run, new values are
// still written in the unbound format, so an older image can read everything
// and the deploy can be rolled back. The reseal run binds every existing row
// in one transaction and records app_settings secrets_bound=1; from then on
// the server writes bound values only (cfg.BindSecrets) and there is no
// image rollback. LULL_REQUIRE_BOUND_SECRETS=1 then refuses every unbound
// value, so an old unbound ciphertext restored from a dump cannot be planted.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Purposes for sealOwned/openOwned. Changing one orphans what it sealed.
const (
	sealPurposeCredential = "credential"
	sealPurposePasskey    = "passkey"
	sealPurposeTOTP       = "totp"
	sealPurposePush       = "push"
)

// errUnboundRefused: the value is in an unbound (pre-binding) format and
// LULL_REQUIRE_BOUND_SECRETS is set.
var errUnboundRefused = errors.New("sealed value is not bound to its row and LULL_REQUIRE_BOUND_SECRETS is set; run `lullmail reseal-secrets` or reconnect")

// errCredentialBinding: the credential does not authenticate for this
// account's current host, port, username or owner. The secret is withheld.
var errCredentialBinding = fmt.Errorf("%w: credential is not bound to this account's current host, port or username; refusing to use it (reconnect the account)", errSealedInvalid)

// credBinding is everything a mail credential is bound to.
type credBinding struct {
	UserID   string
	Account  string // mirror_account_id
	Provider string
	Username string
	Host     string
	Port     int
	SMTPHost string
	SMTPPort int
}

// row renders the binding as the "row" component of the bound additional
// data. Fields are NUL-separated, and NUL cannot occur in a Postgres text
// value, so no two distinct bindings render the same.
func (b credBinding) row() string {
	return strings.Join([]string{
		b.Account, b.Provider, b.Username,
		b.Host, strconv.Itoa(b.Port),
		b.SMTPHost, strconv.Itoa(b.SMTPPort),
	}, "\x00")
}

// sealOwned seals a secret bound to (purpose, owner, row) once binding is
// on (cfg.BindSecrets). Before that it writes the unbound format, which
// every earlier image reads; openOwned accepts both.
func sealOwned(cfg *Config, purpose, owner, row, plaintext string) (string, error) {
	if cfg != nil && !cfg.BindSecrets {
		return sealSecret(cfg, plaintext)
	}
	return sealBound(cfg, purpose, owner, row, plaintext)
}

// openOwned opens a value sealed by sealOwned. A value written before row
// binding (sealSecret output or the unversioned legacy format) is still
// accepted unless cfg.RequireBoundSecrets; legacy reports that case so the
// caller can re-seal it. A bound value whose binding does not match never
// falls back to the unbound reading.
func openOwned(cfg *Config, purpose, owner, row, encoded string) (plain string, legacy bool, err error) {
	if encoded == "" {
		return "", false, nil
	}
	if cfg == nil || cfg.SecretKey == "" {
		return "", false, errNoSecretKey
	}
	if strings.HasPrefix(encoded, sealedV3Prefix) {
		plain, err = openV3(cfg, sealAADv3(purpose, owner, row), encoded)
		if err == nil {
			return plain, false, nil
		}
		if errors.Is(err, errSealedKeyUnavailable) {
			return "", false, err
		}
		// Same key, wrong additional data: either an unbound v3 value or a
		// bound value for some other row/destination. Only the former opens.
		unbound, uerr := openV3(cfg, unboundAAD, encoded)
		if uerr != nil {
			return "", false, err
		}
		if cfg.RequireBoundSecrets {
			return "", false, errUnboundRefused
		}
		return unbound, true, nil
	}
	if strings.HasPrefix(encoded, sealedV2Prefix) {
		// v2 was only ever written by sealBound for the outbox.
		return "", false, fmt.Errorf("%w: not a %s value", errSealedInvalid, purpose)
	}
	if cfg.RequireBoundSecrets {
		return "", false, errUnboundRefused
	}
	plain, err = openSecret(cfg, encoded)
	if err != nil {
		return "", false, err
	}
	return plain, true, nil
}

func sealCredential(cfg *Config, b credBinding, plaintext string) (string, error) {
	return sealOwned(cfg, sealPurposeCredential, b.UserID, b.row(), plaintext)
}

func openCredential(cfg *Config, b credBinding, encoded string) (string, bool, error) {
	plain, legacy, err := openOwned(cfg, sealPurposeCredential, b.UserID, b.row(), encoded)
	if err != nil && errors.Is(err, errSealedInvalid) && !errors.Is(err, errCredentialBinding) {
		err = errCredentialBinding
	}
	return plain, legacy, err
}

// credentialColumns selects a credRow, in scanCredRow order.
const credentialColumns = `user_id::text, mirror_account_id, provider, address, username, host, port, smtp_host, smtp_port, cred_ciphertext`

type credRow struct {
	credBinding
	Address    string
	Ciphertext string
}

type rowScanner interface{ Scan(dest ...any) error }

func scanCredRow(s rowScanner) (credRow, error) {
	var c credRow
	err := s.Scan(&c.UserID, &c.Account, &c.Provider, &c.Address, &c.Username, &c.Host, &c.Port, &c.SMTPHost, &c.SMTPPort, &c.Ciphertext)
	return c, err
}

func loadCredRow(ctx context.Context, q queryRower, account string) (credRow, error) {
	return scanCredRow(q.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM email_accounts WHERE mirror_account_id=$1`, account))
}

// openAccountCredential unseals the row's credential. A bound credential
// opens only for the destination it was sealed for. An unbound one is
// accepted as is (unless LULL_REQUIRE_BOUND_SECRETS): binding happens in
// `lullmail reseal-secrets`, never as a side effect of a read, so reading
// never makes a deploy one-way.
func (a *App) openAccountCredential(_ context.Context, c credRow) (string, error) {
	plain, _, err := openCredential(a.config(), c.credBinding, c.Ciphertext)
	return plain, err
}
