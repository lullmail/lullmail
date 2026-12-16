# Sealed secrets: binding and key rotation

Everything lullmail must be able to read back but should never store in the
clear is sealed with AES-256-GCM under a subkey of `SECRET_KEY`
(`internal/app/secretbox.go`, `internal/app/credbox.go`):

| Table / column | What it holds | Bound to |
|---|---|---|
| `email_accounts.cred_ciphertext` | IMAP/JMAP password or OAuth token | owner, account, provider, username, IMAP/JMAP host and port, SMTP host and port |
| `auth_credentials.credential_ciphertext` | passkey record | owner, passkey id |
| `auth_totp.secret_ciphertext` | TOTP secret | owner |
| `push_subscriptions.subscription_ciphertext` | Web Push subscription | owner, endpoint hash |
| `outbox_jobs.payload_ciphertext`, `sent_ciphertext` | unsent mail, Sent copy | owner, job id, column |

`auth_recovery_codes.code_hash` is an HMAC under another subkey of the same
key. It can be checked but not re-keyed.

"Bound" means the binding is the GCM additional data. A bound value opens
only for the exact row it was written for. Suppose someone with write access
to the database, but not the key, changes an account's host, port, username
or SMTP host, or copies a ciphertext into another row. The credential no
longer opens. lullmail then withholds it with
`credential is not bound to this account's current host, port or username`.
It never sends the credential to the new destination.

## Binding is a deliberate, one-way step

Deploying a version with binding support changes nothing stored. It keeps
writing the unbound format, which every earlier image reads, so the deploy
can still be rolled back. Values are bound only when you run:

```sh
lullmail reseal-secrets --dry-run   # counts only, rolls back
lullmail reseal-secrets
```

The command re-seals every unbound value bound to its row in one
transaction, and records in `app_settings` that the database is bound. From
then on the server writes bound values only.

**This is the point of no return for images.** An image from before binding
cannot read bound values: sync, sending and passkey or TOTP sign-in would
fail. To go back afterwards you have to restore the database dump taken
before the reseal. Any mail synced since then is re-fetched from the
provider, but changes made in lullmail since the dump are lost.

Reseal trusts each row as it stands. Run it while the database is known to
be untampered. Afterwards, set `LULL_REQUIRE_BOUND_SECRETS=1`. The server
then refuses any unbound value, so an old ciphertext restored from a dump
into a row cannot be used. If unbound values are present, the server
refuses to start and prints how many there are; run `reseal-secrets` again.

## Rotating SECRET_KEY

Rotate when a copy of the key may have leaked: a backup or archive of the
data directory, a disk image, or a log. The old key opens every old dump, so
rotating also takes away the value of any database dump taken before it.

`rotate-secret-key` re-seals every value in the table above under a new key,
bound to its row, so it also binds. It deletes every recovery code, since an
HMAC cannot be re-keyed. Then it installs the new key.

Safety properties:

- **The commands refuse to run while a server is connected.** The server
  holds a shared advisory lock, and both commands need it exclusively.
- **The server refuses to start while a rotation is staged**
  (`DATA_DIR/secret.key.new` exists).
- **The new key is staged before the database changes and is never
  overwritten.** A staged key always wins over `--new-key-file`. If the two
  differ, the command refuses.
- **A preflight checks first.** It confirms that every value opens under the
  current or the target key before anything is written, key file included.
  If a value opens under neither (for example, an earlier rotation committed
  under a key that was then lost), nothing is written. The command tells
  you to restore that key as `DATA_DIR/secret.key.new`.
- **It is resumable.** Re-running after an interruption skips values
  already under the target key, then installs the key.
- **Neither command ever creates a key.** If no key is found they fail,
  rather than starting a fresh installation.
- **The database records which key it is sealed under** (a 4-byte
  fingerprint, the same one every sealed value already carries). A server
  configured with any other key refuses to start. This is what stops a
  server that still has the old `SECRET_KEY` pinned after a rotation.
- **The server re-reads `DATA_DIR/secret.key` after taking its lock**, so a
  rotation that finished while the server was starting does not leave it
  on the old key.
- **The server watches its lock.** A session lock can vanish without
  notice: a Postgres restart, a terminated backend, or an idle timeout. The
  server checks the lock every 30 seconds. If it was lost, the server
  re-takes it and confirms that the binding state and the key fingerprint
  did not change. Otherwise, or if it cannot re-take the lock, it exits
  non-zero so the supervisor restarts it under the current key. Every
  refused start also exits non-zero.
- **A commit whose acknowledgement is lost is reported as "may have
  committed".** Re-running the same command is always safe.

The first start of a version with the fingerprint records it, but only if
the database holds no sealed values or the configured key opens at least
one of them. With the wrong key it refuses and records nothing. If a server
refuses with "does not match" and you are **sure** the configured key is the
right one (for example, the record came from a misconfigured start),
clear the record and start again:

```sql
DELETE FROM app_settings WHERE key='secret_key_id';
```

Never do this to get past a rotation. After a rotation, "does not match"
means the server has the old key.

**Restart policy required.** Because of the lock watch, a Postgres outage
longer than a check makes the server exit instead of waiting: it cannot
re-take the lock. Run it under a restart policy (`restart:
unless-stopped`, as in `compose.yaml`, or the supervisor's equivalent), and
it comes back once Postgres does. A refused start exits non-zero for the
same reason.

### Running the commands

Run the commands with the same image, environment (`DATABASE_URL`,
`SECRET_KEY` if pinned, `DATA_DIR`), volumes and network as the app, but
with the app stopped. Go through the image's entrypoint so they run as the
app user (UID 10001) and the key file stays readable by the app. An
`exec` as root would leave a root-owned `secret.key`. With Docker, using
your own container and image names:

```sh
APP=<app container>
IMAGE=$(docker inspect -f '{{.Image}}' "$APP")   # the image ID the app runs, not a tag that may have moved
NET=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$APP" | awk '{print $1}')
# DATABASE_URL, a pinned SECRET_KEY and an overridden DATA_DIR come from the
# app's own environment, through an env file so no secret is on a command line.
appenv() { docker inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$APP" | grep -E '^(DATABASE_URL|SECRET_KEY|DATA_DIR)='; }
run() { docker run --rm -i --volumes-from "$APP" --network "$NET" --env-file <(appenv) "$IMAGE" "$@"; }
docker stop "$APP"
run reseal-secrets --dry-run
```

With the stock `compose.yaml`, `docker compose stop app` followed by
`docker compose run --rm app <command>` does the same.

### Order of operations

1. **Deploy** this version. Nothing stored changes. Check that every
   account syncs and that sign-in works. Rolling back is still possible.
2. **Back up**: take an encrypted database dump and an encrypted copy of the
   current key, and keep both off the host. They are the only way back to
   an older image, and the only way to read pre-rotation backups.
3. **Stop the app.**
4. **Bind**: `run reseal-secrets --dry-run`, then `run reseal-secrets`.
   From here on there is no image rollback.
5. **Rotate**:
   - With the key in `DATA_DIR/secret.key` (the default), run
     `run rotate-secret-key --dry-run`, then `run rotate-secret-key`. A new
     key is generated, staged, used, and installed.
   - With `SECRET_KEY` pinned in the environment, pass the new key on
     stdin, so no file has to be readable by the container user:

     ```sh
     openssl rand -hex 32 > new.key && chmod 600 new.key
     run rotate-secret-key --dry-run --new-key-file - < new.key
     run rotate-secret-key --new-key-file - < new.key
     ```

     Then set `SECRET_KEY` to that value wherever the app's environment is
     defined, and destroy `new.key`.
6. **Start the app** and sign in. The password, passkeys and TOTP keep
   working, because they are re-sealed, not replaced. **Generate new
   recovery codes** under Security.
7. **Turn on strict mode**: set `LULL_REQUIRE_BOUND_SECRETS=1` and restart.
8. **Retire the old key.** Destroy every plaintext copy. Keep only the
   encrypted copy from step 2, for as long as you keep backups taken before
   the rotation.

If a dry run reports a value it cannot open, that row was sealed under some
other key or is damaged. Reconnect that account (or remove that passkey or
push subscription) and run the dry run again.

## Rolling back the image (before step 4 only)

Images from before this change run as UID 100, not 10001. The new image
re-owns `DATA_DIR`'s entries to 10001 on its first start, and the old
image's entrypoint re-owns only the directory, not the files inside it. So
before starting an older image, give the files back to its user, running
the old image itself:

```sh
docker run --rm --volumes-from "$APP" --entrypoint sh <old image> \
  -c 'chown lull:lull /app/data/* /app/data/.[!.]* 2>/dev/null; true'
```

After step 4, rolling back means restoring the dump and the key copy from
step 2 as well.
