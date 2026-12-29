package transport

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/password"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

type Handler struct {
	Logger   *slog.Logger
	Service  application.Service
	Signer   *token.Signer
	Validate *validator.Validate
	limits   limits
}

func (h *Handler) Routes(r chi.Router) {
	h.limits.clients = make(map[string]entry)
	r.With(deadline).Post("/api/v1/auth/register", h.credentials(true))
	r.With(deadline).Post("/api/v1/auth/login", h.credentials(false))
	r.With(deadline, h.authenticate).Get("/api/v1/me", h.me)
}

type request struct {
	Email    string `json:"email" validate:"required,max=254,printascii,email"`
	Password string `json:"password" validate:"required"`
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) (request, error) {
	var in request
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !h.limits.allow("ip:"+ip, 30) {
		return in, apperror.ErrRateLimited
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return in, apperror.ErrInvalidRequest
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return in, apperror.ErrPayloadTooLarge
	}
	if r.Context().Err() != nil {
		return in, r.Context().Err()
	}
	if err != nil || json.Unmarshal(raw, &in, json.RejectUnknownMembers(true)) != nil || len(in.Password) > password.MaxBytes {
		return in, apperror.ErrInvalidRequest
	}
	in.Email = strings.TrimSpace(in.Email)
	if h.Validate.Struct(in) != nil || strings.Count(in.Email, "@") != 1 || strings.Contains(in.Email, " ") {
		return in, apperror.ErrInvalidRequest
	}
	if !h.limits.allow("email:"+application.Normalize(in.Email), 10) {
		return in, apperror.ErrRateLimited
	}
	return in, nil
}

func (h *Handler) credentials(register bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, err := h.read(w, r)
		event := "auth.login"
		if register {
			event = "auth.register"
		}
		defer func() { h.audit(r, event, err) }()
		if err != nil {
			_ = response.WriteError(w, r, err)
			return
		}
		if register {
			if err = h.Service.Register(r.Context(), in.Email, in.Password); err != nil {
				_ = response.WriteError(w, r, err)
				return
			}
			_ = response.WriteSuccess(w, r, 200, "Registration request processed.", nil)
			return
		}
		raw, err := h.Service.Login(r.Context(), in.Email, in.Password)
		if err != nil {
			if errors.Is(err, apperror.ErrUnauthenticated) {
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			_ = response.WriteError(w, r, err)
			return
		}
		_ = response.WriteSuccess(w, r, 200, "Login successful.", map[string]any{"access_token": raw, "token_type": "Bearer", "expires_in": int(token.Lifetime / time.Second)})
	}
}

type subjectKey struct{}

func (h *Handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if len(r.Header.Values("Authorization")) != 1 || !strings.EqualFold(scheme, "Bearer") {
			raw = ""
		}
		id, err := h.Signer.Verify(raw)
		if err != nil {
			h.audit(r, "auth.bearer", err)
			w.Header().Set("WWW-Authenticate", "Bearer")
			_ = response.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), subjectKey{}, id)))
	})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	id, _ := r.Context().Value(subjectKey{}).(uuid.UUID)
	public, email, err := h.Service.Me(r.Context(), id)
	h.audit(r, "auth.me", err)
	if err != nil {
		if errors.Is(err, apperror.ErrUnauthenticated) {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		_ = response.WriteError(w, r, err)
		return
	}
	_ = response.WriteSuccess(w, r, 200, "Account retrieved successfully.", map[string]string{"public_id": public, "email": email, "status": "active"})
}

func deadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		until, _ := ctx.Deadline()
		_ = http.NewResponseController(w).SetReadDeadline(until)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) audit(r *http.Request, event string, err error) {
	outcome := "success"
	switch {
	case errors.Is(err, password.ErrIntegrity):
		outcome = "credential_integrity"
	case errors.Is(err, context.Canceled):
		outcome = "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		outcome = "timeout"
	case errors.Is(err, apperror.ErrRateLimited):
		outcome = "rate_limited"
	case errors.Is(err, apperror.ErrDependencyUnavailable):
		outcome = "dependency_failure"
	case errors.Is(err, apperror.ErrUnauthenticated):
		outcome = "denied"
	case errors.Is(err, apperror.ErrInvalidRequest), errors.Is(err, apperror.ErrPayloadTooLarge):
		outcome = "invalid_request"
	case err != nil:
		outcome = "failure"
	}
	h.Logger.InfoContext(r.Context(), event, "request_id", httpserver.RequestID(r.Context()), "outcome", outcome)
}
