package app

import (
	"crypto/rand"
	"database/sql/driver"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func testBinding() credBinding {
	return credBinding{
		UserID: "11111111-2222-3333-4444-555555555555", Account: "acct-1", Provider: "imap",
		Username: "me@example.com", Host: "imap.example.com", Port: 993,
		SMTPHost: "smtp.example.com", SMTPPort: 587,
	}
}

// legacyUnversioned seals the way the oldest credential format did:
// base64(nonce | AES-GCM(SHA-256(key), plaintext)), no additional data.
func legacyUnversioned(t *testing.T, key, plaintext string) string {
	t.Helper()
	gcm := legacyGCMFor(t, key)
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(gcm.Seal(append([]byte{}, nonce...), nonce, []byte(plaintext), nil))
}

// L-2 (2026-12 audit): a credential opens only for the destination it was
// stored for. Repointing any field that decides where the password goes, or
// moving the ciphertext to another row or owner, withholds the secret.
func TestCredentialIsBoundToItsDestination(t *testing.T) {
	cfg := &Config{SecretKey: strings.Repeat("ab", 32), BindSecrets: true}
	b := testBinding()
	sealed, err := sealCredential(cfg, b, "app-password")
	if err != nil {
		t.Fatal(err)
	}
	got, legacy, err := openCredential(cfg, b, sealed)
	if err != nil || legacy || got != "app-password" {
		t.Fatalf("round trip: %q legacy=%v %v", got, legacy, err)
	}
	mutations := map[string]func(*credBinding){
		"host":      func(c *credBinding) { c.Host = "evil.example.net" },
		"port":      func(c *credBinding) { c.Port = 143 },
		"username":  func(c *credBinding) { c.Username = "attacker" },
		"smtp host": func(c *credBinding) { c.SMTPHost = "evil.example.net" },
		"smtp port": func(c *credBinding) { c.SMTPPort = 25 },
		"provider":  func(c *credBinding) { c.Provider = "jmap" },
		"account":   func(c *credBinding) { c.Account = "acct-2" },
		"owner":     func(c *credBinding) { c.UserID = "99999999-2222-3333-4444-555555555555" },
		// Field boundaries are unambiguous.
		"shifted": func(c *credBinding) { c.Host, c.Port = "imap.example.com\x00993", 0 },
	}
	for name, mutate := range mutations {
		other := b
		mutate(&other)
		plain, legacy, err := openCredential(cfg, other, sealed)
		if !errors.Is(err, errCredentialBinding) || plain != "" || legacy {
			t.Errorf("%s changed: got %q legacy=%v err=%v, want errCredentialBinding", name, plain, legacy, err)
		}
	}
	if _, _, err := openCredential(&Config{SecretKey: strings.Repeat("cd", 32), BindSecrets: true}, b, sealed); !errors.Is(err, errSealedKeyUnavailable) {
		t.Fatalf("another key must report the key, not the binding: %v", err)
	}
}

// Credentials written before binding still open (and say so, so the caller
// re-seals them) until LULL_REQUIRE_BOUND_SECRETS is set.
func TestUnboundCredentialsOpenAsLegacyUntilRefused(t *testing.T) {
	cfg := &Config{SecretKey: strings.Repeat("ab", 32), BindSecrets: true}
	b := testBinding()
	v3unbound, err := sealSecret(cfg, "v3-password")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ enc, want string }{
		"unversioned": {legacyUnversioned(t, cfg.SecretKey, "old-password"), "old-password"},
		"v3 unbound":  {v3unbound, "v3-password"},
	}
	for name, c := range cases {
		got, legacy, err := openCredential(cfg, b, c.enc)
		if err != nil || !legacy || got != c.want {
			t.Fatalf("%s: %q legacy=%v %v", name, got, legacy, err)
		}
		strict := *cfg
		strict.RequireBoundSecrets = true
		if got, _, err := openCredential(&strict, b, c.enc); !errors.Is(err, errUnboundRefused) || got != "" {
			t.Fatalf("%s under LULL_REQUIRE_BOUND_SECRETS: %q %v", name, got, err)
		}
	}
	strict := *cfg
	strict.RequireBoundSecrets = true
	bound, _ := sealCredential(cfg, b, "pw")
	if got, _, err := openCredential(&strict, b, bound); err != nil || got != "pw" {
		t.Fatalf("bound values open in strict mode: %q %v", got, err)
	}
}

// A value bound to another purpose or row never falls back to the unbound
// reading, and outbox (v2) values are not credentials.
func TestOpenOwnedDoesNotCrossPurposes(t *testing.T) {
	cfg := &Config{SecretKey: strings.Repeat("ab", 32), BindSecrets: true}
	totp, _ := sealOwned(cfg, sealPurposeTOTP, "u1", "", "JBSWY3DP")
	if _, _, err := openOwned(cfg, sealPurposePasskey, "u1", "", totp); !errors.Is(err, errSealedInvalid) {
		t.Fatalf("TOTP value opened as a passkey: %v", err)
	}
	if _, _, err := openOwned(cfg, sealPurposeTOTP, "u2", "", totp); !errors.Is(err, errSealedInvalid) {
		t.Fatalf("TOTP value opened for another owner: %v", err)
	}
	payload, _ := sealBound(cfg, "payload", "u1", "job", "draft")
	if _, _, err := openOwned(cfg, sealPurposeCredential, "u1", "job", payload); !errors.Is(err, errSealedInvalid) {
		t.Fatalf("outbox payload opened as a credential: %v", err)
	}
	if got, legacy, err := openOwned(cfg, sealPurposeTOTP, "u1", "", ""); got != "" || legacy || err != nil {
		t.Fatalf("empty value: %q %v %v", got, legacy, err)
	}
}

// Until reseal-secrets switches binding on, every write stays in the format
// images from before binding read, so the deploy can be rolled back
// (2026-12 review).
func TestUnboundWritesUntilBindingIsSwitchedOn(t *testing.T) {
	cfg := &Config{SecretKey: strings.Repeat("ab", 32)}
	b := testBinding()
	cred, err := sealCredential(cfg, b, "pw")
	if err != nil {
		t.Fatal(err)
	}
	totp, err := sealOwned(cfg, sealPurposeTOTP, "u1", "", "JBSWY3DP")
	if err != nil {
		t.Fatal(err)
	}
	for name, enc := range map[string]string{"credential": cred, "totp": totp} {
		if _, err := openSecret(cfg, enc); err != nil {
			t.Fatalf("%s written before binding must open the pre-binding way: %v", name, err)
		}
	}
	if got, legacy, err := openCredential(cfg, b, cred); err != nil || !legacy || got != "pw" {
		t.Fatalf("unbound credential through the bound reader: %q %v %v", got, legacy, err)
	}
}

// The resealer behind reseal-secrets and rotate-secret-key.
func TestResealerUpgradesAndRotates(t *testing.T) {
	oldCfg := &Config{SecretKey: strings.Repeat("ab", 32), RequireBoundSecrets: true}
	newCfg := &Config{SecretKey: strings.Repeat("cd", 32)}
	b := testBinding()
	legacy := legacyUnversioned(t, oldCfg.SecretKey, "pw")

	// reseal-secrets: same key, unbound -> bound; bound left alone.
	up := newResealer(oldCfg, oldCfg)
	next, err := up.owned(sealPurposeCredential, b.UserID, b.row(), legacy)
	if err != nil || next == "" {
		t.Fatalf("upgrade: %q %v", next, err)
	}
	if got, isLegacy, err := openCredential(oldCfg, b, next); err != nil || isLegacy || got != "pw" {
		t.Fatalf("upgraded value: %q %v %v", got, isLegacy, err)
	}
	if again, err := up.owned(sealPurposeCredential, b.UserID, b.row(), next); err != nil || again != "" {
		t.Fatalf("bound value re-sealed again: %q %v", again, err)
	}

	// rotate-secret-key: any format under the old key -> bound under the new.
	rot := newResealer(oldCfg, newCfg)
	for _, enc := range []string{legacy, next} {
		moved, err := rot.owned(sealPurposeCredential, b.UserID, b.row(), enc)
		if err != nil || moved == "" {
			t.Fatalf("rotate: %q %v", moved, err)
		}
		if got, isLegacy, err := openCredential(newCfg, b, moved); err != nil || isLegacy || got != "pw" {
			t.Fatalf("rotated value under new key: %q %v %v", got, isLegacy, err)
		}
		if _, _, err := openCredential(oldCfg, b, moved); !errors.Is(err, errSealedKeyUnavailable) {
			t.Fatalf("rotated value must not open under the old key: %v", err)
		}
		// Re-running an interrupted rotation leaves moved values alone.
		if again, err := rot.owned(sealPurposeCredential, b.UserID, b.row(), moved); err != nil || again != "" {
			t.Fatalf("second rotation pass: %q %v", again, err)
		}
	}

	payload, _ := sealBound(oldCfg, "payload", "u1", "job", "draft")
	moved, err := rot.bound("payload", "u1", "job", payload)
	if err != nil || moved == "" {
		t.Fatalf("rotate outbox: %q %v", moved, err)
	}
	if got, err := openBound(newCfg, "payload", "u1", "job", moved); err != nil || got != "draft" {
		t.Fatalf("rotated outbox: %q %v", got, err)
	}
	if again, err := rot.bound("payload", "u1", "job", moved); err != nil || again != "" {
		t.Fatalf("outbox second pass: %q %v", again, err)
	}
	// A value that opens under neither key aborts the run.
	if _, err := rot.owned(sealPurposeCredential, b.UserID, b.row(), legacyUnversioned(t, strings.Repeat("ef", 32), "x")); err == nil {
		t.Fatal("undecryptable value must abort the rotation")
	}
}

// credTestRows is a mocked email_accounts credential row in
// credentialColumns order, with an empty owner and account id.
func credTestRows(provider, address, username, host string, port int64, ciphertext string) *testRows {
	return &testRows{
		columns: []string{"user_id", "mirror_account_id", "provider", "address", "username", "host", "port", "smtp_host", "smtp_port", "cred_ciphertext"},
		values:  [][]driver.Value{{"", "", provider, address, username, host, port, "", int64(0), ciphertext}},
	}
}

// sealTestCred seals plaintext bound to the row credTestRows renders.
func sealTestCred(t *testing.T, cfg *Config, provider, username, host string, port int, plaintext string) string {
	t.Helper()
	sealed, err := sealCredential(cfg, credBinding{Provider: provider, Username: username, Host: host, Port: port}, plaintext)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}
