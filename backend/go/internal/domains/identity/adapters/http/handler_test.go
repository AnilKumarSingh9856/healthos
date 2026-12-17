package http

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/security"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
)

type testRepo struct {
	user       domain.User
	profile    domain.UserProfile
	session    domain.ApplicationSession
	digest     [32]byte
	sessionErr error
}

func (r *testRepo) ResolveOrCreate(context.Context, domain.UserIdentity, time.Time) (domain.User, domain.UserIdentity, error) {
	return r.user, domain.UserIdentity{}, nil
}
func (r *testRepo) User(context.Context, uuid.UUID) (domain.User, error) { return r.user, nil }
func (r *testRepo) UpdateUserStatus(context.Context, domain.User, int64) (domain.User, error) {
	return r.user, nil
}
func (r *testRepo) SyncPhone(context.Context, uuid.UUID, uuid.UUID, domain.PhoneObservation) error {
	return nil
}
func (r *testRepo) Contacts(_ context.Context, userID uuid.UUID) ([]domain.UserContact, error) {
	if userID != r.user.ID {
		return nil, application.ErrNotFound
	}
	return []domain.UserContact{{ID: uuid.New(), UserID: userID, Type: domain.ContactPhone, Value: "+12025550101"}}, nil
}
func (r *testRepo) RevokeIdentity(context.Context, uuid.UUID, uuid.UUID, time.Time) error { return nil }
func (r *testRepo) Profile(context.Context, uuid.UUID) (domain.UserProfile, error) {
	return r.profile, nil
}
func (r *testRepo) UpdateProfile(_ context.Context, p domain.UserProfile) (domain.UserProfile, error) {
	if r.profile.DisplayName == "" {
		r.profile.DisplayName = p.DisplayName
	}
	if r.profile.GivenName == "" {
		r.profile.GivenName = p.GivenName
	}
	if r.profile.FamilyName == nil || *r.profile.FamilyName == "" {
		r.profile.FamilyName = p.FamilyName
	}
	r.profile.UpdatedAt = p.UpdatedAt
	return r.profile, nil
}
func (r *testRepo) UpdateEditableProfile(_ context.Context, userID uuid.UUID, patch application.ProfilePatch, updatedAt time.Time) (domain.UserProfile, error) {
	if userID != r.profile.UserID {
		return domain.UserProfile{}, application.ErrNotFound
	}
	if patch.ExpectedVersion != nil && *patch.ExpectedVersion != r.profile.Version {
		return domain.UserProfile{}, apperror.ErrConflict
	}
	if patch.DisplayName != nil {
		r.profile.DisplayName = *patch.DisplayName
	}
	if patch.GivenName != nil {
		r.profile.GivenName = *patch.GivenName
	}
	if patch.FamilyName.Set {
		r.profile.FamilyName = patch.FamilyName.Value
	}
	if patch.MiddleName.Set {
		r.profile.MiddleName = patch.MiddleName.Value
	}
	if patch.PreferredName.Set {
		r.profile.PreferredName = patch.PreferredName.Value
	}
	if patch.Locale != nil {
		r.profile.Locale = *patch.Locale
	}
	if patch.Timezone != nil {
		r.profile.Timezone = *patch.Timezone
	}
	r.profile.UpdatedAt = updatedAt
	r.profile.Version++
	return r.profile, nil
}
func (r *testRepo) CreateSession(_ context.Context, s domain.ApplicationSession, d [32]byte) error {
	r.session, r.digest = s, d
	return nil
}
func (r *testRepo) SessionByDigest(_ context.Context, d [32]byte, now time.Time) (domain.ApplicationSession, error) {
	if r.sessionErr != nil {
		return domain.ApplicationSession{}, r.sessionErr
	}
	if d != r.digest || !r.session.ActiveAt(now) {
		return domain.ApplicationSession{}, application.ErrNotFound
	}
	return r.session, nil
}
func (r *testRepo) Sessions(_ context.Context, uid uuid.UUID, now time.Time) ([]domain.ApplicationSession, error) {
	if uid == r.user.ID && r.session.ActiveAt(now) {
		return []domain.ApplicationSession{r.session}, nil
	}
	return []domain.ApplicationSession{}, nil
}
func (r *testRepo) RevokeSession(_ context.Context, uid, sid uuid.UUID, now time.Time) (bool, error) {
	if uid != r.user.ID || sid != r.session.ID {
		return false, nil
	}
	r.session.RevokedAt = &now
	return true, nil
}
func (r *testRepo) RevokeProviderSession(_ context.Context, binding [32]byte, now time.Time) error {
	if r.session.ProviderSessionDigest != nil && *r.session.ProviderSessionDigest == binding {
		r.session.RevokedAt = &now
	}
	return nil
}
func (r *testRepo) RevokeAllSessions(_ context.Context, uid uuid.UUID, now time.Time) error {
	if r.user.ID == uid {
		r.session.RevokedAt = &now
	}
	return nil
}

func (r *testRepo) RevokeByDigest(_ context.Context, d [32]byte, now time.Time) error {
	if d == r.digest {
		r.session.RevokedAt = &now
	}
	return nil
}
func (r *testRepo) CreateLoginTransaction(context.Context, application.LoginTransaction) error {
	return nil
}
func (r *testRepo) ConsumeLoginTransaction(context.Context, string, time.Time) (application.LoginTransaction, bool, error) {
	return application.LoginTransaction{}, false, nil
}

type testOIDC struct{}

func (testOIDC) Begin(context.Context, string) (string, string, error) {
	return "https://id.example/authorize", strings.Repeat("t", 43), nil
}
func (testOIDC) VerifyLogoutToken(context.Context, string) ([32]byte, error) {
	return [32]byte{}, apperror.ErrUnauthenticated
}
func (testOIDC) AccountSettingsURL() string { return "https://id.example/ui/console/users/me" }
func (testOIDC) BeginRecovery(context.Context, string) (string, string, error) {
	return "https://id.example/authorize?prompt=login", strings.Repeat("t", 43), nil
}
func (testOIDC) BeginRegistration(context.Context, string) (string, string, error) {
	return "https://id.example/authorize?prompt=create", strings.Repeat("t", 43), nil
}
func (testOIDC) Complete(context.Context, string, string, string) (application.VerifiedIdentity, string, error) {
	return application.VerifiedIdentity{}, "/", nil
}

func testHandler(t *testing.T) (*Handler, *testRepo, string) {
	t.Helper()
	now := time.Now().UTC()
	publicID, err := identifier.NewPublicID(identifier.UserPrefix)
	if err != nil {
		t.Fatal(err)
	}
	familyName := "Person"
	r := &testRepo{user: domain.User{ID: uuid.New(), PublicID: publicID, Status: domain.AccountActive, CreatedAt: now, UpdatedAt: now, Version: 1}, profile: domain.UserProfile{UserID: uuid.New(), DisplayName: "Synthetic User", GivenName: "Synthetic", FamilyName: &familyName, Email: "synthetic@example.test", Locale: "en", Timezone: "UTC", CreatedAt: now, UpdatedAt: now, Version: 1}, session: domain.ApplicationSession{ID: uuid.New(), UserID: uuid.New(), UserIdentityID: uuid.New(), CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}}
	r.profile.UserID, r.session.UserID = r.user.ID, r.user.ID
	token := strings.Repeat("s", 43)
	r.digest = sha256.Sum256([]byte(token))
	s := application.NewService(r, r, r, time.Hour)
	h, err := New(s, testOIDC{}, "http://localhost:18080/api/v1/auth/callback", false)
	if err != nil {
		t.Fatal(err)
	}
	return h, r, token
}

func TestAuthenticationRequiresServerSession(t *testing.T) {
	h, _, _ := testHandler(t)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestMePreservesLegacyAndNewUserIDs(t *testing.T) {
	v7, err := identifier.NewUUIDv7()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{uuid.New(), v7} {
		h, repo, token := testHandler(t)
		repo.user.ID, repo.profile.UserID, repo.session.UserID = id, id, id
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		w := httptest.NewRecorder()
		h.Routes().ServeHTTP(w, req)
		var body struct {
			Success bool `json:"success"`
			Data    struct {
				ID       string `json:"id"`
				PublicID string `json:"public_id"`
			} `json:"data"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil ||
			!body.Success || body.Data.ID != id.String() || body.Data.PublicID != repo.user.PublicID {
			t.Fatalf("unexpected /me identifiers for UUIDv%d", id.Version())
		}
	}
}

func TestHeadProfileReturnsHeadersWithoutBody(t *testing.T) {
	h, _, token := testHandler(t)
	req := httptest.NewRequest(http.MethodHead, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Length") == "" {
		t.Fatalf("HEAD response must contain representation headers only: status=%d headers=%v body=%q", w.Code, w.Header(), w.Body.String())
	}
}

func TestLoginCookieIsSecureWhenConfigured(t *testing.T) {
	h, _, _ := testHandler(t)
	secureHandler, err := New(h.service, testOIDC{}, "https://healthos.example/api/v1/auth/callback", true)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	secureHandler.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", nil))
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly {
		t.Fatalf("secure runtime did not set a Secure, HttpOnly cookie: %#v", cookies)
	}
}

func TestPersonalProfileAndStrictPatch(t *testing.T) {
	h, repo, token := testHandler(t)
	routes := h.Routes()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Synthetic User") || !strings.Contains(w.Body.String(), repo.user.PublicID) {
		t.Fatalf("profile response: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"success":true`) || !strings.Contains(w.Body.String(), `"data":`) {
		t.Fatalf("profile response did not use the success envelope: %s", w.Body.String())
	}
	bad := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"display_name":"changed","status":"admin"}`))
	bad.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	bad.Header.Set("Origin", "http://localhost:18080")
	bad.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, bad)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown fields accepted: %d", w.Code)
	}
	csrf := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"display_name":"changed"}`))
	csrf.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	csrf.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, csrf)
	if w.Code != http.StatusForbidden {
		t.Fatalf("missing Origin accepted: %d", w.Code)
	}

	patch := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"display_name":"Updated"}`))
	patch.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	patch.Header.Set("Origin", "http://localhost:18080")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, patch)
	if w.Code != http.StatusOK || repo.profile.DisplayName != "Updated" || repo.profile.GivenName != "Synthetic" || repo.profile.FamilyName == nil || *repo.profile.FamilyName != "Person" || repo.profile.Email != "synthetic@example.test" {
		t.Fatalf("partial patch changed omitted or provider-owned fields: %d %#v %s", w.Code, repo.profile, w.Body.String())
	}

	clear := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"given_name":""}`))
	clear.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	clear.Header.Set("Origin", "http://localhost:18080")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, clear)
	if w.Code != http.StatusOK || repo.profile.GivenName != "" || repo.profile.DisplayName != "Updated" {
		t.Fatalf("explicit empty field did not clear only the requested value: %d %#v %s", w.Code, repo.profile, w.Body.String())
	}
	setNullable := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"middle_name":"Middle","preferred_name":"Preferred","version":3}`))
	setNullable.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	setNullable.Header.Set("Origin", "http://localhost:18080")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, setNullable)
	if w.Code != http.StatusOK || repo.profile.MiddleName == nil || repo.profile.PreferredName == nil || repo.profile.Version != 4 {
		t.Fatalf("nullable profile fields not set with optimistic version: %d %#v %s", w.Code, repo.profile, w.Body.String())
	}
	clearFamily := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"family_name":null,"version":4}`))
	clearFamily.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	clearFamily.Header.Set("Origin", "http://localhost:18080")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, clearFamily)
	if w.Code != http.StatusOK || repo.profile.FamilyName != nil || repo.profile.Version != 5 {
		t.Fatalf("nullable family name not cleared with optimistic version: %d %#v %s", w.Code, repo.profile, w.Body.String())
	}
	clearNullable := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"middle_name":null,"version":5}`))
	clearNullable.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	clearNullable.Header.Set("Origin", "http://localhost:18080")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, clearNullable)
	if w.Code != http.StatusOK || repo.profile.MiddleName != nil || repo.profile.PreferredName == nil {
		t.Fatalf("explicit null did not clear only the requested field: %d %#v %s", w.Code, repo.profile, w.Body.String())
	}
	stale := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"display_name":"stale","version":4}`))
	stale.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	stale.Header.Set("Origin", "http://localhost:18080")
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, stale)
	if w.Code != http.StatusConflict {
		t.Fatalf("stale profile version returned %d: %s", w.Code, w.Body.String())
	}
}

func TestProfileValidationAndMalformedJSONUseErrorEnvelope(t *testing.T) {
	h, _, token := testHandler(t)
	routes := h.Routes()
	for _, tc := range []struct {
		name string
		body string
		code string
	}{
		{name: "invalid field", body: `{"display_name":"` + strings.Repeat("x", 201) + `"}`, code: "invalid_request"},
		{name: "malformed JSON", body: `{"display_name":`, code: "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(tc.body))
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
			req.Header.Set("Origin", "http://localhost:18080")
			w := httptest.NewRecorder()
			routes.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"success":false`) || !strings.Contains(w.Body.String(), `"error_code":"`+tc.code+`"`) {
				t.Fatalf("unexpected error response: %d %s", w.Code, w.Body.String())
			}
			if tc.name == "invalid field" && !strings.Contains(w.Body.String(), `"field":"display_name"`) {
				t.Fatalf("field validation error missing: %s", w.Body.String())
			}
		})
	}
}

func TestProfilePatchRejectsOversizedJSON(t *testing.T) {
	h, _, token := testHandler(t)
	body := `{"display_name":"` + strings.Repeat("x", 17<<10) + `"}`
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	req.Header.Set("Origin", "http://localhost:18080")
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), `"error_code":"payload_too_large"`) {
		t.Fatalf("oversized request was not reported safely: %d %s", w.Code, w.Body.String())
	}
}

func TestSessionDependencyFailureIsNotReportedAsUnauthenticated(t *testing.T) {
	h, repo, token := testHandler(t)
	repo.sessionErr = apperror.Wrap(errors.New("synthetic database error"), apperror.CodeDependencyUnavailable)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"error_code":"dependency_unavailable"`) {
		t.Fatalf("dependency failure mapped incorrectly: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "synthetic database error") {
		t.Fatal("dependency details leaked to the response")
	}
}

func TestInvalidSessionIdentifierUsesNotFoundEnvelope(t *testing.T) {
	h, _, token := testHandler(t)
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/me/sessions/not-a-uuid", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	req.Header.Set("Origin", "http://localhost:18080")
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"error_code":"not_found"`) {
		t.Fatalf("invalid identifier response: %d %s", w.Code, w.Body.String())
	}
}

func TestCrossUserSessionRevocationIsHiddenAsNotFound(t *testing.T) {
	h, _, token := testHandler(t)
	foreignSessionID := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/me/sessions/"+foreignSessionID.String(), nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	req.Header.Set("Origin", "http://localhost:18080")
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"error_code":"not_found"`) {
		t.Fatalf("cross-user session should be indistinguishable from unknown: %d %s", w.Code, w.Body.String())
	}
}

func TestIdentityRouterUsesStandardErrorsForUnknownRoutesAndMethods(t *testing.T) {
	h, _, token := testHandler(t)
	for _, test := range []struct {
		method, path, code string
		status             int
	}{
		{method: http.MethodGet, path: "/api/v1/unknown", code: "not_found", status: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/v1/me", code: "method_not_allowed", status: http.StatusMethodNotAllowed},
	} {
		req := httptest.NewRequest(test.method, test.path, nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		w := httptest.NewRecorder()
		h.Routes().ServeHTTP(w, req)
		if w.Code != test.status || !strings.Contains(w.Body.String(), `"error_code":"`+test.code+`"`) {
			t.Fatalf("%s %s returned %d %s", test.method, test.path, w.Code, w.Body.String())
		}
		if test.status == http.StatusMethodNotAllowed && !strings.Contains(w.Header().Get("Allow"), http.MethodGet) {
			t.Fatalf("unsupported identity method omitted Allow header: %v", w.Header())
		}
	}
}

func TestLoginUsesHttpOnlyTransactionCookieAndSafeReturnPath(t *testing.T) {
	h, _, _ := testHandler(t)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login?return_to=https://evil.example", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://id.example/authorize" {
		t.Fatalf("login response %d %q", w.Code, w.Header().Get("Location"))
	}
	cookie := w.Result().Cookies()[0]
	if cookie.Name != transactionCookie || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Value != strings.Repeat("t", 43) {
		t.Fatalf("unsafe transaction cookie: %#v", cookie)
	}
}

func TestAuthenticatedPrincipalBoundary(t *testing.T) {
	h, repo, token := testHandler(t)
	observed := false
	handler := h.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := security.PrincipalFromContext(r.Context())
		observed = ok && p.UserID == repo.user.ID && p.PublicID == repo.user.PublicID && p.IdentityID == repo.session.UserIdentityID && p.SessionID == repo.session.ID
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	req.Header.Set("X-User-ID", uuid.NewString())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || !observed {
		t.Fatal("validated actor was not propagated")
	}
}

func TestLogoutAllRequiresSessionAndSameOrigin(t *testing.T) {
	h, repo, token := testHandler(t)
	routes := h.Routes()
	for _, test := range []struct {
		token, origin string
		want          int
	}{
		{"", "http://localhost:18080", http.StatusUnauthorized},
		{token, "https://other.example", http.StatusForbidden},
		{token, "http://localhost:18080", http.StatusNoContent},
		{token, "http://localhost:18080", http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout-all", nil)
		req.Header.Set("Origin", test.origin)
		if test.token != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: test.token})
		}
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		if w.Code != test.want {
			t.Fatalf("status=%d want=%d", w.Code, test.want)
		}
		if test.want == http.StatusNoContent && (repo.session.RevokedAt == nil || w.Body.Len() != 0 || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0")) {
			t.Fatal("logout all did not revoke the session and clear its cookie")
		}
	}
}

func TestRegistrationRedirectUsesProtectedTransactionCookie(t *testing.T) {
	h, _, _ := testHandler(t)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/register", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://id.example/authorize?prompt=create" {
		t.Fatal("registration did not delegate to provider")
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != transactionCookie || !cookies[0].HttpOnly || cookies[0].Path != "/api/v1/auth/callback" {
		t.Fatal("registration transaction cookie missing")
	}
}

type claimsOIDC struct {
	testOIDC
	claims application.VerifiedIdentity
}

func (c claimsOIDC) Complete(context.Context, string, string, string) (application.VerifiedIdentity, string, error) {
	return c.claims, "/", nil
}

func TestCallbackRejectsUnverifiedOrMissingEmailBeforeAccountCreation(t *testing.T) {
	for _, claims := range []application.VerifiedIdentity{
		{Issuer: "https://id.example", Subject: "unverified", Email: "unverified@example.test"},
		{Issuer: "https://id.example", Subject: "missing", EmailVerified: true},
		{Issuer: "https://id.example", Subject: "malformed", EmailVerified: true, Email: "invalid"},
	} {
		// A nil service intentionally proves that no account/session use case is reached.
		h, err := New(nil, claimsOIDC{claims: claims}, "http://localhost:18080/api/v1/auth/callback", false)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/callback?state=synthetic&code=synthetic", nil)
		req.AddCookie(&http.Cookie{Name: transactionCookie, Value: strings.Repeat("t", 43)})
		w := httptest.NewRecorder()
		h.Routes().ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), claims.Subject) {
			t.Fatalf("unverified identity callback status=%d", w.Code)
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == sessionCookie {
				t.Fatal("unverified callback created an application session cookie")
			}
		}
	}
}

func TestContactRoutesRequireAuthenticatedOwner(t *testing.T) {
	h, _, token := testHandler(t)
	routes := h.Routes()
	for _, path := range []string{"/api/v1/me/contacts", "/api/v1/me/contact-settings"} {
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatal("anonymous contact route was accepted")
		}
		req := httptest.NewRequest(http.MethodGet, path+"?user_id="+uuid.NewString()+"&return_to=https://untrusted.example", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		w = httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		if path == "/api/v1/me/contacts" {
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "+12025550101") || strings.Contains(w.Body.String(), "verified_identity_id") {
				t.Fatal("contact route did not return the safe owner-scoped projection")
			}
		} else if w.Code != http.StatusFound || w.Header().Get("Location") != "https://id.example/ui/console/users/me" {
			t.Fatal("contact settings did not redirect to the fixed provider URL")
		}
	}
}

func TestRecoveryAndSecuritySettingsRoutes(t *testing.T) {
	h, _, token := testHandler(t)
	routes := h.Routes()
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/auth/recover?email=ignored@example.test", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://id.example/authorize?prompt=login" {
		t.Fatal("recovery must not look up an account or expose its existence")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/security-settings", nil)
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatal("security settings require authentication")
	}
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	w = httptest.NewRecorder()
	routes.ServeHTTP(w, req)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://id.example/ui/console/users/me" {
		t.Fatal("security settings must use the configured provider")
	}
}

func TestBackchannelLogoutRejectsUnverifiedToken(t *testing.T) {
	h, _, _ := testHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/backchannel-logout", strings.NewReader("logout_token=synthetic"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatal("unverified logout token was accepted")
	}
}
