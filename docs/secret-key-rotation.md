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
key; it can be checked but not re-keyed.

"Bound" means the binding is the GCM additional data. A sealed value only
opens for the exact row it was written for. If someone with write access to
the database (but not the key) changes an account's host, port, username or
SMTP host, or copies a ciphertext into another row, the credential no longer
opens. lullmail then withholds it and reports
`credential is not bound to this account's current host, port or username`.
It does not send the password to the new destination.

## Upgrading values written before binding

Before binding, credentials, passkeys, TOTP and push secrets were sealed
unbound (the unversioned format, or `v3:` with fixed additional data). They
still open, and they are upgraded two ways:

- **Lazily:** a mail credential is re-sealed bound to its row the first time
  it is read (sync, send). Passkeys re-seal on their next use. OAuth tokens
  re-seal on their next refresh.
- **All at once:**

  ```sh
  lullmail reseal-secrets --dry-run   # counts only, rolls back
  lullmail reseal-secrets
  ```

  The command runs in one transaction. If any value fails to open, it aborts
  and changes nothing, and prints the table and owner (never the value).

Upgrading trusts the row as it stands. Run the bulk command while the
database is known to be untampered. Once it reports zero values to re-seal,
set `LULL_REQUIRE_BOUND_SECRETS=1`. From then on lullmail refuses any
unbound value, so an old ciphertext restored from a dump into a row cannot be
used.

## Rotating SECRET_KEY

Rotate when a copy of the key may have leaked: a backup or archive of the data
directory, a disk image, or a log. The old key opens every old dump, so
rotation also retires the value of any database dump taken before it.

`rotate-secret-key` re-seals every value in the table above under a new key,
bound to its row. It deletes every recovery code, because an HMAC cannot be
re-keyed. Then it installs the new key. Everything happens in one
transaction that locks the affected tables.

1. **Back up first.** Take a fresh database dump and a copy of the current
   key, encrypted and kept off the host. Without the old key you cannot
   restore those backups.
2. **Stop the app.** Leave the database running.
3. **Dry run:** the command opens every value and reports counts, then rolls
   back and writes nothing.

   ```sh
   docker compose run --rm app rotate-secret-key --dry-run
   ```
4. **Rotate.**
   - When the key lives in `DATA_DIR/secret.key` (the default), the command
     generates the new key itself:

     ```sh
     docker compose run --rm app rotate-secret-key
     ```

     It stages the new key as `DATA_DIR/secret.key.new` (0600) before it
     touches the database. Then it commits the re-seal and renames the
     staged file over `secret.key`. If it is interrupted after the commit,
     run the same command again: values already under the staged key are
     skipped, and the key is installed.
   - When `SECRET_KEY` is pinned in the environment, the command needs the
     new key as a file:

     ```sh
     openssl rand -hex 32 > new.key && chmod 600 new.key
     docker compose run --rm -v "$PWD/new.key:/run/new.key:ro" app \
       rotate-secret-key --new-key-file /run/new.key
     ```

     Then set `SECRET_KEY` to that value and delete `new.key`.
5. **Start the app.** Sign in. Passkeys and the password still work. TOTP
   still works too, since its secret was re-sealed, not replaced.
   **Generate new recovery codes** under Settings → Security.
6. **Retire the old key.** Destroy every plaintext copy of the old key.
   Keep only the encrypted backup copy from step 1, for as long as you keep
   backups taken before the rotation.

If the dry run reports a value it cannot open, that row was sealed under
some other key or is damaged. Reconnect that account (or remove that passkey
or push subscription) and run the dry run again.

Run the command through the image's entrypoint, as above, so it runs as the
app user and the new key file is owned by that user. An exec as root would
leave a root-owned `secret.key` that the app cannot read.
