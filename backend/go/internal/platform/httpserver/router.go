package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Readiness func(context.Context) error

const RequestIDHeader = "X-Request-ID"

type requestIDKey struct{}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// New exposes only the standard http.Handler contract. Chi is a transport detail.
func New(ready Readiness, handlers ...http.Handler) http.Handler {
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
	for _, handler := range handlers {
		if handler != nil {
			mux.Mount("/", handler)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		w.Header().Set(RequestIDHeader, id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}
