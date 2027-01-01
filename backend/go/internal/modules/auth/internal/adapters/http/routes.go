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
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/mailbox"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/password"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/actor"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
)

// RecoveryFailures deliberately combines all post-admission failures.
// Neither a stage nor a request identifier is safe to report here.
type RecoveryFailures struct{ count atomic.Uint64 }

func (f *RecoveryFailures) Flush(logger *slog.Logger) {
	if n := f.count.Swap(0); n != 0 {
		logger.Error("auth.recovery_operational_failures", "count", n)
	}
}

type Handler struct {
	Failures *RecoveryFailures
	Logger   *slog.Logger
	Service  application.Service
	Signer   *token.Signer
	Validate *validator.Validate
	limits   limits
}

func (h *Handler) Routes(r chi.Router) {
	h.limits.clients = make(map[string]entry)
	r.With(deadline).Post("/api/v1/auth/register", h.register)
	r.With(deadline).Post("/api/v1/auth/login", h.login)
	r.With(deadline).Post("/api/v1/auth/verify-email", h.verify)
	r.With(deadline).Post("/api/v1/auth/forgot-password", h.forgotPassword)
	r.With(deadline).Post("/api/v1/auth/reset-password", h.resetPassword)
	r.Get("/verify-email", verificationPage)
	r.Get("/reset-password", recoveryPage)
	r.With(deadline, h.authenticate).Get("/api/v1/me", h.me)
}

type registration struct {
	Email string `json:"email" validate:"required,max=254,printascii,email"`
}
type loginRequest struct {
	Email    string `json:"email" validate:"required,max=254,printascii,email"`
	Password string `json:"password" validate:"required"`
}
type verification struct {
	Token    string `json:"token" validate:"required"`
	Password string `json:"password" validate:"required,min=15"`
}
type forgotPassword struct {
	Email string `json:"email" validate:"required,max=254,printascii,email"`
}
type resetPassword struct {
	Token    string `json:"token" validate:"required"`
	Password string `json:"password" validate:"required,min=15"`
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request, in any) error {
	_, isRecoveryRequest := in.(*forgotPassword)
	if !isRecoveryRequest {
		_, isRecoveryRequest = in.(*resetPassword)
	}
	if !isRecoveryRequest {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || !h.limits.allow("ip:"+ip, 30) {
			return apperror.ErrRateLimited
		}
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		return apperror.ErrInvalidRequest
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		return apperror.ErrPayloadTooLarge
	}
	if r.Context().Err() != nil {
		return r.Context().Err()
	}
	if err != nil || json.Unmarshal(raw, in, json.RejectUnknownMembers(true)) != nil {
		return apperror.ErrInvalidRequest
	}
	var email *string
	var p string
	switch v := in.(type) {
	case *registration:
		email = &v.Email
	case *loginRequest:
		email = &v.Email
		p = v.Password
	case *verification:
		p = v.Password
	case *forgotPassword:
		email = &v.Email
	case *resetPassword:
		p = v.Password
	}
	if email != nil {
		*email = strings.TrimSpace(*email)
	}
	if h.Validate.Struct(in) != nil || len(p) > password.MaxBytes {
		return apperror.ErrInvalidRequest
	}
	if email != nil {
		if strings.Count(*email, "@") != 1 || strings.Contains(*email, " ") {
			return apperror.ErrInvalidRequest
		}
		if _, isRecoveryRequest := in.(*forgotPassword); !isRecoveryRequest && !h.limits.allow(r.URL.Path+":"+application.Normalize(*email), 10) {
			return apperror.ErrRateLimited
		}
	}
	return nil
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in registration
	err := h.read(w, r, &in)
	if err == nil {
		err = h.Service.Register(r.Context(), in.Email)
	}
	h.audit(r, "auth.register", err)
	// Delivery failure is private. A later registration can retry after cooldown.
	if err != nil && !errors.Is(err, mailbox.ErrDelivery) {
		_ = response.WriteError(w, r, err)
		return
	}
	_ = response.WriteSuccess(w, r, http.StatusAccepted, "If registration is available, verification instructions will be sent.", nil)
}

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	var in verification
	err := h.read(w, r, &in)
	if err == nil {
		err = h.Service.VerifyEmail(r.Context(), in.Token, in.Password)
	}
	h.audit(r, "auth.verify", err)
	if err != nil {
		_ = response.WriteError(w, r, err)
		return
	}
	_ = response.WriteSuccess(w, r, http.StatusCreated, "Email verified and account activated.", nil)
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in forgotPassword
	err := h.read(w, r, &in)
	if err != nil {
		h.audit(r, "auth.forgot_password", err)
		_ = response.WriteError(w, r, err)
		return
	}
	err = h.recoveryIPAllowed(r, application.RecoveryForgotEndpoint)
	if err != nil {
		h.audit(r, "auth.forgot_password", err)
		_ = response.WriteError(w, r, err)
		return
	}
	if err := h.Service.ForgotPassword(r.Context(), in.Email); err != nil {
		h.Failures.count.Add(1)
	}
	h.audit(r, "auth.forgot_password", nil)
	_ = response.WriteSuccess(w, r, http.StatusAccepted, "If recovery is available, instructions will be sent.", nil)
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in resetPassword
	err := h.read(w, r, &in)
	if err == nil {
		err = h.recoveryIPAllowed(r, application.RecoveryResetEndpoint)
	}
	if err == nil {
		err = h.Service.ResetPassword(r.Context(), in.Token, in.Password)
	}
	h.audit(r, "auth.reset_password", err)
	if err != nil {
		_ = response.WriteError(w, r, err)
		return
	}
	_ = response.WriteSuccess(w, r, http.StatusOK, "Password reset successful. Log in with your new password.", nil)
}

func (h *Handler) recoveryIPAllowed(r *http.Request, endpoint application.RecoveryEndpoint) error {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return apperror.ErrInvalidRequest
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return apperror.ErrInvalidRequest
	}
	allowed, err := h.Service.TakeRecoveryIP(r.Context(), endpoint, ip)
	if err != nil {
		return err
	}
	if !allowed {
		return apperror.ErrRateLimited
	}
	return nil
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
	var raw string
	err := h.read(w, r, &in)
	if err == nil {
		raw, err = h.Service.Login(r.Context(), in.Email, in.Password)
	}
	h.audit(r, "auth.login", err)
	if err != nil {
		if errors.Is(err, apperror.ErrUnauthenticated) {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		_ = response.WriteError(w, r, err)
		return
	}
	_ = response.WriteSuccess(w, r, 200, "Login successful.", map[string]any{"access_token": raw, "token_type": "Bearer", "expires_in": int(token.Lifetime / time.Second)})
}

type subjectKey struct{}

func (h *Handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if len(r.Header.Values("Authorization")) != 1 || !strings.EqualFold(scheme, "Bearer") {
			raw = ""
		}
		id, credentialVersion, err := h.Signer.Verify(raw)
		if err != nil {
			h.audit(r, "auth.bearer", err)
			w.Header().Set("WWW-Authenticate", "Bearer")
			_ = response.WriteError(w, r, err)
			return
		}
		account, err := h.Service.Authenticate(r.Context(), id, credentialVersion)
		if err != nil {
			h.audit(r, "auth.bearer", err)
			if errors.Is(err, apperror.ErrUnauthenticated) {
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			_ = response.WriteError(w, r, err)
			return
		}
		ctx := actor.WithAuthenticated(r.Context(), actor.Actor{UserID: account.UserID})
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, subjectKey{}, account)))
	})
}

func (h *Handler) Protect(next http.Handler) http.Handler {
	return deadline(h.authenticate(next))
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	account, ok := r.Context().Value(subjectKey{}).(application.Account)
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		_ = response.WriteError(w, r, apperror.ErrUnauthenticated)
		return
	}
	h.audit(r, "auth.me", nil)
	_ = response.WriteSuccess(w, r, 200, "Account retrieved successfully.", map[string]string{"public_id": account.PublicID, "email": account.Email, "status": "active"})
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
	case event == "auth.forgot_password" && err == nil:
		outcome = "accepted"
	case errors.Is(err, mailbox.ErrDelivery):
		outcome = "delivery_failure"
	case errors.Is(err, apperror.ErrInvalidVerification):
		outcome = "denied"
	case errors.Is(err, apperror.ErrInvalidRecovery):
		outcome = "denied"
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
