package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestRouter(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/healthz", 200},
		{http.MethodHead, "/healthz", 200},
		{http.MethodPost, "/healthz", 405},
		{http.MethodGet, "/private", 404},
		{http.MethodGet, "/readyz", 503},
		{http.MethodHead, "/readyz", 503},
		{http.MethodPost, "/readyz", 405},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			New(nil).ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("unexpected response: %d %v", w.Code, w.Header())
			}
			if tc.method == http.MethodHead && w.Body.Len() != 0 {
				t.Fatal("HEAD response must not contain a body")
			}
			if tc.path == "/private" && !strings.Contains(w.Body.String(), `"error_code":"not_found"`) {
				t.Fatalf("unmatched route did not use the error envelope: %s", w.Body.String())
			}
			if tc.method == http.MethodPost && !strings.Contains(w.Body.String(), `"error_code":"method_not_allowed"`) {
				t.Fatalf("unsupported method did not use the error envelope: %s", w.Body.String())
			}
			if tc.method == http.MethodPost && !strings.Contains(w.Header().Get("Allow"), http.MethodGet) {
				t.Fatalf("unsupported method omitted Allow header: %v", w.Header())
			}
			if tc.method == http.MethodGet && tc.status == 200 && (w.Body.String() != "{\"status\":\"ok\"}\n" || w.Header().Get("Content-Type") != "application/json") {
				t.Fatalf("unexpected health response: %s", w.Body.String())
			}
		})
	}
}

func TestReadiness(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{nil, http.StatusOK},
		{errors.New("private connection details"), http.StatusServiceUnavailable},
	} {
		w := httptest.NewRecorder()
		New(func(context.Context) error { return tc.err }).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if w.Code != tc.want {
			t.Fatalf("status=%d want=%d", w.Code, tc.want)
		}
		if tc.err != nil && w.Body.String() != "{\"status\":\"unavailable\"}\n" {
			t.Fatal("unsafe error response")
		}
	}
}

func TestProbeHeadersAndDependencyBoundary(t *testing.T) {
	for _, tc := range []struct {
		path, status string
		code, calls  int
		err          error
	}{
		{"/healthz", "ok", 200, 0, errors.New("offline")},
		{"/readyz", "ready", 200, 2, nil},
		{"/readyz", "unavailable", 503, 2, errors.New("offline")},
	} {
		t.Run(tc.status, func(t *testing.T) {
			calls := 0
			handler := New(func(ctx context.Context) error {
				calls++
				if RequestID(ctx) == "" {
					t.Fatal("no correlation ID on readiness context")
				}
				return tc.err
			})
			body := "{\"status\":\"" + tc.status + "\"}\n"
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest(method, tc.path, nil))
				if w.Code != tc.code || w.Header().Get("Content-Type") != "application/json" ||
					w.Header().Get("Content-Length") != strconv.Itoa(len(body)) {
					t.Fatalf("%s: unexpected status or representation headers: %d %v", method, w.Code, w.Header())
				}
				if method == http.MethodGet && w.Body.String() != body || method == http.MethodHead && w.Body.Len() != 0 {
					t.Fatalf("%s: unexpected body", method)
				}
			}
			if calls != tc.calls {
				t.Fatalf("dependency calls = %d, want %d", calls, tc.calls)
			}
		})
	}
}

func TestReadinessDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		w := httptest.NewRecorder()
		New(func(ctx context.Context) error {
			<-ctx.Done()
			return nil // Even a late success must fail closed.
		}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if w.Code != http.StatusServiceUnavailable || time.Since(start) != 3*time.Second {
			t.Fatalf("readiness returned %d after %s", w.Code, time.Since(start))
		}
	})
}

func TestCanceledReadinessSkipsDependency(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w := httptest.NewRecorder()
	New(func(context.Context) error {
		t.Fatal("canceled request reached database")
		return nil
	}).ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, "/readyz", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("canceled readiness returned %d", w.Code)
	}
}

func TestRouterGeneratesRequestCorrelationID(t *testing.T) {
	var contextID string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contextID = RequestID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	req.Header.Set(RequestIDHeader, "client-controlled")
	register := func(r chi.Router) { r.Get("/private", handler) }
	New(nil, register).ServeHTTP(w, req)
	if contextID == "" || contextID == "client-controlled" || w.Header().Get(RequestIDHeader) != contextID {
		t.Fatalf("request correlation ID missing or untrusted: context=%q header=%q", contextID, w.Header().Get(RequestIDHeader))
	}
}

func TestRouterComposesMultipleModuleRegistrars(t *testing.T) {
	first := func(r chi.Router) {
		r.Get("/api/v1/me", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	second := func(r chi.Router) {
		r.Get("/api/v1/tenants", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	handler := New(nil, first, second)
	for _, path := range []string{"/api/v1/me", "/api/v1/tenants"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNoContent {
			t.Fatalf("module route %s returned %d", path, w.Code)
		}
	}
}

func TestPanicRecoveryHidesPrivateDetails(t *testing.T) {
	var requestID string
	handler := NewWithPanicObserver(nil, func(ctx context.Context) {
		requestID = RequestID(ctx)
	}, func(r chi.Router) {
		r.Get("/panic", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Set-Cookie", "private=secret")
			panic("private panic details")
		})
	})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if w.Code != http.StatusInternalServerError || requestID == "" || requestID != w.Header().Get(RequestIDHeader) || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("unsafe recovery: %d %s", w.Code, w.Body.String())
	}
}
