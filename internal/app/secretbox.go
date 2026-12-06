package app

// AES-256-GCM for provider credentials held in the database (app passwords,
// OAuth tokens, passkey records, TOTP, push subscriptions) and for outbox
// compositions. Nonce is random per secret and stored alongside, since nonce
// reuse under one GCM key forfeits authenticity entirely.
//
// Keys. SECRET_KEY is a root secret, not a cipher key: each use gets its own
// subkey through HKDF-SHA256 (secretSubkey), so the encryption key and the
// recovery-code HMAC key are independent. Formats written before that (the
// unversioned credential format and "v2:" bound values) used SHA-256(SECRET_KEY)
// directly as the AES key; they are still read, and every new write uses the
// "v3:" format below, so they upgrade as rows are rewritten.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

var errNoSecretKey = errors.New("SECRET_KEY is not set: cannot store mail credentials")

// minSecretKeyLen is the shortest SECRET_KEY accepted at startup. The
// generated key is 64 hex characters; an operator-pinned one must carry at
// least as many bytes as the AES key it feeds.
const minSecretKeyLen = 32

// HKDF purposes. Changing one orphans everything sealed under it.
const (
	subkeySecretbox    = "lullmail/secretbox/v3"
	subkeyRecoveryCode = "lullmail/recovery-code/v1"
)

var hkdfSalt = []byte("lullmail/hkdf/v1")

// secretSubkey derives a 32-byte key for one purpose from SECRET_KEY.
func secretSubkey(secret, purpose string) []byte {
	key, err := hkdf.Key(sha256.New, []byte(secret), hkdfSalt, purpose, 32)
	if err != nil {
		// Only possible for an output length HKDF-SHA256 cannot produce.
		panic(err)
	}
	return key
}

// legacyGCM is the pre-HKDF cipher: AES-256 keyed with SHA-256(SECRET_KEY).
// Read-only; nothing new is sealed with it.
func legacyGCM(cfg *Config) (cipher.AEAD, error) {
	sum := sha256.Sum256([]byte(cfg.SecretKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// sealSecret encrypts a credential, bound to no row. Output is the v3
// format with the fixed unbound additional data, so it never opens through
// openBound and a bound value never opens here.
func sealSecret(cfg *Config, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if cfg == nil || cfg.SecretKey == "" {
		return "", errNoSecretKey
	}
	return sealV3(cfg, unboundAAD, plaintext)
}

// openSecret reads sealSecret output, or the legacy unversioned format
// (base64(nonce | AES-GCM(SHA-256(SECRET_KEY), plaintext))).
func openSecret(cfg *Config, encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if cfg == nil || cfg.SecretKey == "" {
		return "", errNoSecretKey
	}
	if strings.HasPrefix(encoded, sealedV3Prefix) {
		return openV3(cfg, unboundAAD, encoded)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	gcm, err := legacyGCM(cfg)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("secretbox: ciphertext shorter than a nonce")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// Bound sealing (durable outbox). Outbox compositions are the user's own
// unsent mail, so unlike a credential they are bound to the row that owns
// them. Every value written now carries the id of the key that sealed it:
//
//	"v3:" + base64( 0x03 | keyID(4) | nonce(12) | AES-256-GCM(plaintext) )
//
// with the AES key secretSubkey(SECRET_KEY, subkeySecretbox). For a bound
// value the GCM additional data is the purpose, owner and row id, so a
// ciphertext copied or restored into another row, another owner or the other
// column (composition vs. Sent copy) fails authentication instead of
// decrypting; an unbound credential (sealSecret) uses fixed additional data
// that no bound call can produce. keyID is a fingerprint of SECRET_KEY, never
// the key: when the key is lost or changed the failure is identified as
// exactly that, and recoverable by restoring the key, rather than looking like
// corruption.
//
// "v2:" is the same layout with format byte 0x02, AES keyed by
// SHA-256(SECRET_KEY), and "lullmail/sealed/v2" additional data. It is still
// read; new writes are v3.
const (
	sealedV2Prefix      = "v2:"
	sealedV2Format byte = 2
	sealedV3Prefix      = "v3:"
	sealedV3Format byte = 3
	sealedKeyIDLen      = 4
)

var unboundAAD = []byte("lullmail/secret/v3\x00unbound")

var (
	// errSealedKeyUnavailable: the sealing key is missing, or is not the key
	// the data was sealed under. Restoring the original SECRET_KEY recovers it.
	errSealedKeyUnavailable = errors.New("sealed data cannot be opened with the current SECRET_KEY; restore the key it was sealed with")
	// errSealedInvalid: the key is right but the data is damaged, truncated,
	// or bound to a different owner, row or purpose.
	errSealedInvalid = errors.New("sealed data failed authentication for this owner and row")
)

func sealKeyID(cfg *Config) [sealedKeyIDLen]byte {
	sum := sha256.Sum256([]byte("lullmail/key-id\x00" + cfg.SecretKey))
	var id [sealedKeyIDLen]byte
	copy(id[:], sum[:sealedKeyIDLen])
	return id
}

func sealAADv2(purpose, owner, row string) []byte {
	return []byte("lullmail/sealed/v2\x00" + purpose + "\x00" + owner + "\x00" + row)
}

func sealAADv3(purpose, owner, row string) []byte {
	return []byte("lullmail/sealed/v3\x00" + purpose + "\x00" + owner + "\x00" + row)
}

func v3GCM(cfg *Config) (cipher.AEAD, error) {
	block, err := aes.NewCipher(secretSubkey(cfg.SecretKey, subkeySecretbox))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealV3(cfg *Config, aad []byte, plaintext string) (string, error) {
	gcm, err := v3GCM(cfg)
	if err != nil {
		return "", err
	}
	id := sealKeyID(cfg)
	out := append([]byte{sealedV3Format}, id[:]...)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, []byte(plaintext), aad)
	return sealedV3Prefix + base64.StdEncoding.EncodeToString(out), nil
}

func openV3(cfg *Config, aad []byte, encoded string) (string, error) {
	gcm, err := v3GCM(cfg)
	if err != nil {
		return "", err
	}
	return openKeyed(cfg, gcm, sealedV3Format, aad, strings.TrimPrefix(encoded, sealedV3Prefix))
}

// openKeyed opens the shared format byte | keyID | nonce | ciphertext layout.
func openKeyed(cfg *Config, gcm cipher.AEAD, format byte, aad []byte, b64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errSealedInvalid, err)
	}
	if len(raw) < 1+sealedKeyIDLen+gcm.NonceSize()+gcm.Overhead() || raw[0] != format {
		return "", fmt.Errorf("%w: unrecognized sealed format", errSealedInvalid)
	}
	want := sealKeyID(cfg)
	if !hmac.Equal(raw[1:1+sealedKeyIDLen], want[:]) {
		return "", errSealedKeyUnavailable
	}
	body := raw[1+sealedKeyIDLen:]
	plain, err := gcm.Open(nil, body[:gcm.NonceSize()], body[gcm.NonceSize():], aad)
	if err != nil {
		return "", errSealedInvalid
	}
	return string(plain), nil
}

// sealBound encrypts plaintext for one (purpose, owner, row).
func sealBound(cfg *Config, purpose, owner, row, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if cfg == nil || cfg.SecretKey == "" {
		return "", errNoSecretKey
	}
	return sealV3(cfg, sealAADv3(purpose, owner, row), plaintext)
}

// openBound decrypts sealBound output (v3, or v2 from before HKDF). Errors
// satisfy errors.Is against errNoSecretKey, errSealedKeyUnavailable or
// errSealedInvalid, so callers can tell "restore the key" from "damaged".
func openBound(cfg *Config, purpose, owner, row, encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if cfg == nil || cfg.SecretKey == "" {
		return "", errNoSecretKey
	}
	switch {
	case strings.HasPrefix(encoded, sealedV3Prefix):
		return openV3(cfg, sealAADv3(purpose, owner, row), encoded)
	case strings.HasPrefix(encoded, sealedV2Prefix):
		gcm, err := legacyGCM(cfg)
		if err != nil {
			return "", err
		}
		return openKeyed(cfg, gcm, sealedV2Format, sealAADv2(purpose, owner, row), strings.TrimPrefix(encoded, sealedV2Prefix))
	default:
		// Only sealBound output is accepted. The unversioned format carries no
		// binding, so a credential ciphertext copied into a row would open.
		return "", fmt.Errorf("%w: not a bound ciphertext", errSealedInvalid)
	}
}
