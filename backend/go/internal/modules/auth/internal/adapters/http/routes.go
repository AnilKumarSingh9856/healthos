package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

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
	r.Post("/api/v1/auth/register", h.credentials(true))
	r.Post("/api/v1/auth/login", h.credentials(false))
	r.With(h.authenticate).Get("/api/v1/me", h.me)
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
	if err != nil || !utf8.Valid(raw) {
		return in, apperror.ErrInvalidRequest
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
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
		defer func() {
			outcome := "processed"
			if err != nil {
				outcome = "denied"
			}
			h.Logger.InfoContext(r.Context(), "auth request", "request_id", httpserver.RequestID(r.Context()), "registration", register, "outcome", outcome)
		}()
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
	if err != nil {
		if errors.Is(err, apperror.ErrUnauthenticated) {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		_ = response.WriteError(w, r, err)
		return
	}
	_ = response.WriteSuccess(w, r, 200, "Account retrieved successfully.", map[string]string{"public_id": public, "email": email, "status": "active"})
}
