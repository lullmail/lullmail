package app

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// 2026-12 audit L-6: POST /accounts dials whatever host:port it is given.
// An agent token must not get the raw dial error back (a network probe);
// the signed-in owner still sees it so a typo is fixable.
func TestConnectErrorsAreGenericForAgentTokens(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close() // nothing listens here now: the dial is refused

	body := `{"address":"me@example.com","password":"pw","host":"127.0.0.1","port":` + strconv.Itoa(port) + `}`
	call := func(agent bool) string {
		r := httptest.NewRequest(http.MethodPost, "/api/accounts", strings.NewReader(body))
		ctx := context.WithValue(r.Context(), authContextKey{}, "owner-1")
		if agent {
			ctx = context.WithValue(ctx, agentRequestKey{}, true)
		}
		w := httptest.NewRecorder()
		(&App{log: discardLogger()}).createAccount(w, r.WithContext(ctx))
		if w.Code != http.StatusBadGateway {
			t.Fatalf("agent=%v status=%d body=%s", agent, w.Code, w.Body.String())
		}
		var p map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &p)
		return p["detail"]
	}
	owner, agent := call(false), call(true)
	if !strings.Contains(owner, strconv.Itoa(port)) && !strings.Contains(owner, "refused") {
		t.Fatalf("owner should see the dial error, got %q", owner)
	}
	if strings.Contains(agent, strconv.Itoa(port)) || strings.Contains(agent, "127.0.0.1") || strings.Contains(agent, "refused") {
		t.Fatalf("agent detail leaks the dial result: %q", agent)
	}
}
