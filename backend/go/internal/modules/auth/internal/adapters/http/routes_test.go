package transport

import (
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDuplicateAuthorization(t *testing.T) {
	signer, err := token.New("dev", map[string][]byte{"dev": make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	h := Handler{Signer: signer}
	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Add("Authorization", "Bearer one")
	req.Header.Add("Authorization", "Bearer two")
	w := httptest.NewRecorder()
	h.authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unauthorized request passed") })).ServeHTTP(w, req)
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("missing challenge")
	}
}

func TestIPLimit(t *testing.T) {
	l := limits{clients: make(map[string]entry)}
	for range 30 {
		if !l.allow("ip:1", 30) {
			t.Fatal("early limit")
		}
	}
	if l.allow("ip:1", 30) || !l.allow("ip:2", 30) {
		t.Fatal("IP isolation")
	}
}
