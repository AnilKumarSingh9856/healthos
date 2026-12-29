package httpserver

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"
)

const readinessTimeout = 3 * time.Second

func health(w http.ResponseWriter, r *http.Request) {
	writeProbe(w, r, http.StatusOK, "{\"status\":\"ok\"}\n")
}

func readinessHandler(check Readiness) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()
		if check != nil && ctx.Err() == nil && check(ctx) == nil && ctx.Err() == nil {
			writeProbe(w, r, http.StatusOK, "{\"status\":\"ready\"}\n")
			return
		}
		writeProbe(w, r, http.StatusServiceUnavailable, "{\"status\":\"unavailable\"}\n")
	}
}

// Probes have a fixed wire format. HEAD describes the same representation as GET.
func writeProbe(w http.ResponseWriter, r *http.Request, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}
