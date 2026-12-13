package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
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

func TestRouterGeneratesRequestCorrelationID(t *testing.T) {
	var contextID string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contextID = RequestID(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	req.Header.Set(RequestIDHeader, "client-controlled")
	New(nil, handler).ServeHTTP(w, req)
	if contextID == "" || contextID == "client-controlled" || w.Header().Get(RequestIDHeader) != contextID {
		t.Fatalf("request correlation ID missing or untrusted: context=%q header=%q", contextID, w.Header().Get(RequestIDHeader))
	}
}
