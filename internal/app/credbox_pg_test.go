package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neutron-build/neutron/mail"
)

func seedCredAccount(t *testing.T, p productPG, mirror, ciphertext string) {
	t.Helper()
	if _, err := p.db.ExecContext(context.Background(), `INSERT INTO email_accounts
		(user_id, mirror_account_id, provider, address, username, host, port, smtp_host, smtp_port, cred_ciphertext)
		VALUES ($1,$2,'imap','me@example.com','me@example.com','imap.example.com',993,'smtp.example.com',587,$3)`,
		p.uid, mirror, ciphertext); err != nil {
		t.Fatalf("seed account: %v", err)
	}
}

func storedCiphertext(t *testing.T, p productPG, mirror string) string {
	t.Helper()
	var c string
	if err := p.db.QueryRowContext(context.Background(), `SELECT cred_ciphertext FROM email_accounts WHERE mirror_account_id=$1`, mirror).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

// L-2: a legacy unbound credential is re-sealed bound to its row on first
// read, after which repointing the row's host (or SMTP host) at another
// server releases nothing.
func TestPGCredentialLazyBindingAndRepointRefusal(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	legacy := legacyUnversioned(t, p.cfg.SecretKey, "app-password")
	seedCredAccount(t, p, "acct-lazy", legacy)

	cred, err := p.app.Token(ctx, mail.AccountID("acct-lazy"))
	if err != nil || cred.Password != "app-password" || cred.Host != "imap.example.com" {
		t.Fatalf("legacy credential: %+v %v", cred, err)
	}
	upgraded := storedCiphertext(t, p, "acct-lazy")
	if upgraded == legacy || !strings.HasPrefix(upgraded, sealedV3Prefix) {
		t.Fatal("legacy credential was not re-sealed on read")
	}
	row, err := loadCredRow(ctx, p.db, "acct-lazy")
	if err != nil {
		t.Fatal(err)
	}
	if _, isLegacy, err := openCredential(p.cfg, row.credBinding, upgraded); err != nil || isLegacy {
		t.Fatalf("re-sealed credential is not bound to its row: legacy=%v %v", isLegacy, err)
	}
	if sender, _, ok := p.app.SMTPFor(ctx, mail.AccountID("acct-lazy")); !ok || sender == nil {
		t.Fatal("SMTP sender should resolve for the untouched row")
	}

	// An attacker with database write access repoints the account.
	if _, err := p.db.ExecContext(ctx, `UPDATE email_accounts SET host='mail.attacker.example' WHERE mirror_account_id='acct-lazy'`); err != nil {
		t.Fatal(err)
	}
	if cred, err := p.app.Token(ctx, mail.AccountID("acct-lazy")); !errors.Is(err, errCredentialBinding) || cred.Password != "" {
		t.Fatalf("repointed IMAP host must not get the password: %+v %v", cred, err)
	}
	if _, err := p.db.ExecContext(ctx, `UPDATE email_accounts SET host='imap.example.com', smtp_host='smtp.attacker.example' WHERE mirror_account_id='acct-lazy'`); err != nil {
		t.Fatal(err)
	}
	if sender, _, ok := p.app.SMTPFor(ctx, mail.AccountID("acct-lazy")); ok || sender != nil {
		t.Fatal("repointed SMTP host must not get a sender")
	}

	// Swapping a bound ciphertext into another row fails too.
	seedCredAccount2 := func(mirror string) {
		if _, err := p.db.ExecContext(ctx, `INSERT INTO email_accounts
			(user_id, mirror_account_id, provider, address, username, host, port, smtp_host, smtp_port, cred_ciphertext)
			VALUES ($1,$2,'imap','other@example.com','other@example.com','imap.example.com',993,'smtp.example.com',587,$3)`,
			p.uid, mirror, upgraded); err != nil {
			t.Fatal(err)
		}
	}
	seedCredAccount2("acct-swap")
	if _, err := p.app.Token(ctx, mail.AccountID("acct-swap")); !errors.Is(err, errCredentialBinding) {
		t.Fatalf("copied ciphertext must not open in another row: %v", err)
	}
}

// reseal-secrets upgrades every unbound secret in one pass, after which
// strict mode accepts the data; rotate-secret-key moves everything to a
// new key and retires recovery codes.
func TestPGResealAndRotate(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	seedCredAccount(t, p, "acct-a", legacyUnversioned(t, p.cfg.SecretKey, "pw-a"))
	totp, _ := sealSecret(p.cfg, "JBSWY3DPEHPK3PXP")
	passkey, _ := sealSecret(p.cfg, `{"id":"x"}`)
	push, _ := sealSecret(p.cfg, `{"endpoint":"https://push.example/1"}`)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := p.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO auth_totp(user_id,secret_ciphertext,enabled_at) VALUES ($1,$2,now())`, p.uid, totp)
	mustExec(`INSERT INTO auth_credentials(id,user_id,credential_ciphertext) VALUES ('pk1',$1,$2)`, p.uid, passkey)
	mustExec(`INSERT INTO push_subscriptions(endpoint_hash,user_id,subscription_ciphertext) VALUES ('eh1',$1,$2)`, p.uid, push)
	mustExec(`INSERT INTO auth_recovery_codes(user_id,code_hash) VALUES ($1,'h1'),($1,'h2')`, p.uid)

	// Dry run changes nothing.
	st, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), true)
	if err != nil || st.Changed["email_accounts"] != 1 || st.Changed["auth_totp"] != 1 {
		t.Fatalf("dry run: %+v %v", st, err)
	}
	if storedCiphertext(t, p, "acct-a") == "" || strings.HasPrefix(storedCiphertext(t, p, "acct-a"), sealedV3Prefix) {
		t.Fatal("dry run wrote")
	}

	st, err = resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"email_accounts", "auth_credentials", "auth_totp", "push_subscriptions"} {
		if st.Changed[table] != 1 {
			t.Fatalf("%s not re-sealed: %+v", table, st)
		}
	}
	strict := *p.cfg
	strict.RequireBoundSecrets = true
	p.app.cfg = &strict
	if cred, err := p.app.Token(ctx, mail.AccountID("acct-a")); err != nil || cred.Password != "pw-a" {
		t.Fatalf("strict mode after reseal: %v", err)
	}
	if st, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false); err != nil || st.Changed["email_accounts"] != 0 || st.Current["email_accounts"] != 1 {
		t.Fatalf("second reseal should be a no-op: %+v %v", st, err)
	}

	// Rotate.
	newCfg := *p.cfg
	newCfg.SecretKey = strings.Repeat("9f", 32)
	st, err = resealDB(ctx, p.db, newResealer(p.cfg, &newCfg), false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Changed["email_accounts"] != 1 || st.RecoveryCodes != 2 {
		t.Fatalf("rotation: %+v", st)
	}
	if _, err := p.app.Token(ctx, mail.AccountID("acct-a")); !errors.Is(err, errSealedKeyUnavailable) {
		t.Fatalf("old key must no longer open rotated data: %v", err)
	}
	p.app.cfg = &newCfg
	if cred, err := p.app.Token(ctx, mail.AccountID("acct-a")); err != nil || cred.Password != "pw-a" {
		t.Fatalf("new key: %v", err)
	}
	var sealedTOTP string
	if err := p.db.QueryRowContext(ctx, `SELECT secret_ciphertext FROM auth_totp WHERE user_id=$1`, p.uid).Scan(&sealedTOTP); err != nil {
		t.Fatal(err)
	}
	if got, legacy, err := openOwned(&newCfg, sealPurposeTOTP, p.uid, "", sealedTOTP); err != nil || legacy || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("rotated TOTP: %v %v", legacy, err)
	}
	// Interrupted-run recovery: running the same rotation again is a no-op.
	if st, err := resealDB(ctx, p.db, newResealer(p.cfg, &newCfg), false); err != nil || st.Changed["email_accounts"] != 0 {
		t.Fatalf("re-run of rotation: %+v %v", st, err)
	}
}

// The rotate-secret-key command stages, re-seals and installs the key file,
// leaving nothing of the old key in DATA_DIR.
func TestPGRotateSecretKeyCommandInstallsKey(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	dir := t.TempDir()
	oldKey := strings.Repeat("ab", 32)
	if err := os.WriteFile(filepath.Join(dir, "secret.key"), []byte(oldKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	seedCredAccount(t, p, "acct-cmd", legacyUnversioned(t, oldKey, "pw"))
	t.Setenv("DATABASE_URL", testDatabaseURL(t))
	t.Setenv("DATA_DIR", dir)
	t.Setenv("SECRET_KEY", "")

	if err := RotateSecretKey([]string{"--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, stagedKeyName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry run staged a key: %v", err)
	}
	if err := RotateSecretKey(nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	newKey := strings.TrimSpace(string(raw))
	if newKey == oldKey || checkHexKey(newKey) != nil {
		t.Fatal("secret.key was not replaced by a fresh 64-hex key")
	}
	info, _ := os.Stat(filepath.Join(dir, "secret.key"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("secret.key mode %v", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(dir, stagedKeyName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged key left behind: %v", err)
	}
	p.app.cfg = &Config{SecretKey: newKey}
	if cred, err := p.app.Token(ctx, mail.AccountID("acct-cmd")); err != nil || cred.Password != "pw" {
		t.Fatalf("credential under the installed key: %v", err)
	}

	// Interrupted after the commit: the staged key is reused and installed.
	staged := strings.Repeat("7e", 32)
	if err := os.WriteFile(filepath.Join(dir, stagedKeyName), []byte(staged+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resealDB(ctx, p.db, newResealer(&Config{SecretKey: newKey}, &Config{SecretKey: staged}), false); err != nil {
		t.Fatal(err)
	}
	if err := RotateSecretKey(nil); err != nil {
		t.Fatalf("finishing an interrupted rotation: %v", err)
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "secret.key"))
	if strings.TrimSpace(string(raw)) != staged {
		t.Fatal("interrupted rotation did not install the staged key")
	}
}
