package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Codes issued before HKDF subkeys (HMAC keyed with SECRET_KEY itself) still
// sign in once; codes issued now are stored under the recovery subkey only.
func TestIntegrationRecoveryCodesSurviveTheSubkeyChange(t *testing.T) {
	p := newProductPG(t)
	ctx := context.Background()
	login := func(code string) int {
		w := httptest.NewRecorder()
		p.app.handleRecoveryLogin(w, jsonBody(t, http.MethodPost, "/api/auth/recovery",
			`{"email":"owner@example.com","code":"`+code+`"}`))
		return w.Code
	}

	const legacyCode = "ABCD-EFGH-IJKL-MNOP"
	if _, err := p.db.ExecContext(ctx, `INSERT INTO auth_recovery_codes(user_id,code_hash) VALUES ($1,$2)`,
		p.uid, p.app.legacyRecoveryDigest(legacyCode)); err != nil {
		t.Fatal(err)
	}
	if got := login(legacyCode); got != http.StatusOK {
		t.Fatalf("a code stored under the legacy digest answered %d", got)
	}
	if got := login(legacyCode); got != http.StatusUnauthorized {
		t.Fatalf("a used legacy code answered %d", got)
	}

	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := p.app.replaceRecoveryCodesTx(ctx, tx, p.uid)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := p.db.QueryRowContext(ctx, `SELECT code_hash FROM auth_recovery_codes WHERE user_id=$1 AND code_hash=$2`,
		p.uid, p.app.recoveryDigest(codes[0])).Scan(&stored); err != nil {
		t.Fatalf("new code not stored under the subkey digest: %v", err)
	}
	if stored == p.app.legacyRecoveryDigest(codes[0]) {
		t.Fatal("subkey and legacy digests must differ")
	}
	if got := login(codes[0]); got != http.StatusOK {
		t.Fatalf("a freshly issued code answered %d", got)
	}
}
