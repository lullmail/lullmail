package app

// The server's half of the sealed-secrets contract (cmd_secrets.go has the
// maintenance commands).
//
// Two independent guards keep a server from sealing under a key the
// database no longer uses:
//
//  1. A shared advisory lock, held for the process lifetime, that the
//     maintenance commands need exclusively. A session lock can vanish
//     without notice (Postgres restart, pg_terminate_backend, an idle
//     timeout), so a watchdog checks it every secretsWatchInterval. On loss
//     it re-takes the lock and re-reads the database's sealing state; if
//     the state changed meanwhile, or the lock cannot be re-taken, the
//     process exits non-zero and the supervisor restarts it under the
//     current key.
//  2. The sealing-key fingerprint (sealKeyID, already embedded in every v3
//     value) stored in app_settings. Every reseal or rotation records it,
//     and a server whose key does not match refuses to start. This also
//     covers a pinned SECRET_KEY, where no staged file exists.

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// secretKeyIDSetting holds the fingerprint of the key the database is
// sealed under.
const secretKeyIDSetting = "secret_key_id"

var secretsWatchInterval = 30 * time.Second

// secretsGuardExit ends the process when the guard can no longer vouch for
// the key. A variable so tests can observe it.
var secretsGuardExit = func(err error) {
	log.Printf("app: %v — exiting so the supervisor restarts under the current key", err)
	os.Exit(1)
}

func keyFingerprint(cfg *Config) string {
	id := sealKeyID(cfg)
	return hex.EncodeToString(id[:])
}

// secretsGuard holds the shared lock and remembers the sealing state the
// process started with.
type secretsGuard struct {
	db          *sql.DB
	conn        *sql.Conn
	bound       bool
	fingerprint string
}

func takeSharedSecretsLock(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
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
	return conn, nil
}

// readSealingState reads secrets_bound and the stored key fingerprint.
func readSealingState(ctx context.Context, q queryRower) (bound bool, fingerprint string, err error) {
	var v string
	err = q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key=$1`, secretsBoundSetting).Scan(&v)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, "", err
	}
	bound = v == "1"
	err = q.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key=$1`, secretKeyIDSetting).Scan(&fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return bound, fingerprint, err
}

// secretsStartup runs once the schema is current. Under the shared lock it
// re-reads the key file (a rotation may have installed a new key since the
// key was first loaded), refuses while a rotation is staged, records or
// checks the key fingerprint, reads whether binding is on, and enforces
// LULL_REQUIRE_BOUND_SECRETS with a count.
func secretsStartup(ctx context.Context, db *sql.DB, cfg *Config) (*secretsGuard, error) {
	conn, err := takeSharedSecretsLock(ctx, db)
	if err != nil {
		return nil, err
	}
	g := &secretsGuard{db: db, conn: conn}
	if err := g.startupChecks(ctx, cfg); err != nil {
		g.release()
		return nil, err
	}
	return g, nil
}

func (g *secretsGuard) startupChecks(ctx context.Context, cfg *Config) error {
	pinned := strings.TrimSpace(os.Getenv("SECRET_KEY")) != ""
	if !pinned && cfg.DataDir != "" {
		raw, err := os.ReadFile(filepath.Join(cfg.DataDir, "secret.key"))
		if err == nil {
			key := strings.TrimSpace(string(raw))
			if err := checkHexKey(key); err != nil {
				return fmt.Errorf("DATA_DIR/secret.key: %w", err)
			}
			cfg.SecretKey = key
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		staged := filepath.Join(cfg.DataDir, stagedKeyName)
		if raw, err := os.ReadFile(staged); err == nil {
			if strings.TrimSpace(string(raw)) == cfg.SecretKey {
				if err := os.Remove(staged); err != nil {
					return err
				}
				log.Printf("app: removed DATA_DIR/%s: identical to the installed key (a finished rotation)", stagedKeyName)
			} else {
				return fmt.Errorf("an unfinished key rotation is staged in DATA_DIR/%s: run `lullmail rotate-secret-key` (no arguments) to finish it before starting the server", stagedKeyName)
			}
		}
	}
	if cfg.SecretKey == "" {
		return errNoSecretKey
	}
	mine := keyFingerprint(cfg)
	_, stored, err := readSealingState(ctx, g.conn)
	if err != nil {
		return err
	}
	if stored == "" {
		// The first server of an installation (or the first since
		// upgrading) records its key, but only a key that demonstrably
		// opens what is stored: recording a wrong key would lock out the
		// right one.
		if err := keyOpensStoredValues(ctx, g.conn, cfg); err != nil {
			return err
		}
		if _, err := g.conn.ExecContext(ctx, `INSERT INTO app_settings (key,value) VALUES ($1,$2) ON CONFLICT (key) DO NOTHING`, secretKeyIDSetting, mine); err != nil {
			return err
		}
	}
	bound, stored, err := readSealingState(ctx, g.conn)
	if err != nil {
		return err
	}
	if stored != mine {
		return fmt.Errorf("SECRET_KEY does not match the key this database is sealed under (stored fingerprint %s, configured key %s): a rotation installed another key, or the wrong key is configured. Only if you are sure the configured key is the right one, clear the record with `DELETE FROM app_settings WHERE key='%s'` and start again", stored, mine, secretKeyIDSetting)
	}
	cfg.BindSecrets = bound
	g.bound, g.fingerprint = bound, stored
	if !cfg.RequireBoundSecrets {
		return nil
	}
	if !cfg.BindSecrets {
		return errors.New("LULL_REQUIRE_BOUND_SECRETS is set but this database was never bound: run `lullmail reseal-secrets` first, or unset it")
	}
	unbound, err := countUnbound(ctx, g.conn, cfg)
	if err != nil {
		return err
	}
	if unbound > 0 {
		return fmt.Errorf("LULL_REQUIRE_BOUND_SECRETS is set but %d stored value(s) are unbound (restored from an older dump?): stop, run `lullmail reseal-secrets`, then start again", unbound)
	}
	return nil
}

// keyOpensStoredValues succeeds when the database holds no sealed values,
// or when at least one of them opens under cfg's key.
func keyOpensStoredValues(ctx context.Context, q rowQuerier, cfg *Config) error {
	items, err := collectSealed(ctx, q)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	lax := *cfg
	lax.RequireBoundSecrets = false
	for _, it := range items {
		var err error
		if it.bound {
			_, err = openBound(&lax, it.purpose, it.owner, it.row, it.enc)
		} else {
			_, _, err = openOwned(&lax, it.purpose, it.owner, it.row, it.enc)
		}
		if err == nil {
			return nil
		}
	}
	return fmt.Errorf("SECRET_KEY opens none of the %d sealed values in this database: the wrong key is configured (check SECRET_KEY, or that DATA_DIR is the app's volume holding the original secret.key). Nothing was recorded", len(items))
}

// lockHeld reports whether this guard's backend still holds the shared lock.
func (g *secretsGuard) lockHeld(ctx context.Context) (bool, error) {
	var held bool
	// A bigint advisory key appears in pg_locks split into two 32-bit
	// halves: classid (high) and objid (low), with objsubid 1.
	key := uint64(secretsLockKey)
	err := g.conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks
		WHERE locktype='advisory' AND pid=pg_backend_pid() AND granted AND mode='ShareLock'
		  AND classid=$1 AND objid=$2 AND objsubid=1)`,
		int64(key>>32), int64(key&0xffffffff)).Scan(&held)
	return held, err
}

// check verifies the lock. When it was lost it re-takes it and confirms the
// sealing state did not change in between; any failure is fatal for the
// process (secretsGuardExit).
func (g *secretsGuard) check(ctx context.Context) error {
	if held, err := g.lockHeld(ctx); err == nil && held {
		return nil
	}
	g.conn.Close()
	conn, err := takeSharedSecretsLock(ctx, g.db)
	if err != nil {
		return fmt.Errorf("secrets lock lost and not re-taken: %w", err)
	}
	g.conn = conn
	bound, fingerprint, err := readSealingState(ctx, conn)
	if err != nil {
		g.release()
		return fmt.Errorf("secrets lock re-taken but sealing state unreadable: %w", err)
	}
	if bound != g.bound || fingerprint != g.fingerprint {
		// The process is about to exit; do not keep a command waiting.
		g.release()
		return errors.New("secrets lock was lost and the database's sealing state changed meanwhile (reseal or key rotation)")
	}
	log.Println("app: secrets lock was lost and has been re-taken; sealing state unchanged")
	return nil
}

// watch runs check every secretsWatchInterval until ctx ends.
func (g *secretsGuard) watch(ctx context.Context) {
	t := time.NewTicker(secretsWatchInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := g.check(cctx)
		cancel()
		if err != nil && ctx.Err() == nil {
			secretsGuardExit(err)
			return
		}
	}
}

// release drops the shared lock. Closing a *sql.Conn only returns it to
// the pool, where a session lock would live on.
func (g *secretsGuard) release() {
	g.conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock_shared($1)`, secretsLockKey)
	g.conn.Close()
}
