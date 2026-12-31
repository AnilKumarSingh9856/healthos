package transport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/password"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

func TestDuplicateAuthorization(t *testing.T) {
	signer, err := token.New("dev", map[string][]byte{"dev": make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	h := Handler{Signer: signer, Logger: slog.Default()}
	raw, err := signer.Issue(uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Add("Authorization", "Bearer "+raw)
	req.Header.Add("Authorization", "Bearer "+raw)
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

func TestAdmission(t *testing.T) {
	l := limits{clients: make(map[string]entry)}
	var wg sync.WaitGroup
	admitted := make(chan bool, 100)
	for range 100 {
		wg.Go(func() {
			if l.allow("same", 10) {
				admitted <- true
			}
		})
	}
	wg.Wait()
	if len(admitted) != 10 {
		t.Fatal(len(admitted))
	}
	for i := range 4095 {
		l.clients[string(rune(i))] = entry{last: time.Now().Add(-6 * time.Minute)}
	}
	if l.allow("new", 1) {
		t.Fatal("capacity exceeded")
	}
	l.sweep = time.Time{}
	if !l.allow("new", 1) || len(l.clients) != 2 {
		t.Fatal("cleanup")
	}
}

func TestStrictInput(t *testing.T) {
	h := Handler{Validate: validation.New(), limits: limits{clients: make(map[string]entry)}}
	for _, body := range []string{
		`{"email":"a@example.test","email":"b@example.test","password":"synthetic"}`,
		`{"Email":"a@example.test","password":"synthetic"}`,
		`{"email":"a@example.test","password":"synthetic","extra":true}`,
		`{"email":"a@example.test","password":"synthetic"}{}`,
		`{"email":"a@example.test","password":"` + strings.Repeat("é", 513) + `"}`,
	} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if err := h.read(httptest.NewRecorder(), req, &loginRequest{}); err == nil {
			t.Fatal("accepted malformed input")
		}
	}
}

func TestDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	deadline(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		end, ok := r.Context().Deadline()
		if !ok || time.Until(end) > 7*time.Second {
			t.Fatal("missing operation budget")
		}
		cancel()
		if !errors.Is(r.Context().Err(), context.Canceled) {
			t.Fatal("lost cancellation")
		}
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/", nil))
}

func TestCredentialIntegrityAudit(t *testing.T) {
	var log strings.Builder
	h := Handler{Logger: slog.New(slog.NewJSONHandler(&log, nil))}
	r := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader("private input"))
	h.audit(r, "auth.login", apperror.Wrap(password.ErrIntegrity, apperror.CodeUnauthenticated))
	if !strings.Contains(log.String(), "credential_integrity") || strings.Contains(log.String(), "private input") {
		t.Fatal("incorrect audit")
	}
}
