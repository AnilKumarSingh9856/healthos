package httpserver

import (
	"context"
	"net/http"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-chi/chi/v5/middleware"
)

func recoverRequest(next http.Handler, onPanic func(context.Context)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tracked := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				if onPanic != nil {
					onPanic(r.Context())
				}
				if tracked.Status() != 0 {
					panic(http.ErrAbortHandler)
				}
				for _, header := range []string{"Content-Length", "Content-Type", "Location", "Set-Cookie"} {
					w.Header().Del(header)
				}
				_ = response.WriteError(w, r, apperror.ErrInternal)
			}
		}()
		next.ServeHTTP(tracked, r)
	})
}
