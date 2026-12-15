package httpserver

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Readiness func(context.Context) error
type RouteRegistrar func(chi.Router)

const RequestIDHeader = "X-Request-ID"

type requestIDKey struct{}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// New exposes only the standard http.Handler contract. Chi is a transport detail.
func New(ready Readiness, modules ...RouteRegistrar) http.Handler {
	return NewWithPanicObserver(ready, nil, modules...)
}

// NewWithPanicObserver reports only the request context, never a panic value or stack.
func NewWithPanicObserver(ready Readiness, onPanic func(context.Context), modules ...RouteRegistrar) http.Handler {
	mux := chi.NewRouter()
	health := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte("{\"status\":\"ok\"}\n"))
		}
	}
	readiness := func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		status, body := http.StatusOK, "{\"status\":\"ready\"}\n"
		if ready == nil || ready(ctx) != nil {
			status, body = http.StatusServiceUnavailable, "{\"status\":\"unavailable\"}\n"
		}
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte(body))
		}
	}
	mux.Get("/healthz", health)
	mux.Head("/healthz", health)
	mux.Get("/readyz", readiness)
	mux.Head("/readyz", readiness)
	for _, register := range modules {
		if register != nil {
			register(mux)
		}
	}
	mux.NotFound(func(w http.ResponseWriter, r *http.Request) {
		_ = response.WriteError(w, r, apperror.ErrNotFound)
	})
	mux.MethodNotAllowed(MethodNotAllowedHandler(mux))
	protected := recoverRequest(mux, onPanic)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		w.Header().Set(RequestIDHeader, id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		protected.ServeHTTP(w, r.WithContext(ctx))
	})
}

func MethodNotAllowedHandler(routes chi.Routes) http.HandlerFunc {
	methods := []string{
		http.MethodConnect, http.MethodDelete, http.MethodGet, http.MethodHead,
		http.MethodOptions, http.MethodPatch, http.MethodPost, http.MethodPut,
		http.MethodTrace, "QUERY",
	}
	return func(w http.ResponseWriter, r *http.Request) {
		allowed := make([]string, 0, len(methods))
		for _, method := range methods {
			if routes.Match(chi.NewRouteContext(), method, r.URL.Path) {
				allowed = append(allowed, method)
			}
		}
		if len(allowed) != 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
		}
		_ = response.WriteError(w, r, apperror.ErrMethodNotAllowed)
	}
}
