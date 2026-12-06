package app

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestSealBoundRoundTripAndBinding(t *testing.T) {
	cfg := &Config{SecretKey: "binding-key"}
	sealed, err := sealBound(cfg, "payload", "owner-1", "row-1", "private composition")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sealed, "v3:") || strings.Contains(sealed, "private") {
		t.Fatalf("unversioned or plaintext output: %q", sealed)
	}
	if got, err := openBound(cfg, "payload", "owner-1", "row-1", sealed); err != nil || got != "private composition" {
		t.Fatalf("round trip: %q %v", got, err)
	}
	for name, args := range map[string][3]string{
		"another owner":   {"payload", "owner-2", "row-1"},
		"another row":     {"payload", "owner-1", "row-2"},
		"another purpose": {"sent", "owner-1", "row-1"},
	} {
		if got, err := openBound(cfg, args[0], args[1], args[2], sealed); !errors.Is(err, errSealedInvalid) || got != "" {
			t.Errorf("%s: opened=%q err=%v; ciphertext is not bound", name, got, err)
		}
	}
}

func TestSealBoundKeyFailuresAreDistinctAndRecoverable(t *testing.T) {
	sealed, _ := sealBound(&Config{SecretKey: "original"}, "payload", "o", "r", "private")
	if _, err := openBound(&Config{SecretKey: "replacement"}, "payload", "o", "r", sealed); !errors.Is(err, errSealedKeyUnavailable) || errors.Is(err, errSealedInvalid) {
		t.Fatalf("changed key must be reported as a key problem: %v", err)
	}
	if _, err := openBound(&Config{}, "payload", "o", "r", sealed); !errors.Is(err, errNoSecretKey) {
		t.Fatalf("missing key: %v", err)
	}
	if _, err := openBound(nil, "payload", "o", "r", sealed); !errors.Is(err, errNoSecretKey) {
		t.Fatalf("nil config must not panic: %v", err)
	}
	if got, err := openBound(&Config{SecretKey: "original"}, "payload", "o", "r", sealed); err != nil || got != "private" {
		t.Fatalf("restoring the key must recover the data: %q %v", got, err)
	}
	if outboxSealCode(errSealedKeyUnavailable) != "payload_key_unavailable" || outboxSealCode(errNoSecretKey) != "payload_key_unavailable" || outboxSealCode(errSealedInvalid) != "payload_corrupt" {
		t.Fatal("failure codes do not separate the remedies")
	}
}

func TestOpenBoundRefusesTheUnboundFormat(t *testing.T) {
	cfg := &Config{SecretKey: "legacy-key"}
	unbound, err := sealSecret(cfg, "a stored credential")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := openBound(cfg, "sent", "any-owner", "any-row", unbound); !errors.Is(err, errSealedInvalid) || got != "" {
		t.Fatalf("unbound ciphertext opened: %q %v", got, err)
	}
}

func TestOpenBoundRejectsDamageWithoutPanicking(t *testing.T) {
	cfg := &Config{SecretKey: "damage-key"}
	sealed, _ := sealBound(cfg, "payload", "o", "r", "private")
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, "v3:"))
	flip := append([]byte{}, raw...)
	flip[len(flip)-1] ^= 1
	cases := []string{
		"v3:", "v3:!!!notbase64", "v3:" + base64.StdEncoding.EncodeToString(raw[:5]),
		"v3:" + base64.StdEncoding.EncodeToString(raw[:len(raw)-1]),
		"v3:" + base64.StdEncoding.EncodeToString(flip),
		"v3:" + base64.StdEncoding.EncodeToString(append([]byte{9}, raw[1:]...)),
		"v2:" + base64.StdEncoding.EncodeToString(raw),
		"v2:", "v2:!!!notbase64",
	}
	for i := 0; i < 64; i++ {
		junk := make([]byte, i*3)
		rand.Read(junk)
		cases = append(cases, "v3:"+base64.StdEncoding.EncodeToString(junk), "v2:"+base64.StdEncoding.EncodeToString(junk), base64.StdEncoding.EncodeToString(junk))
	}
	for _, c := range cases {
		if c == "" {
			continue // empty means "no data", by design
		}
		if got, err := openBound(cfg, "payload", "o", "r", c); err == nil {
			t.Errorf("damaged input %.20q opened as %q", c, got)
		}
	}
}

// legacyGCMFor is the pre-HKDF cipher, rebuilt independently of the code
// under test so a change to legacyGCM cannot hide behind it.
func legacyGCMFor(t *testing.T, key string) cipher.AEAD {
	t.Helper()
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	return gcm
}

// Values written before HKDF subkeys must keep opening: the unversioned
// credential format through openSecret and v2 bound values through openBound.
func TestLegacySealedFormatsStillOpen(t *testing.T) {
	cfg := &Config{SecretKey: strings.Repeat("ab", 32)}
	gcm := legacyGCMFor(t, cfg.SecretKey)
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)

	unversioned := base64.StdEncoding.EncodeToString(gcm.Seal(append([]byte{}, nonce...), nonce, []byte("app-password"), nil))
	if got, err := openSecret(cfg, unversioned); err != nil || got != "app-password" {
		t.Fatalf("legacy unversioned credential: %q %v", got, err)
	}

	id := sealKeyID(cfg)
	head := append([]byte{2}, id[:]...)
	head = append(head, nonce...)
	aad := []byte("lullmail/sealed/v2\x00payload\x00owner\x00row")
	v2 := "v2:" + base64.StdEncoding.EncodeToString(gcm.Seal(head, nonce, []byte("draft"), aad))
	if got, err := openBound(cfg, "payload", "owner", "row", v2); err != nil || got != "draft" {
		t.Fatalf("legacy v2 bound value: %q %v", got, err)
	}
	if _, err := openBound(cfg, "payload", "owner", "other-row", v2); !errors.Is(err, errSealedInvalid) {
		t.Fatalf("legacy v2 binding must still hold: %v", err)
	}
	if _, err := openBound(&Config{SecretKey: strings.Repeat("cd", 32)}, "payload", "owner", "row", v2); !errors.Is(err, errSealedKeyUnavailable) {
		t.Fatalf("legacy v2 under another key must say so: %v", err)
	}
}

// New credentials are v3 under the HKDF subkey, not SHA-256(SECRET_KEY), and
// are not interchangeable with bound values.
func TestSealSecretWritesV3UnderTheSubkey(t *testing.T) {
	cfg := &Config{SecretKey: strings.Repeat("ab", 32)}
	sealed, err := sealSecret(cfg, "app-password")
	if err != nil || !strings.HasPrefix(sealed, "v3:") {
		t.Fatalf("sealSecret output %q %v", sealed, err)
	}
	if got, err := openSecret(cfg, sealed); err != nil || got != "app-password" {
		t.Fatalf("round trip: %q %v", got, err)
	}
	if _, err := openSecret(&Config{SecretKey: strings.Repeat("cd", 32)}, sealed); !errors.Is(err, errSealedKeyUnavailable) {
		t.Fatalf("another key must report a key problem: %v", err)
	}
	bound, _ := sealBound(cfg, "payload", "o", "r", "x")
	if _, err := openSecret(cfg, bound); err == nil {
		t.Fatal("a bound value must not open as an unbound credential")
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, "v3:"))
	body := raw[1+sealedKeyIDLen:]
	legacy := legacyGCMFor(t, cfg.SecretKey)
	if _, err := legacy.Open(nil, body[:12], body[12:], unboundAAD); err == nil {
		t.Fatal("v3 must not be sealed with the legacy SHA-256 key")
	}
}

// The encryption and recovery-code keys are independent of each other and of
// the root secret.
func TestSubkeysAreSeparated(t *testing.T) {
	root := strings.Repeat("ab", 32)
	enc := secretSubkey(root, subkeySecretbox)
	rec := secretSubkey(root, subkeyRecoveryCode)
	legacy := sha256.Sum256([]byte(root))
	if len(enc) != 32 || len(rec) != 32 || bytes.Equal(enc, rec) || bytes.Equal(enc, legacy[:]) || bytes.Equal(rec, []byte(root)) {
		t.Fatal("subkeys must be 32 bytes and distinct")
	}
	if !bytes.Equal(enc, secretSubkey(root, subkeySecretbox)) {
		t.Fatal("subkey derivation must be deterministic")
	}
}

// A pinned SECRET_KEY shorter than 32 bytes stops startup with a clear reason.
func TestShortSecretKeyFailsStartup(t *testing.T) {
	err := resolveSecretKey(&Config{SecretKey: "too-short", DataDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "at least 32 bytes") {
		t.Fatalf("short key: %v", err)
	}
	if err := resolveSecretKey(&Config{SecretKey: strings.Repeat("k", 32)}); err != nil {
		t.Fatalf("32-byte key: %v", err)
	}
}
