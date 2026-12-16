package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neutron-build/neutron/mail"
)

func seedCredAccount(t *testing.T, p productPG, mirror, address, ciphertext string) {
	t.Helper()
	if _, err := p.db.ExecContext(context.Background(), `INSERT INTO email_accounts
		(user_id, mirror_account_id, provider, address, username, host, port, smtp_host, smtp_port, cred_ciphertext)
		VALUES ($1,$2,'imap',$3,$3,'imap.example.com',993,'smtp.example.com',587,$4)`,
		p.uid, mirror, address, ciphertext); err != nil {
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

// startSecrets runs the server's startup check against the product
// database and releases its lock at the end of the test.
func startSecrets(t *testing.T, p productPG, cfg *Config) (*sql.Conn, error) {
	t.Helper()
	conn, err := secretsStartup(context.Background(), p.db, cfg)
	if conn != nil {
		t.Cleanup(func() { releaseSecretsLock(conn) })
	}
	return conn, err
}

// L-2 and the 2026-12 review: reads never re-seal (the deploy stays
// reversible); reseal-secrets binds every row and switches the server to
// bound writes; after that a repointed host or SMTP host, or a ciphertext
// copied to another row, releases nothing.
func TestPGBindingIsExplicitAndRefusesRepoint(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	legacy := legacyUnversioned(t, p.cfg.SecretKey, "app-password")
	seedCredAccount(t, p, "acct-1", "me@example.com", legacy)

	server, err := startSecrets(t, p, p.cfg)
	if err != nil || p.cfg.BindSecrets {
		t.Fatalf("fresh database: bind=%v %v", p.cfg.BindSecrets, err)
	}
	cred, err := p.app.Token(ctx, mail.AccountID("acct-1"))
	if err != nil || cred.Password != "app-password" {
		t.Fatalf("legacy credential: %v", err)
	}
	if storedCiphertext(t, p, "acct-1") != legacy {
		t.Fatal("a read re-sealed the credential: the deploy would no longer roll back")
	}

	releaseSecretsLock(server) // the app stops before the reseal
	st, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false)
	if err != nil || st.Changed["email_accounts"] != 1 {
		t.Fatalf("reseal: %+v %v", st, err)
	}
	if _, err := startSecrets(t, p, p.cfg); err != nil || !p.cfg.BindSecrets {
		t.Fatalf("after reseal the server must write bound: bind=%v %v", p.cfg.BindSecrets, err)
	}
	bound := storedCiphertext(t, p, "acct-1")
	row, _ := loadCredRow(ctx, p.db, "acct-1")
	if _, isLegacy, err := openCredential(p.cfg, row.credBinding, bound); err != nil || isLegacy {
		t.Fatalf("resealed credential is not bound: %v %v", isLegacy, err)
	}
	if sender, _, ok := p.app.SMTPFor(ctx, mail.AccountID("acct-1")); !ok || sender == nil {
		t.Fatal("SMTP sender should resolve for the untouched row")
	}

	if _, err := p.db.ExecContext(ctx, `UPDATE email_accounts SET host='mail.attacker.example' WHERE mirror_account_id='acct-1'`); err != nil {
		t.Fatal(err)
	}
	if cred, err := p.app.Token(ctx, mail.AccountID("acct-1")); !errors.Is(err, errCredentialBinding) || cred.Password != "" {
		t.Fatalf("repointed IMAP host must not get the password: %v", err)
	}
	if _, err := p.db.ExecContext(ctx, `UPDATE email_accounts SET host='imap.example.com', smtp_host='smtp.attacker.example' WHERE mirror_account_id='acct-1'`); err != nil {
		t.Fatal(err)
	}
	if sender, _, ok := p.app.SMTPFor(ctx, mail.AccountID("acct-1")); ok || sender != nil {
		t.Fatal("repointed SMTP host must not get a sender")
	}
	seedCredAccount(t, p, "acct-swap", "other@example.com", bound)
	if _, err := p.app.Token(ctx, mail.AccountID("acct-swap")); !errors.Is(err, errCredentialBinding) {
		t.Fatalf("copied ciphertext must not open in another row: %v", err)
	}
}

// reseal-secrets upgrades every unbound secret in one pass; rotation moves
// everything to a new key and retires recovery codes.
func TestPGResealAndRotate(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	seedCredAccount(t, p, "acct-a", "me@example.com", legacyUnversioned(t, p.cfg.SecretKey, "pw-a"))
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

	st, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), true)
	if err != nil || st.Changed["email_accounts"] != 1 || st.Changed["auth_totp"] != 1 {
		t.Fatalf("dry run: %+v %v", st, err)
	}
	if strings.HasPrefix(storedCiphertext(t, p, "acct-a"), sealedV3Prefix) {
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
	if st, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false); err != nil || st.Changed["email_accounts"] != 0 {
		t.Fatalf("second reseal should be a no-op: %+v %v", st, err)
	}

	newCfg := *p.cfg
	newCfg.SecretKey = strings.Repeat("9f", 32)
	st, err = resealDB(ctx, p.db, newResealer(p.cfg, &newCfg), false)
	if err != nil || st.Changed["email_accounts"] != 1 || st.RecoveryCodes != 2 {
		t.Fatalf("rotation: %+v %v", st, err)
	}
	if _, err := p.app.Token(ctx, mail.AccountID("acct-a")); !errors.Is(err, errSealedKeyUnavailable) {
		t.Fatalf("old key must no longer open rotated data: %v", err)
	}
	p.app.cfg = &newCfg
	if cred, err := p.app.Token(ctx, mail.AccountID("acct-a")); err != nil || cred.Password != "pw-a" {
		t.Fatalf("new key: %v", err)
	}
	if st, err := resealDB(ctx, p.db, newResealer(p.cfg, &newCfg), false); err != nil || st.Changed["email_accounts"] != 0 {
		t.Fatalf("re-run of rotation: %+v %v", st, err)
	}
}

// The server and the maintenance commands exclude each other, a staged
// rotation blocks startup, and strict mode fails at startup with a count.
func TestPGSecretsStartupGates(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	seedCredAccount(t, p, "acct-a", "me@example.com", legacyUnversioned(t, p.cfg.SecretKey, "pw"))

	server, err := startSecrets(t, p, p.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false); !errors.Is(err, errSecretsLocked) {
		t.Fatalf("reseal while a server runs must refuse: %v", err)
	}
	// A second server (deploy cutover) shares the lock.
	second, err := startSecrets(t, p, p.cfg)
	if err != nil {
		t.Fatalf("second server: %v", err)
	}
	releaseSecretsLock(server)
	releaseSecretsLock(second)

	// A maintenance command holding the lock blocks startup.
	locked := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- withSecretsLock(ctx, p.db, func(*sql.Conn) error { close(locked); <-release; return nil })
	}()
	select {
	case <-locked:
	case err := <-done:
		t.Fatalf("maintenance lock after every server stopped: %v", err)
	}
	if _, err := startSecrets(t, p, p.cfg); err == nil || !strings.Contains(err.Error(), "maintenance command") {
		t.Fatalf("startup during a maintenance command: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	staged := *p.cfg
	staged.DataDir = dir
	os.WriteFile(filepath.Join(dir, stagedKeyName), []byte(strings.Repeat("7e", 32)), 0o600)
	t.Setenv("SECRET_KEY", "")
	if _, err := startSecrets(t, p, &staged); err == nil || !strings.Contains(err.Error(), "unfinished key rotation") {
		t.Fatalf("startup with a staged key: %v", err)
	}

	strict := *p.cfg
	strict.RequireBoundSecrets = true
	if _, err := startSecrets(t, p, &strict); err == nil || !strings.Contains(err.Error(), "never bound") {
		t.Fatalf("strict on an unbound database: %v", err)
	}
}

func TestPGStrictStartupCountsUnboundValues(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	seedCredAccount(t, p, "acct-a", "me@example.com", legacyUnversioned(t, p.cfg.SecretKey, "pw"))
	if _, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false); err != nil {
		t.Fatal(err)
	}
	// An unbound value restored from an older dump.
	seedCredAccount(t, p, "acct-b", "b@example.com", legacyUnversioned(t, p.cfg.SecretKey, "pw"))
	strict := *p.cfg
	strict.RequireBoundSecrets = true
	if _, err := startSecrets(t, p, &strict); err == nil || !strings.Contains(err.Error(), "1 stored value(s) are unbound") {
		t.Fatalf("strict startup with an unbound value: %v", err)
	}
	if _, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false); err != nil {
		t.Fatal(err)
	}
	if _, err := startSecrets(t, p, &strict); err != nil {
		t.Fatalf("strict startup after reseal: %v", err)
	}
}

// rotateEnv points the command at the test database and a DATA_DIR holding
// key.
func rotateEnv(t *testing.T, key string) string {
	t.Helper()
	dir := t.TempDir()
	if key != "" {
		if err := os.WriteFile(filepath.Join(dir, "secret.key"), []byte(key+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("DATABASE_URL", testDatabaseURL(t))
	t.Setenv("DATA_DIR", dir)
	t.Setenv("SECRET_KEY", "")
	return dir
}

func readKey(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

func credOpensUnder(t *testing.T, p productPG, key, mirror string) bool {
	t.Helper()
	p.app.cfg = &Config{SecretKey: key}
	cred, err := p.app.Token(context.Background(), mail.AccountID(mirror))
	return err == nil && cred.Password == "pw"
}

// The command stages, re-seals and installs the key file, leaving nothing
// of the old key in DATA_DIR.
func TestPGRotateSecretKeyCommandInstallsKey(t *testing.T) {
	p := newProductPG(t)
	oldKey := strings.Repeat("ab", 32)
	dir := rotateEnv(t, oldKey)
	seedCredAccount(t, p, "acct-cmd", "me@example.com", legacyUnversioned(t, oldKey, "pw"))

	if err := rotateSecretKey([]string{"--dry-run"}, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, stagedKeyName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry run staged a key: %v", err)
	}
	if err := rotateSecretKey(nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	newKey := readKey(t, filepath.Join(dir, "secret.key"))
	if newKey == oldKey || checkHexKey(newKey) != nil {
		t.Fatal("secret.key was not replaced by a fresh 64-hex key")
	}
	if info, _ := os.Stat(filepath.Join(dir, "secret.key")); info.Mode().Perm() != 0o600 {
		t.Fatalf("secret.key mode %v", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(dir, stagedKeyName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged key left behind: %v", err)
	}
	if !credOpensUnder(t, p, newKey, "acct-cmd") {
		t.Fatal("credential does not open under the installed key")
	}
}

// The reviewer's data-loss path: a rotation committed under its staged key
// but did not install it. Re-running with a different --new-key-file must
// refuse without touching the staged key; re-running plainly finishes it.
func TestPGRotateResumesAndNeverOverwritesAStagedKey(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	oldKey := strings.Repeat("ab", 32)
	dir := rotateEnv(t, oldKey)
	seedCredAccount(t, p, "acct-cmd", "me@example.com", legacyUnversioned(t, oldKey, "pw"))

	stagedKey := strings.Repeat("7e", 32)
	stagedPath := filepath.Join(dir, stagedKeyName)
	if err := writeKeyFileExcl(stagedPath, stagedKey); err != nil {
		t.Fatal(err)
	}
	if writeKeyFileExcl(stagedPath, strings.Repeat("11", 32)) == nil {
		t.Fatal("a staged key was overwritten")
	}
	// Interrupted after the commit, before the install.
	if _, err := resealDB(ctx, p.db, newResealer(&Config{SecretKey: oldKey}, &Config{SecretKey: stagedKey}), false); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other.key")
	os.WriteFile(other, []byte(strings.Repeat("22", 32)), 0o600)
	err := rotateSecretKey([]string{"--new-key-file", other}, nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "unfinished rotation is staged") {
		t.Fatalf("a different --new-key-file over a staged rotation must refuse: %v", err)
	}
	if readKey(t, stagedPath) != stagedKey {
		t.Fatal("the staged key was overwritten: every secret would be lost")
	}
	if !credOpensUnder(t, p, stagedKey, "acct-cmd") {
		t.Fatal("refused run changed the database")
	}
	// The same key via --new-key-file is fine, and so is a plain re-run.
	same := filepath.Join(t.TempDir(), "same.key")
	os.WriteFile(same, []byte(stagedKey), 0o600)
	if err := rotateSecretKey([]string{"--new-key-file", same}, nil, io.Discard); err != nil {
		t.Fatalf("finishing the staged rotation: %v", err)
	}
	if readKey(t, filepath.Join(dir, "secret.key")) != stagedKey {
		t.Fatal("the staged key was not installed")
	}
	if !credOpensUnder(t, p, stagedKey, "acct-cmd") {
		t.Fatal("credential does not open under the installed key")
	}
}

// If the staged key was lost after a commit, the command must not stage a
// fresh one over a database it cannot read: the preflight refuses and
// writes nothing.
func TestPGRotateRefusesWhenTheDatabaseIsUnderAnUnknownKey(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	oldKey := strings.Repeat("ab", 32)
	dir := rotateEnv(t, oldKey)
	seedCredAccount(t, p, "acct-cmd", "me@example.com", legacyUnversioned(t, oldKey, "pw"))
	lost := strings.Repeat("7e", 32)
	if _, err := resealDB(ctx, p.db, newResealer(&Config{SecretKey: oldKey}, &Config{SecretKey: lost}), false); err != nil {
		t.Fatal(err)
	}
	err := rotateSecretKey(nil, nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Nothing was written") {
		t.Fatalf("rotation over an unknown key must refuse: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, stagedKeyName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a key was staged over an unreadable database")
	}
	if readKey(t, filepath.Join(dir, "secret.key")) != oldKey {
		t.Fatal("secret.key changed")
	}
	// Restoring the lost key as the staged key lets the run finish.
	if err := writeKeyFileExcl(filepath.Join(dir, stagedKeyName), lost); err != nil {
		t.Fatal(err)
	}
	if err := rotateSecretKey(nil, nil, io.Discard); err != nil {
		t.Fatalf("resume with the restored key: %v", err)
	}
	if !credOpensUnder(t, p, lost, "acct-cmd") {
		t.Fatal("credential does not open after the resumed rotation")
	}
}

// A pinned key rotates from stdin; the maintenance commands never create a
// key when none exists.
func TestPGRotatePinnedFromStdinAndNoKeyCreation(t *testing.T) {
	p := newProductPG(t)
	oldKey := strings.Repeat("ab", 32)
	rotateEnv(t, "")
	t.Setenv("SECRET_KEY", oldKey)
	seedCredAccount(t, p, "acct-cmd", "me@example.com", legacyUnversioned(t, oldKey, "pw"))
	newKey := strings.Repeat("5c", 32)
	if err := rotateSecretKey([]string{"--new-key-file", "-"}, bytes.NewBufferString(newKey+"\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if !credOpensUnder(t, p, newKey, "acct-cmd") {
		t.Fatal("pinned rotation from stdin did not re-seal")
	}

	dir := rotateEnv(t, "")
	if err := ResealSecrets(nil); err == nil || !strings.Contains(err.Error(), "refusing to create a key") {
		t.Fatalf("reseal without a key: %v", err)
	}
	if err := rotateSecretKey(nil, nil, io.Discard); err == nil {
		t.Fatal("rotate without a key must fail")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("a maintenance command created %v in DATA_DIR", entries)
	}
}
