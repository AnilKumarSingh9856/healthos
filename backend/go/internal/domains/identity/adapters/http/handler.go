package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	platformhttpserver "github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/middleware"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/request"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/security"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	sessionCookie             = "healthos_session"
	transactionCookie         = "healthos_oidc_tx"
	oidcTransactionTTL        = 5 * time.Minute
	maxRequestBodyBytes int64 = 16 << 10
)

type OIDCFlow interface {
	Begin(context.Context, string) (string, string, error)
	BeginRegistration(context.Context, string) (string, string, error)
	BeginRecovery(context.Context, string) (string, string, error)
	AccountSettingsURL() string
	VerifyLogoutToken(context.Context, string) ([32]byte, error)
	Complete(context.Context, string, string, string) (application.VerifiedIdentity, string, error)
}

type Handler struct {
	service    *application.Service
	oidc       OIDCFlow
	secure     bool
	origin     string
	onFailure  func(context.Context, string)
	entryLimit *middleware.EntryLimiter
}

type principal struct {
	user    domain.User
	profile domain.UserProfile
	session domain.ApplicationSession
}

type principalKey struct{}

func New(service *application.Service, oidc OIDCFlow, redirectURL string, secureCookies bool, onFailure ...func(context.Context, string)) (*Handler, error) {
	u, err := url.Parse(redirectURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, errors.New("invalid OIDC redirect URL")
	}
	h := &Handler{service: service, oidc: oidc, secure: secureCookies, origin: u.Scheme + "://" + u.Host, entryLimit: middleware.NewEntryLimiter(60, 600, time.Minute)}
	if len(onFailure) > 0 {
		h.onFailure = onFailure[0]
	}
	return h, nil
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	h.RegisterRoutes(r)
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		h.writeError(w, req, apperror.ErrNotFound)
	})
	r.MethodNotAllowed(platformhttpserver.MethodNotAllowedHandler(r))
	return r
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Group(func(entry chi.Router) {
		entry.Use(h.entryLimit.Middleware)
		entry.Get("/api/v1/auth/login", h.login)
		entry.Get("/api/v1/auth/register", h.register)
		entry.Get("/api/v1/auth/recover", h.recoverAccount)
		entry.Get("/api/v1/auth/callback", h.callback)
	})
	r.Post("/api/v1/auth/backchannel-logout", h.backchannelLogout)
	r.Group(func(auth chi.Router) {
		auth.Use(h.Authenticate)
		auth.Get("/api/v1/me", h.me)
		auth.Head("/api/v1/me", h.me)
		auth.With(h.RequireSameOrigin).Patch("/api/v1/me", h.updateProfile)
		auth.With(h.RequireSameOrigin).Post("/api/v1/auth/logout", h.logout)
		auth.With(h.RequireSameOrigin).Post("/api/v1/auth/logout-all", h.logoutAll)
		auth.Get("/api/v1/me/contacts", h.contacts)
		auth.Get("/api/v1/me/contact-settings", h.contactSettings)
		auth.Get("/api/v1/me/security-settings", h.contactSettings)
		auth.Get("/api/v1/me/sessions", h.sessions)
		auth.Head("/api/v1/me/sessions", h.sessions)
		auth.With(h.RequireSameOrigin).Delete("/api/v1/me/sessions/{sessionID}", h.revokeSession)
	})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	h.beginAuthorization(w, r, h.oidc.Begin)
}

func (h *Handler) recoverAccount(w http.ResponseWriter, r *http.Request) {
	h.beginAuthorization(w, r, h.oidc.BeginRecovery)
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	h.beginAuthorization(w, r, h.oidc.BeginRegistration)
}

func (h *Handler) beginAuthorization(w http.ResponseWriter, r *http.Request, begin func(context.Context, string) (string, string, error)) {
	returnTo := safeReturnTo(r.URL.Query().Get("return_to"))
	url, txID, err := begin(r.Context(), returnTo)
	if err != nil {
		h.fail(r.Context(), "identity_login")
		h.writeError(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: transactionCookie, Value: txID, Path: "/api/v1/auth/callback", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode, MaxAge: int(oidcTransactionTTL / time.Second), Expires: time.Now().Add(oidcTransactionTTL)})
	http.Redirect(w, r, url, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(transactionCookie)
	http.SetCookie(w, expiredCookie(transactionCookie, "/api/v1/auth/callback", h.secure))
	if err != nil {
		h.writeError(w, r, apperror.ErrInvalidRequest)
		return
	}
	state, stateOK := exactlyOne(r.URL.Query()["state"])
	code, codeOK := exactlyOne(r.URL.Query()["code"])
	if !stateOK || !codeOK {
		h.writeError(w, r, apperror.ErrInvalidRequest)
		return
	}
	identity, returnTo, err := h.oidc.Complete(r.Context(), cookie.Value, state, code)
	if err != nil {
		if _, ok := apperror.CodeOf(err); !ok {
			err = apperror.ErrUnauthenticated
		}
		h.writeError(w, r, err)
		return
	}
	// Do not establish a HealthOS account or session from an unverified email.
	// The provider owns verification; this gate also protects against bypassing
	// the hosted UI. No email is used to link or recover an existing account.
	if !identity.EmailVerified {
		h.writeError(w, r, apperror.ErrUnauthenticated)
		return
	}
	if _, err := domain.NormalizeContact(domain.ContactEmail, identity.Email); err != nil {
		h.writeError(w, r, apperror.ErrUnauthenticated)
		return
	}
	remote := r.RemoteAddr
	if host, _, splitErr := net.SplitHostPort(remote); splitErr == nil {
		remote = host
	}
	credential, err := h.service.SignIn(r.Context(), identity, r.UserAgent(), remote)
	if err != nil {
		if !isOperationalError(err) || errors.Is(err, domain.ErrInactiveUser) || errors.Is(err, application.ErrInvalidInput) || errors.Is(err, domain.ErrInvalidProfile) {
			err = apperror.ErrUnauthenticated
		}
		h.writeError(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: credential.Token, Path: "/api/v1", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode, Expires: credential.Session.ExpiresAt, MaxAge: int(time.Until(credential.Session.ExpiresAt).Seconds())})
	http.Redirect(w, r, returnTo, http.StatusSeeOther)
}

func (h *Handler) fail(ctx context.Context, stage string) {
	if h.onFailure != nil {
		h.onFailure(ctx, stage)
	}
}

func isOperationalError(err error) bool {
	code, ok := apperror.CodeOf(err)
	if !ok {
		return false
	}
	switch code {
	case apperror.CodeDependencyUnavailable, apperror.CodeTimeout, apperror.CodeCanceled, apperror.CodeInternal:
		return true
	default:
		return false
	}
}

// Authenticate validates the server-side session before propagating the actor.
func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			h.writeError(w, r, apperror.ErrUnauthenticated)
			return
		}
		user, profile, session, err := h.service.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, apperror.ErrUnauthenticated) {
				http.SetCookie(w, expiredCookie(sessionCookie, "/api/v1", h.secure))
			}
			h.writeError(w, r, err)
			return
		}
		ctx := security.WithPrincipal(r.Context(), security.Principal{UserID: user.ID, PublicID: user.PublicID, IdentityID: session.UserIdentityID, SessionID: session.ID})
		ctx = context.WithValue(ctx, principalKey{}, principal{user: user, profile: profile, session: session})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireSameOrigin protects cookie-authenticated state changes.
func (h *Handler) RequireSameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != h.origin {
			h.writeError(w, r, apperror.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p := currentPrincipal(r)
	h.writeSuccess(w, r, http.StatusOK, "Account loaded.", meDataResponse{ID: p.user.ID, PublicID: p.user.PublicID, Status: p.user.Status, Version: p.user.Version, Profile: profileDTO(p.profile)})
}

type meDataResponse struct {
	ID       uuid.UUID            `json:"id"`
	PublicID string               `json:"public_id"`
	Status   domain.AccountStatus `json:"status"`
	Version  int64                `json:"version"`
	Profile  profileResponseDTO   `json:"profile"`
}

type profileResponseDTO struct {
	DisplayName   string    `json:"display_name"`
	GivenName     string    `json:"given_name"`
	MiddleName    *string   `json:"middle_name"`
	FamilyName    *string   `json:"family_name"`
	PreferredName *string   `json:"preferred_name"`
	Locale        string    `json:"locale"`
	Timezone      string    `json:"timezone"`
	Email         string    `json:"email"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	Version       int64     `json:"version"`
}

type sessionResponse struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
	UserAgent string    `json:"user_agent"`
}

type updateProfileRequest struct {
	DisplayName   *string              `json:"display_name" validate:"omitempty,max=200"`
	GivenName     *string              `json:"given_name" validate:"omitempty,max=100"`
	MiddleName    nullableProfileField `json:"middle_name"`
	FamilyName    nullableProfileField `json:"family_name"`
	PreferredName nullableProfileField `json:"preferred_name"`
	Locale        *string              `json:"locale" validate:"omitempty,max=64"`
	Timezone      *string              `json:"timezone" validate:"omitempty,max=128"`
	Version       *int64               `json:"version" validate:"omitempty,gt=0"`
}

type nullableProfileField struct {
	Set   bool
	Value *string
}

func (field *nullableProfileField) UnmarshalJSON(data []byte) error {
	field.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		field.Value = nil
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	field.Value = &value
	return nil
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	var req updateProfileRequest
	if err := request.DecodeObject(w, r, maxRequestBodyBytes, &req); err != nil {
		h.writeError(w, r, err)
		return
	}
	if err := validation.Struct(req); err != nil {
		h.writeValidationError(w, r, err)
		return
	}
	profile, err := h.service.UpdateProfile(r.Context(), currentPrincipal(r).user.ID, application.ProfilePatch{
		DisplayName:     req.DisplayName,
		GivenName:       req.GivenName,
		MiddleName:      application.NullableStringPatch{Set: req.MiddleName.Set, Value: req.MiddleName.Value},
		FamilyName:      application.NullableStringPatch{Set: req.FamilyName.Set, Value: req.FamilyName.Value},
		PreferredName:   application.NullableStringPatch{Set: req.PreferredName.Set, Value: req.PreferredName.Value},
		Locale:          req.Locale,
		Timezone:        req.Timezone,
		ExpectedVersion: req.Version,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeSuccess(w, r, http.StatusOK, "Profile updated.", profileDTO(profile))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := h.service.RevokeCurrent(r.Context(), cookie.Value); err != nil {
			h.writeError(w, r, err)
			return
		}
	}
	http.SetCookie(w, expiredCookie(sessionCookie, "/api/v1", h.secure))
	h.writeSuccess(w, r, http.StatusNoContent, "", nil)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := h.service.RevokeAllSessions(r.Context(), currentPrincipal(r).user.ID); err != nil {
		h.writeError(w, r, err)
		return
	}
	http.SetCookie(w, expiredCookie(sessionCookie, "/api/v1", h.secure))
	h.writeSuccess(w, r, http.StatusNoContent, "", nil)
}

func (h *Handler) sessions(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.ListSessions(r.Context(), currentPrincipal(r).user.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	result := make([]sessionResponse, 0, len(items))
	for _, s := range items {
		result = append(result, sessionResponse{ID: s.ID, CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt, Current: s.ID == currentPrincipal(r).session.ID, UserAgent: s.UserAgent})
	}
	h.writeSuccess(w, r, http.StatusOK, "Sessions loaded.", struct {
		Sessions []sessionResponse `json:"sessions"`
	}{Sessions: result})
}

func (h *Handler) revokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "sessionID"))
	if err != nil {
		h.writeError(w, r, apperror.ErrNotFound)
		return
	}
	p := currentPrincipal(r)
	if err := h.service.RevokeSession(r.Context(), p.user.ID, id); err != nil {
		h.writeError(w, r, err)
		return
	}
	if id == p.session.ID {
		http.SetCookie(w, expiredCookie(sessionCookie, "/api/v1", h.secure))
	}
	h.writeSuccess(w, r, http.StatusNoContent, "", nil)
}

func (h *Handler) writeSuccess(w http.ResponseWriter, r *http.Request, status int, message string, data any) {
	if err := response.WriteSuccess(w, r, status, message, data); err != nil {
		h.fail(r.Context(), "identity_response_write")
	}
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var operation *application.OperationError
	if errors.As(err, &operation) {
		h.fail(r.Context(), "identity_"+operation.Stage)
	}
	if writeErr := response.WriteError(w, r, err); writeErr != nil {
		h.fail(r.Context(), "identity_response_write")
	}
}

func (h *Handler) writeValidationError(w http.ResponseWriter, r *http.Request, err error) {
	if writeErr := response.WriteValidationError(w, r, err); writeErr != nil {
		h.fail(r.Context(), "identity_response_write")
	}
}

func currentPrincipal(r *http.Request) principal {
	return r.Context().Value(principalKey{}).(principal)
}

func profileDTO(p domain.UserProfile) profileResponseDTO {
	return profileResponseDTO{DisplayName: p.DisplayName, GivenName: p.GivenName, MiddleName: p.MiddleName, FamilyName: p.FamilyName, PreferredName: p.PreferredName, Locale: p.Locale, Timezone: p.Timezone, Email: p.Email, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, Version: p.Version}
}

func safeReturnTo(value string) string {
	if value == "" {
		return "/"
	}
	if len(value) > 512 || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\\\r\n") {
		return "/"
	}
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n") {
		return "/"
	}
	return value
}

func exactlyOne(values []string) (string, bool) {
	if len(values) != 1 || values[0] == "" {
		return "", false
	}
	return values[0], true
}

func expiredCookie(name, path string, secure bool) *http.Cookie {
	return &http.Cookie{Name: name, Value: "", Path: path, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0)}
}
