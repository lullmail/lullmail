package app

// Two maintenance commands over every value sealed with SECRET_KEY:
//
//	lullmail reseal-secrets [--dry-run]
//	    Re-seal every unbound value (credentials, passkeys, TOTP and push
//	    secrets written before binding was switched on; "v2:" outbox
//	    values) bound to its row, under the current key, and switch the
//	    server to writing bound values. This is the point of no return:
//	    images from before binding cannot read bound values.
//
//	lullmail rotate-secret-key [--new-key-file PATH|-] [--dry-run]
//	    Re-seal every value, bound, under a new key and install the key.
//	    Recovery codes are HMACs and cannot be re-keyed: they are deleted,
//	    and the owner generates new ones after signing in.
//
// Both refuse to run while a server is up: the server holds a shared
// advisory lock for its lifetime and the commands need it exclusively. The
// re-seal is one transaction that locks the affected tables, so either every
// row moves or none does. Neither command ever creates a key. Only counts
// are printed, never values. The runbook is docs/secret-key-rotation.md.
//
// Rotation is resumable and never loses a key. The new key is staged as
// DATA_DIR/secret.key.new before the database changes and is never
// overwritten (O_EXCL); a staged key always wins over --new-key-file. The
// server refuses to start while a staged key exists, so a rotation that
// committed but did not install its key cannot be "fixed" by a restart.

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

// secretsLockKey is the advisory lock between the server (shared, for its
// lifetime) and the maintenance commands (exclusive).
const secretsLockKey int64 = 0x6c756c6c5f736b31 // "lull_sk1"

// stagedKeyName holds a new key between the database commit and the
// install. Its presence means a rotation is unfinished.
const stagedKeyName = "secret.key.new"

// secretsBoundSetting marks that every row was bound by reseal-secrets (or a
// rotation): the server then writes bound values only.
const secretsBoundSetting = "secrets_bound"

var errSecretsLocked = errors.New("a lullmail server (or another maintenance command) is connected to this database; stop the app first")

// resealStats counts values per table: changed (re-sealed) and already current.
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

// sealedItem is one sealed value and how to write it back.
type sealedItem struct {
	table   string
	bound   bool // outbox sealBound value (else sealOwned)
	purpose string
	owner   string
	row     string
	enc     string
	key     string // $2 of update
	update  string // $1 = new value
}

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// collectSealed lists every non-empty sealed value in the database.
func collectSealed(ctx context.Context, q rowQuerier) ([]sealedItem, error) {
	var items []sealedItem
	rows, err := q.QueryContext(ctx, `SELECT `+credentialColumns+` FROM email_accounts ORDER BY mirror_account_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		c, err := scanCredRow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, sealedItem{table: "email_accounts", purpose: sealPurposeCredential, owner: c.UserID, row: c.row(),
			enc: c.Ciphertext, key: c.Account, update: `UPDATE email_accounts SET cred_ciphertext=$1 WHERE mirror_account_id=$2`})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	simple := []struct{ table, purpose, query, update string }{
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
	for _, t := range simple {
		rows, err := q.QueryContext(ctx, t.query)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			it := sealedItem{table: t.table, purpose: t.purpose, update: t.update}
			if err := rows.Scan(&it.key, &it.owner, &it.row, &it.enc); err != nil {
				rows.Close()
				return nil, err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	rows, err = q.QueryContext(ctx, `SELECT id::text, user_id::text, payload_ciphertext, sent_ciphertext FROM outbox_jobs WHERE payload_ciphertext<>'' OR sent_ciphertext<>''`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, owner, payload, sent string
		if err := rows.Scan(&id, &owner, &payload, &sent); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items,
			sealedItem{table: "outbox_jobs", bound: true, purpose: "payload", owner: owner, row: id, enc: payload, key: id,
				update: `UPDATE outbox_jobs SET payload_ciphertext=$1 WHERE id::text=$2`},
			sealedItem{table: "outbox_jobs", bound: true, purpose: "sent", owner: owner, row: id, enc: sent, key: id,
				update: `UPDATE outbox_jobs SET sent_ciphertext=$1 WHERE id::text=$2`})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := items[:0]
	for _, it := range items {
		if it.enc != "" {
			out = append(out, it)
		}
	}
	return out, nil
}

// resealer moves one value from oldCfg to newCfg, bound to its row.
type resealer struct {
	oldCfg, newCfg *Config
	rotating       bool
}

func newResealer(oldCfg, newCfg *Config) resealer {
	o, n := *oldCfg, *newCfg
	// The whole point is to read what is still unbound, and to bind it.
	o.RequireBoundSecrets, n.RequireBoundSecrets = false, false
	n.BindSecrets = true
	return resealer{oldCfg: &o, newCfg: &n, rotating: o.SecretKey != n.SecretKey}
}

// value re-seals one item. It returns "" when nothing changes.
func (r resealer) value(it sealedItem) (string, error) {
	if it.bound {
		return r.bound(it.purpose, it.owner, it.row, it.enc)
	}
	return r.owned(it.purpose, it.owner, it.row, it.enc)
}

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

// resealAll re-seals every sealed value inside tx and records that the
// database is bound.
func resealAll(ctx context.Context, tx *sql.Tx, r resealer) (resealStats, error) {
	st := resealStats{Changed: map[string]int{}, Current: map[string]int{}}
	if _, err := tx.ExecContext(ctx, `LOCK TABLE email_accounts, auth_credentials, auth_totp, push_subscriptions, outbox_jobs, auth_recovery_codes, app_settings IN EXCLUSIVE MODE`); err != nil {
		return st, err
	}
	items, err := collectSealed(ctx, tx)
	if err != nil {
		return st, err
	}
	for _, it := range items {
		next, err := r.value(it)
		if err != nil {
			return st, fmt.Errorf("%s value for owner %s: %w", it.table, it.owner, err)
		}
		if next == "" {
			st.Current[it.table]++
			continue
		}
		if _, err := tx.ExecContext(ctx, it.update, next, it.key); err != nil {
			return st, err
		}
		st.Changed[it.table]++
	}
	if r.rotating {
		res, err := tx.ExecContext(ctx, `DELETE FROM auth_recovery_codes`)
		if err != nil {
			return st, err
		}
		n, _ := res.RowsAffected()
		st.RecoveryCodes = int(n)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO app_settings (key,value) VALUES ($1,'1') ON CONFLICT (key) DO UPDATE SET value='1'`, secretsBoundSetting); err != nil {
		return st, err
	}
	return st, nil
}

// withSecretsLock runs fn on one connection holding the secrets lock
// exclusively; it refuses when a server holds it.
func withSecretsLock(ctx context.Context, db *sql.DB, fn func(*sql.Conn) error) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var ok bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, secretsLockKey).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errSecretsLocked
	}
	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, secretsLockKey)
	return fn(conn)
}

func resealConn(ctx context.Context, conn *sql.Conn, r resealer, dryRun bool) (resealStats, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return resealStats{}, err
	}
	defer tx.Rollback()
	st, err := resealAll(ctx, tx, r)
	if err != nil || dryRun {
		return st, err
	}
	return st, tx.Commit()
}

// resealDB takes the secrets lock and re-seals in one transaction.
func resealDB(ctx context.Context, db *sql.DB, r resealer, dryRun bool) (st resealStats, err error) {
	err = withSecretsLock(ctx, db, func(conn *sql.Conn) error {
		st, err = resealConn(ctx, conn, r, dryRun)
		return err
	})
	return st, err
}

// loadExistingSecretKey resolves the key for a maintenance command: the
// SECRET_KEY env or DATA_DIR/secret.key. Unlike the server it never
// generates one; a missing key is an error, not a fresh installation.
func loadExistingSecretKey(cfg *Config) (pinned bool, err error) {
	if cfg.SecretKey != "" {
		return true, validateSecretKey(cfg.SecretKey)
	}
	if cfg.DataDir == "" {
		return false, errors.New("neither SECRET_KEY nor DATA_DIR is set")
	}
	raw, err := os.ReadFile(filepath.Join(cfg.DataDir, "secret.key"))
	if errors.Is(err, os.ErrNotExist) {
		return false, errors.New("no SECRET_KEY and no DATA_DIR/secret.key; refusing to create a key (is DATA_DIR the app's volume?)")
	}
	if err != nil {
		return false, err
	}
	key := strings.TrimSpace(string(raw))
	if err := checkHexKey(key); err != nil {
		return false, fmt.Errorf("DATA_DIR/secret.key: %w", err)
	}
	cfg.SecretKey = key
	return false, nil
}

func openCommandDB(cfg *Config) (*sql.DB, error) {
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL not set")
	}
	return sql.Open("pgx", cfg.DatabaseURL)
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
	cfg := loadConfig()
	if _, err := loadExistingSecretKey(cfg); err != nil {
		return err
	}
	if cfg.DataDir != "" {
		if _, err := os.Stat(filepath.Join(cfg.DataDir, stagedKeyName)); err == nil {
			return errors.New("an unfinished key rotation is staged (DATA_DIR/" + stagedKeyName + "); finish it with rotate-secret-key first")
		}
	}
	db, err := openCommandDB(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	st, err := resealDB(ctx, db, newResealer(cfg, cfg), *dryRun)
	if err != nil {
		return fmt.Errorf("no changes committed: %w", err)
	}
	if *dryRun {
		fmt.Printf("reseal-secrets (dry run, rolled back):\n%s", st)
		return nil
	}
	fmt.Printf("reseal-secrets: every value is bound; images from before binding can no longer read them:\n%s", st)
	return nil
}

// RotateSecretKey is `lullmail rotate-secret-key`.
func RotateSecretKey(args []string) error {
	return rotateSecretKey(args, os.Stdin, os.Stdout)
}

func rotateSecretKey(args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("rotate-secret-key", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	newKeyFile := flags.String("new-key-file", "", "the new key (64 hex chars), or - to read it from stdin; generated when omitted and the key lives in DATA_DIR/secret.key")
	dryRun := flags.Bool("dry-run", false, "check every value opens and report counts, then roll back; writes no key")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	cfg := loadConfig()
	pinned, err := loadExistingSecretKey(cfg)
	if err != nil {
		return err
	}
	if pinned && *newKeyFile == "" {
		return errors.New("SECRET_KEY is pinned in the environment: pass --new-key-file (or - for stdin), then set SECRET_KEY to that value after the rotation")
	}
	staged := ""
	if !pinned {
		staged = filepath.Join(cfg.DataDir, stagedKeyName)
	}

	// Choose the target. A staged key means an earlier run may already have
	// committed under it: it is the only acceptable target.
	var requested, stagedKey string
	if *newKeyFile != "" {
		if requested, err = readKeyArg(*newKeyFile, stdin, pinned); err != nil {
			return err
		}
	}
	if staged != "" {
		raw, err := os.ReadFile(staged)
		switch {
		case err == nil:
			stagedKey = strings.TrimSpace(string(raw))
			if err := checkHexKey(stagedKey); err != nil {
				return fmt.Errorf("staged key %s is malformed (%v); it was never used if a dry run with the current key passes, so delete it and re-run", stagedKeyName, err)
			}
			if requested != "" && requested != stagedKey {
				return fmt.Errorf("an unfinished rotation is staged in DATA_DIR/%s and differs from --new-key-file; re-run without --new-key-file to finish it (the database may already be sealed under the staged key)", stagedKeyName)
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	newKey := stagedKey
	if newKey == "" {
		newKey = requested
	}
	if newKey == "" {
		b, err := randomBytes(32)
		if err != nil {
			return err
		}
		newKey = hex.EncodeToString(b)
	}
	if newKey == cfg.SecretKey {
		return errors.New("the new key equals the current key")
	}
	newCfg := *cfg
	newCfg.SecretKey = newKey
	r := newResealer(cfg, &newCfg)

	db, err := openCommandDB(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	var st resealStats
	err = withSecretsLock(ctx, db, func(conn *sql.Conn) error {
		// Preflight: every value must open under the current or the new
		// key before anything is written, key file included.
		var err error
		if st, err = resealConn(ctx, conn, r, true); err != nil {
			return fmt.Errorf("preflight: %w; some value opens under neither the current key nor the target key. Nothing was written. If an earlier rotation committed under a key that is no longer staged, restore that key as DATA_DIR/%s and re-run", err, stagedKeyName)
		}
		if *dryRun {
			return nil
		}
		if staged != "" && stagedKey == "" {
			// Durable before the database changes, and never overwritten.
			if err := writeKeyFileExcl(staged, newKey); err != nil {
				return fmt.Errorf("stage new key: %w", err)
			}
		}
		if st, err = resealConn(ctx, conn, r, false); err != nil {
			return fmt.Errorf("re-seal failed and was rolled back; the database is unchanged and the target key stays staged: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if *dryRun {
		fmt.Fprintf(stdout, "rotate-secret-key (dry run, rolled back, no key written):\n%s", st)
		return nil
	}
	fmt.Fprintf(stdout, "rotate-secret-key: database re-sealed under the new key:\n%s", st)
	if pinned {
		fmt.Fprintln(stdout, "rotate-secret-key: now set SECRET_KEY to the new key and restart; then destroy any copy of the key file")
		return nil
	}
	if err := installStagedKey(staged, filepath.Join(cfg.DataDir, "secret.key")); err != nil {
		return fmt.Errorf("the database is on the new key but installing it failed; the key stays staged in DATA_DIR/%s, re-run rotate-secret-key to finish: %w", stagedKeyName, err)
	}
	fmt.Fprintln(stdout, "rotate-secret-key: new key installed at DATA_DIR/secret.key; the old key is gone from DATA_DIR")
	return nil
}

// readKeyArg reads --new-key-file: a path, or - for stdin.
func readKeyArg(arg string, stdin io.Reader, pinned bool) (string, error) {
	var raw []byte
	var err error
	if arg == "-" {
		raw, err = io.ReadAll(io.LimitReader(stdin, 4096))
	} else {
		raw, err = os.ReadFile(arg)
	}
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(raw))
	if pinned {
		return key, validateSecretKey(key)
	}
	return key, checkHexKey(key)
}

func checkHexKey(key string) error {
	if _, err := hex.DecodeString(key); err != nil || len(key) != 64 {
		return errors.New("key must be 64 hex characters (openssl rand -hex 32)")
	}
	return nil
}

// writeKeyFileExcl creates path with the key, durably, 0600, and fails if
// it already exists.
func writeKeyFileExcl(path, key string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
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
	return syncDir(filepath.Dir(path))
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

// secretsStartup is the server's side of the contract, run once the schema
// is current. It refuses to start while a rotation is staged or a
// maintenance command holds the lock, takes the shared lock for the
// process lifetime (returned connection), reads whether binding is on, and
// enforces LULL_REQUIRE_BOUND_SECRETS with a count instead of failing
// sign-ins one by one later.
func secretsStartup(ctx context.Context, db *sql.DB, cfg *Config) (*sql.Conn, error) {
	if cfg.DataDir != "" && strings.TrimSpace(os.Getenv("SECRET_KEY")) == "" {
		if _, err := os.Stat(filepath.Join(cfg.DataDir, stagedKeyName)); err == nil {
			return nil, fmt.Errorf("an unfinished key rotation is staged in DATA_DIR/%s: run `lullmail rotate-secret-key` (no arguments) to finish it before starting the server", stagedKeyName)
		}
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var ok bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock_shared($1)`, secretsLockKey).Scan(&ok); err != nil {
		conn.Close()
		return nil, err
	}
	if !ok {
		conn.Close()
		return nil, errors.New("a secrets maintenance command (reseal-secrets or rotate-secret-key) is running against this database")
	}
	if err := secretsStartupChecks(ctx, conn, cfg); err != nil {
		releaseSecretsLock(conn)
		return nil, err
	}
	return conn, nil
}

func secretsStartupChecks(ctx context.Context, conn *sql.Conn, cfg *Config) error {
	var bound string
	err := conn.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key=$1`, secretsBoundSetting).Scan(&bound)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	cfg.BindSecrets = bound == "1"
	if !cfg.RequireBoundSecrets {
		return nil
	}
	if !cfg.BindSecrets {
		return errors.New("LULL_REQUIRE_BOUND_SECRETS is set but this database was never bound: run `lullmail reseal-secrets` first, or unset it")
	}
	unbound, err := countUnbound(ctx, conn, cfg)
	if err != nil {
		return err
	}
	if unbound > 0 {
		return fmt.Errorf("LULL_REQUIRE_BOUND_SECRETS is set but %d stored value(s) are unbound (restored from an older dump?): stop, run `lullmail reseal-secrets`, then start again", unbound)
	}
	return nil
}

// releaseSecretsLock drops the server's shared lock. Closing a *sql.Conn
// only returns it to the pool, where a session lock would live on.
func releaseSecretsLock(conn *sql.Conn) {
	conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock_shared($1)`, secretsLockKey)
	conn.Close()
}

// countUnbound counts row-owned values still in an unbound format.
func countUnbound(ctx context.Context, q rowQuerier, cfg *Config) (int, error) {
	items, err := collectSealed(ctx, q)
	if err != nil {
		return 0, err
	}
	lax := *cfg
	lax.RequireBoundSecrets = false
	n := 0
	for _, it := range items {
		if it.bound {
			continue
		}
		if _, legacy, err := openOwned(&lax, it.purpose, it.owner, it.row, it.enc); err == nil && legacy {
			n++
		}
	}
	return n, nil
}
