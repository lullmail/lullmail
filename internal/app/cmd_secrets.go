package app

// Two maintenance commands over every value sealed with SECRET_KEY:
//
//	lullmail reseal-secrets [--dry-run]
//	    Re-seal everything still in an unbound format (pre-binding
//	    credentials, passkeys, TOTP and push secrets; "v2:" outbox values)
//	    bound to its row, under the current key.
//
//	lullmail rotate-secret-key [--new-key-file PATH] [--dry-run]
//	    Re-seal every value under a new key and install it. Recovery codes
//	    are HMACs and cannot be re-keyed: they are deleted, and the owner
//	    generates new ones after signing in.
//
// Both run in one transaction that locks the affected tables, so either
// every row moves or none does. Stop the app first. Both are idempotent: a
// rotation interrupted after its commit (key staged but not yet installed)
// is finished by running it again. Only counts are printed, never values.
// The runbook is docs/secret-key-rotation.md.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// resealStats counts rows per table: changed (re-sealed) and already current.
type resealStats struct {
	Changed map[string]int
	Current map[string]int
	// RecoveryCodes is the number of recovery codes deleted by a rotation.
	RecoveryCodes int
}

func (s resealStats) String() string {
	var b strings.Builder
	for _, t := range resealTables {
		fmt.Fprintf(&b, "  %-26s re-sealed %d, already current %d\n", t, s.Changed[t], s.Current[t])
	}
	if s.RecoveryCodes > 0 {
		fmt.Fprintf(&b, "  %-26s deleted %d (owners must generate new ones)\n", "auth_recovery_codes", s.RecoveryCodes)
	}
	return b.String()
}

var resealTables = []string{"email_accounts", "auth_credentials", "auth_totp", "push_subscriptions", "outbox_jobs"}

// resealer moves one value from oldCfg to newCfg, bound to its row.
type resealer struct {
	oldCfg, newCfg *Config
	rotating       bool
}

func newResealer(oldCfg, newCfg *Config) resealer {
	o, n := *oldCfg, *newCfg
	// The whole point is to read what is still unbound.
	o.RequireBoundSecrets, n.RequireBoundSecrets = false, false
	return resealer{oldCfg: &o, newCfg: &n, rotating: o.SecretKey != n.SecretKey}
}

// owned re-seals a sealOwned value. It returns "" when nothing changes.
func (r resealer) owned(purpose, owner, row, enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	if r.rotating {
		if _, legacy, err := openOwned(r.newCfg, purpose, owner, row, enc); err == nil && !legacy {
			return "", nil // already moved by an earlier, interrupted run
		}
	}
	plain, legacy, err := openOwned(r.oldCfg, purpose, owner, row, enc)
	if err != nil {
		return "", err
	}
	if !r.rotating && !legacy {
		return "", nil
	}
	return sealOwned(r.newCfg, purpose, owner, row, plain)
}

// bound re-seals an outbox (sealBound) value.
func (r resealer) bound(purpose, owner, row, enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	if r.rotating {
		if _, err := openBound(r.newCfg, purpose, owner, row, enc); err == nil {
			return "", nil
		}
	} else if strings.HasPrefix(enc, sealedV3Prefix) {
		return "", nil
	}
	plain, err := openBound(r.oldCfg, purpose, owner, row, enc)
	if err != nil {
		return "", err
	}
	return sealBound(r.newCfg, purpose, owner, row, plain)
}

// resealAll re-seals every sealed column inside tx.
func resealAll(ctx context.Context, tx *sql.Tx, r resealer) (resealStats, error) {
	st := resealStats{Changed: map[string]int{}, Current: map[string]int{}}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE email_accounts, auth_credentials, auth_totp, push_subscriptions, outbox_jobs, auth_recovery_codes IN EXCLUSIVE MODE`); err != nil {
		return st, err
	}
	count := func(table string, changed bool) {
		if changed {
			st.Changed[table]++
		} else {
			st.Current[table]++
		}
	}

	// email_accounts: credentials bound to their destination.
	rows, err := tx.QueryContext(ctx, `SELECT `+credentialColumns+` FROM email_accounts ORDER BY mirror_account_id`)
	if err != nil {
		return st, err
	}
	var creds []credRow
	for rows.Next() {
		c, err := scanCredRow(rows)
		if err != nil {
			rows.Close()
			return st, err
		}
		creds = append(creds, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}
	for _, c := range creds {
		next, err := r.owned(sealPurposeCredential, c.UserID, c.row(), c.Ciphertext)
		if err != nil {
			return st, fmt.Errorf("email account %s: %w", c.Account, err)
		}
		if next != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE email_accounts SET cred_ciphertext=$1 WHERE mirror_account_id=$2`, next, c.Account); err != nil {
				return st, err
			}
		}
		count("email_accounts", next != "")
	}

	type ownedRow struct{ key, owner, row, enc string }
	collect := func(query string) ([]ownedRow, error) {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []ownedRow
		for rows.Next() {
			var o ownedRow
			if err := rows.Scan(&o.key, &o.owner, &o.row, &o.enc); err != nil {
				return nil, err
			}
			out = append(out, o)
		}
		return out, rows.Err()
	}
	owned := []struct {
		table, purpose, query, update string
	}{
		{"auth_credentials", sealPurposePasskey,
			`SELECT id, user_id::text, id, credential_ciphertext FROM auth_credentials`,
			`UPDATE auth_credentials SET credential_ciphertext=$1 WHERE id=$2`},
		{"auth_totp", sealPurposeTOTP,
			`SELECT user_id::text, user_id::text, '', secret_ciphertext FROM auth_totp`,
			`UPDATE auth_totp SET secret_ciphertext=$1 WHERE user_id::text=$2`},
		{"push_subscriptions", sealPurposePush,
			`SELECT endpoint_hash, user_id::text, endpoint_hash, subscription_ciphertext FROM push_subscriptions`,
			`UPDATE push_subscriptions SET subscription_ciphertext=$1 WHERE endpoint_hash=$2`},
	}
	for _, t := range owned {
		list, err := collect(t.query)
		if err != nil {
			return st, err
		}
		for _, o := range list {
			next, err := r.owned(t.purpose, o.owner, o.row, o.enc)
			if err != nil {
				return st, fmt.Errorf("%s row for owner %s: %w", t.table, o.owner, err)
			}
			if next != "" {
				if _, err := tx.ExecContext(ctx, t.update, next, o.key); err != nil {
					return st, err
				}
			}
			count(t.table, next != "")
		}
	}

	// outbox_jobs: bound to (purpose, owner, job id) already; moved, not upgraded.
	type job struct{ id, owner, payload, sent string }
	rows, err = tx.QueryContext(ctx, `SELECT id::text, user_id::text, payload_ciphertext, sent_ciphertext FROM outbox_jobs WHERE payload_ciphertext<>'' OR sent_ciphertext<>''`)
	if err != nil {
		return st, err
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.owner, &j.payload, &j.sent); err != nil {
			rows.Close()
			return st, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return st, err
	}
	for _, j := range jobs {
		payload, err := r.bound("payload", j.owner, j.id, j.payload)
		if err != nil {
			return st, fmt.Errorf("outbox job %s payload: %w", j.id, err)
		}
		sent, err := r.bound("sent", j.owner, j.id, j.sent)
		if err != nil {
			return st, fmt.Errorf("outbox job %s sent copy: %w", j.id, err)
		}
		if payload != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE outbox_jobs SET payload_ciphertext=$1 WHERE id::text=$2`, payload, j.id); err != nil {
				return st, err
			}
		}
		if sent != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE outbox_jobs SET sent_ciphertext=$1 WHERE id::text=$2`, sent, j.id); err != nil {
				return st, err
			}
		}
		count("outbox_jobs", payload != "" || sent != "")
	}

	if r.rotating {
		res, err := tx.ExecContext(ctx, `DELETE FROM auth_recovery_codes`)
		if err != nil {
			return st, err
		}
		n, _ := res.RowsAffected()
		st.RecoveryCodes = int(n)
	}
	return st, nil
}

// runReseal opens the database and runs resealAll in one transaction.
func runReseal(ctx context.Context, dbURL string, r resealer, dryRun bool) (resealStats, error) {
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return resealStats{}, err
	}
	defer db.Close()
	return resealDB(ctx, db, r, dryRun)
}

func resealDB(ctx context.Context, db *sql.DB, r resealer, dryRun bool) (resealStats, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return resealStats{}, err
	}
	defer tx.Rollback()
	st, err := resealAll(ctx, tx, r)
	if err != nil {
		return st, err
	}
	if dryRun {
		return st, nil
	}
	return st, tx.Commit()
}

func secretCommandConfig() (*Config, error) {
	cfg := loadConfig()
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL not set")
	}
	if err := resolveSecretKey(cfg); err != nil {
		return nil, fmt.Errorf("resolve secret key: %w", err)
	}
	if cfg.SecretKey == "" {
		return nil, errors.New("no SECRET_KEY and no DATA_DIR/secret.key")
	}
	return cfg, nil
}

// ResealSecrets is `lullmail reseal-secrets`.
func ResealSecrets(args []string) error {
	flags := flag.NewFlagSet("reseal-secrets", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	dryRun := flags.Bool("dry-run", false, "report what would change, then roll back")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	cfg, err := secretCommandConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	st, err := runReseal(ctx, cfg.DatabaseURL, newResealer(cfg, cfg), *dryRun)
	if err != nil {
		return err
	}
	verb := "done"
	if *dryRun {
		verb = "dry run, rolled back"
	}
	fmt.Printf("reseal-secrets (%s):\n%s", verb, st)
	return nil
}

// stagedKeyName holds a new key between the database commit and the
// install, so an interrupted rotation can be finished by re-running it.
const stagedKeyName = "secret.key.new"

// RotateSecretKey is `lullmail rotate-secret-key`.
func RotateSecretKey(args []string) error {
	flags := flag.NewFlagSet("rotate-secret-key", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	newKeyFile := flags.String("new-key-file", "", "file holding the new key (64 hex chars); generated when omitted and the key lives in DATA_DIR/secret.key")
	dryRun := flags.Bool("dry-run", false, "check every value opens and report counts, then roll back; installs nothing")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	pinned := strings.TrimSpace(os.Getenv("SECRET_KEY")) != ""
	cfg, err := secretCommandConfig()
	if err != nil {
		return err
	}
	if pinned && *newKeyFile == "" {
		return errors.New("SECRET_KEY is pinned in the environment: pass --new-key-file, then set SECRET_KEY to that value after the rotation")
	}
	if !pinned && cfg.DataDir == "" {
		return errors.New("DATA_DIR is not set")
	}
	staged := filepath.Join(cfg.DataDir, stagedKeyName)

	newKey, err := chooseNewKey(*newKeyFile, staged, pinned)
	if err != nil {
		return err
	}
	if newKey == cfg.SecretKey {
		return errors.New("the new key equals the current key")
	}
	if !pinned && !*dryRun {
		// Stage before touching the database: once rows are sealed under
		// the new key, the key must already be durable.
		if err := writeKeyFile(staged, newKey); err != nil {
			return fmt.Errorf("stage new key: %w", err)
		}
	}
	newCfg := *cfg
	newCfg.SecretKey = newKey

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	st, err := runReseal(ctx, cfg.DatabaseURL, newResealer(cfg, &newCfg), *dryRun)
	if err != nil {
		return fmt.Errorf("nothing changed (transaction rolled back): %w", err)
	}
	if *dryRun {
		fmt.Printf("rotate-secret-key (dry run, rolled back, no key written):\n%s", st)
		return nil
	}
	fmt.Printf("rotate-secret-key: database re-sealed under the new key:\n%s", st)
	if pinned {
		fmt.Println("rotate-secret-key: now set SECRET_KEY to the contents of", *newKeyFile, "and restart; then delete that file")
		return nil
	}
	if err := installStagedKey(staged, filepath.Join(cfg.DataDir, "secret.key")); err != nil {
		return fmt.Errorf("database is on the new key but installing it failed (re-run rotate-secret-key to finish): %w", err)
	}
	fmt.Println("rotate-secret-key: new key installed at DATA_DIR/secret.key; the old key is gone from DATA_DIR")
	return nil
}

// chooseNewKey picks the rotation target: an explicit file, a key staged
// by an interrupted run, or a fresh random key.
func chooseNewKey(explicit, staged string, pinned bool) (string, error) {
	if explicit != "" {
		raw, err := os.ReadFile(explicit)
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(string(raw))
		if pinned {
			return key, validateSecretKey(key)
		}
		return key, checkHexKey(key)
	}
	if raw, err := os.ReadFile(staged); err == nil {
		key := strings.TrimSpace(string(raw))
		return key, checkHexKey(key)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	b, err := randomBytes(32)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func checkHexKey(key string) error {
	if _, err := hex.DecodeString(key); err != nil || len(key) != 64 {
		return errors.New("new key must be 64 hex characters (openssl rand -hex 32)")
	}
	return nil
}

// writeKeyFile writes key durably with 0600, replacing any previous file.
func writeKeyFile(path, key string) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".lullmail-secret-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := io.WriteString(f, key+"\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return syncDir(dir)
}

// installStagedKey atomically replaces secret.key with the staged key.
func installStagedKey(staged, live string) error {
	if err := os.Rename(staged, live); err != nil {
		return err
	}
	return syncDir(filepath.Dir(live))
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
