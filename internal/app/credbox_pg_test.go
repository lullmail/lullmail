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
	"time"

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
func startSecrets(t *testing.T, p productPG, cfg *Config) (*secretsGuard, error) {
	t.Helper()
	g, err := secretsStartup(context.Background(), p.db, cfg)
	if g != nil {
		t.Cleanup(g.release)
	}
	return g, err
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

	server.release() // the app stops before the reseal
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
	server.release()
	second.release()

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
	// A server still configured with the old pinned key must refuse: no
	// staged file exists in pinned mode, the fingerprint is the guard.
	if _, err := startSecrets(t, p, &Config{SecretKey: oldKey}); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("server with the pre-rotation pinned key: %v", err)
	}
	t.Setenv("SECRET_KEY", newKey)
	if _, err := startSecrets(t, p, &Config{SecretKey: newKey}); err != nil {
		t.Fatalf("server with the new pinned key: %v", err)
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

// A rotation that installs a new key between the server loading its key and
// taking the lock: the server re-reads the key file under the lock and
// starts on the new key instead of sealing under the old one.
func TestPGServerRereadsTheKeyUnderTheLock(t *testing.T) {
	p := newProductPG(t)
	oldKey := strings.Repeat("ab", 32)
	dir := rotateEnv(t, oldKey)
	seedCredAccount(t, p, "acct-cmd", "me@example.com", legacyUnversioned(t, oldKey, "pw"))
	loaded := &Config{SecretKey: oldKey, DataDir: dir} // loaded before the rotation
	if err := rotateSecretKey(nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	installed := readKey(t, filepath.Join(dir, "secret.key"))
	if _, err := startSecrets(t, p, loaded); err != nil {
		t.Fatalf("startup after a concurrent rotation: %v", err)
	}
	if loaded.SecretKey != installed || !loaded.BindSecrets {
		t.Fatal("the server kept the pre-rotation key")
	}
}

// A staged file identical to the installed key is a finished rotation: the
// command removes it and says so; so does the server at startup.
func TestPGStagedKeyEqualToTheInstalledKeyIsRemoved(t *testing.T) {
	p := newProductPG(t)
	key := strings.Repeat("ab", 32)
	dir := rotateEnv(t, key)
	staged := filepath.Join(dir, stagedKeyName)
	if err := writeKeyFileExcl(staged, key); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := rotateSecretKey(nil, nil, &out); err != nil || !strings.Contains(out.String(), "removed") {
		t.Fatalf("stale staged key: %v %q", err, out.String())
	}
	if _, err := os.Stat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale staged key kept")
	}
	if readKey(t, filepath.Join(dir, "secret.key")) != key {
		t.Fatal("secret.key changed")
	}
	if err := writeKeyFileExcl(staged, key); err != nil {
		t.Fatal(err)
	}
	if _, err := startSecrets(t, p, &Config{SecretKey: key, DataDir: dir}); err != nil {
		t.Fatalf("server with a stale staged key: %v", err)
	}
	if _, err := os.Stat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("server kept the stale staged key")
	}
}

func backendPID(t *testing.T, g *secretsGuard) int {
	t.Helper()
	var pid int
	if err := g.conn.QueryRowContext(context.Background(), `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

func terminate(t *testing.T, p productPG, pid int) {
	t.Helper()
	var ok bool
	if err := p.db.QueryRowContext(context.Background(), `SELECT pg_terminate_backend($1)`, pid).Scan(&ok); err != nil || !ok {
		t.Fatalf("terminate backend %d: %v %v", pid, ok, err)
	}
	// Termination is a signal; wait until the backend (and its locks) is gone.
	for i := 0; i < 200; i++ {
		var alive bool
		if err := p.db.QueryRowContext(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1)`, pid).Scan(&alive); err == nil && !alive {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("backend %d did not exit", pid)
}

// The lock can vanish (here: pg_terminate_backend). The watchdog re-takes
// it when nothing changed; when a reseal or rotation ran in the gap, or the
// lock cannot be re-taken, it reports a fatal error.
func TestPGSecretsGuardSurvivesOrStopsAfterLosingTheLock(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	seedCredAccount(t, p, "acct-a", "me@example.com", legacyUnversioned(t, p.cfg.SecretKey, "pw"))
	g, err := startSecrets(t, p, p.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.check(ctx); err != nil {
		t.Fatalf("healthy guard: %v", err)
	}

	terminate(t, p, backendPID(t, g))
	if err := g.check(ctx); err != nil {
		t.Fatalf("lost lock with unchanged state must be re-taken: %v", err)
	}
	if held, err := g.lockHeld(ctx); err != nil || !held {
		t.Fatalf("lock not held after re-take: %v %v", held, err)
	}

	// Lost while a maintenance command holds it: cannot be re-taken.
	terminate(t, p, backendPID(t, g))
	locked, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- withSecretsLock(ctx, p.db, func(*sql.Conn) error { close(locked); <-release; return nil })
	}()
	<-locked
	if err := g.check(ctx); err == nil || !strings.Contains(err.Error(), "not re-taken") {
		t.Fatalf("lock held by a command: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	// Lost, and a reseal committed in the gap: the state changed.
	g2, err := startSecrets(t, p, p.cfg)
	if err != nil {
		t.Fatal(err)
	}
	terminate(t, p, backendPID(t, g2))
	if _, err := resealDB(ctx, p.db, newResealer(p.cfg, p.cfg), false); err != nil {
		t.Fatalf("reseal while the only server lost its lock: %v", err)
	}
	if err := g2.check(ctx); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("state changed while the lock was lost: %v", err)
	}

	// The watch loop turns a failed check into an exit.
	g3, err := startSecrets(t, p, p.cfg)
	if err != nil {
		t.Fatal(err)
	}
	newCfg := *p.cfg
	newCfg.SecretKey = strings.Repeat("9f", 32)
	terminate(t, p, backendPID(t, g3))
	if _, err := resealDB(ctx, p.db, newResealer(p.cfg, &newCfg), false); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	oldExit, oldInterval := secretsGuardExit, secretsWatchInterval
	secretsGuardExit, secretsWatchInterval = func(err error) { exited <- err }, 10*time.Millisecond
	t.Cleanup(func() { secretsGuardExit, secretsWatchInterval = oldExit, oldInterval })
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go g3.watch(wctx)
	select {
	case err := <-exited:
		if !strings.Contains(err.Error(), "changed") {
			t.Fatalf("exit reason: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watchdog did not stop the process after a rotation in the gap")
	}
	// And a fresh start with the old key is refused by the fingerprint.
	if _, err := startSecrets(t, p, p.cfg); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("restart with the pre-rotation key: %v", err)
	}
}

// The fingerprint recorded on the first start of this version must be the
// right key's: a wrong key with sealed data present is refused and records
// nothing; a fresh database records the key; the mismatch error names the
// recovery.
func TestPGFirstStartRecordsOnlyAKeyThatOpensTheData(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	if _, err := startSecrets(t, p, p.cfg); err != nil {
		t.Fatalf("fresh database: %v", err)
	}
	_, stored, err := readSealingState(ctx, p.db)
	if err != nil || stored != keyFingerprint(p.cfg) {
		t.Fatalf("fresh database must record the key: %q %v", stored, err)
	}

	p2 := newProductPG(t)
	seedCredAccount(t, p2, "acct-a", "me@example.com", legacyUnversioned(t, p2.cfg.SecretKey, "pw"))
	wrong := &Config{SecretKey: strings.Repeat("ee", 32)}
	if _, err := startSecrets(t, p2, wrong); err == nil || !strings.Contains(err.Error(), "opens none of the 1 sealed values") {
		t.Fatalf("wrong key on first start: %v", err)
	}
	if _, stored, _ := readSealingState(ctx, p2.db); stored != "" {
		t.Fatalf("a wrong key was recorded: %q", stored)
	}
	if _, err := startSecrets(t, p2, p2.cfg); err != nil {
		t.Fatalf("the right key after a refused wrong one: %v", err)
	}
	if _, err := startSecrets(t, p2, wrong); err == nil || !strings.Contains(err.Error(), "DELETE FROM app_settings WHERE key='secret_key_id'") {
		t.Fatalf("mismatch must name the recovery: %v", err)
	}
}
