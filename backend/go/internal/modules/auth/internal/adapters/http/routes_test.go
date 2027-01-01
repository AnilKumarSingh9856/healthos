package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/password"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/token"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/actor"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestDuplicateAuthorization(t *testing.T) {
	signer, err := token.New("dev", map[string][]byte{"dev": make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	h := Handler{Signer: signer, Logger: slog.Default()}
	raw, err := signer.Issue(uuid.New(), 1)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Add("Authorization", "Bearer "+raw)
	req.Header.Add("Authorization", "Bearer "+raw)
	w := httptest.NewRecorder()
	h.authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unauthorized request passed") })).ServeHTTP(w, req)
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("missing challenge")
	}
}

type authenticationStore struct {
	email       string
	version     int64
	err         error
	reads       int
	verifiedErr error
	ipErr       error
	peer        netip.Addr
	reserved    time.Time
	reserveErr  error
}

func (*authenticationStore) Reserve(context.Context, application.Challenge, application.Policy) (time.Time, error) {
	panic("unexpected Reserve")
}
func (*authenticationStore) Pending(context.Context, [32]byte) (string, error) {
	panic("unexpected Pending")
}
func (*authenticationStore) Activate(context.Context, string, [32]byte, string) error {
	panic("unexpected Activate")
}
func (*authenticationStore) Credential(context.Context, string) (application.Credential, error) {
	panic("unexpected Credential")
}
func (s *authenticationStore) VerifiedCredential(context.Context, string) (uuid.UUID, error) {
	return uuid.New(), s.verifiedErr
}
func (s *authenticationStore) ReserveRecovery(context.Context, application.RecoveryChallenge, application.RecoveryPolicy) (time.Time, error) {
	return s.reserved, s.reserveErr
}
func (*authenticationStore) PendingRecovery(context.Context, [32]byte) (uuid.UUID, error) {
	panic("unexpected PendingRecovery")
}
func (*authenticationStore) ResetRecovery(context.Context, uuid.UUID, [32]byte, string) error {
	panic("unexpected ResetRecovery")
}
func (s *authenticationStore) TakeRecoveryIP(_ context.Context, _ application.RecoveryEndpoint, ip netip.Addr) (bool, error) {
	s.peer = ip
	return true, s.ipErr
}
func (*authenticationStore) CleanupRecovery(context.Context) (int64, int64, error) {
	panic("unexpected CleanupRecovery")
}
func (s *authenticationStore) AccountCredential(context.Context, uuid.UUID) (string, int64, error) {
	s.reads++
	return s.email, s.version, s.err
}

type authenticationAccounts struct {
	calls  int
	public string
	err    error
}

func (a *authenticationAccounts) ActivePublicID(context.Context, uuid.UUID) (string, error) {
	a.calls++
	return a.public, a.err
}

func TestInvalidJWTRejectedBeforeDatabaseAccess(t *testing.T) {
	key := make([]byte, 32)
	signer, err := token.New("dev", map[string][]byte{"dev": key})
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	now := time.Now().Truncate(time.Second)
	claims := jwt.MapClaims{
		"iss": "healthos-api", "aud": "healthos-client", "sub": id.String(),
		"iat": now.Unix(), "exp": now.Add(token.Lifetime).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tok.Header["kid"] = "dev"
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	store := &authenticationStore{email: "person@example.test", version: 1}
	h := Handler{
		Signer: signer, Logger: slog.Default(),
		Service: application.Service{Store: store},
	}
	req := httptest.NewRequest("GET", "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	w := httptest.NewRecorder()
	h.authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("claimless JWT passed authentication")
	})).ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized || store.reads != 0 {
		t.Fatalf("status=%d database reads=%d", w.Code, store.reads)
	}
}

func TestProtectedRequestFailsClosedAndMeReusesValidationResults(t *testing.T) {
	id := uuid.New()
	key := make([]byte, 32)
	signer, err := token.New("dev", map[string][]byte{"dev": key})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := signer.Issue(id, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("dependency failure", func(t *testing.T) {
		store := &authenticationStore{err: apperror.ErrDependencyUnavailable}
		accounts := &authenticationAccounts{}
		h := Handler{
			Signer: signer, Logger: slog.Default(),
			Service: application.Service{Store: store, Accounts: accounts},
		}
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+raw)
		w := httptest.NewRecorder()
		h.authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("database failure passed authentication")
		})).ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable || store.reads != 1 || accounts.calls != 0 {
			t.Fatalf("status=%d auth reads=%d identity reads=%d", w.Code, store.reads, accounts.calls)
		}
	})
	t.Run("validated projection reused by me", func(t *testing.T) {
		store := &authenticationStore{email: "person@example.test", version: 4}
		accounts := &authenticationAccounts{public: "usr-0123456789abcdef"}
		h := Handler{
			Signer: signer, Logger: slog.Default(),
			Service: application.Service{Store: store, Accounts: accounts},
		}
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+raw)
		w := httptest.NewRecorder()
		var authenticated actor.Actor
		h.authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authenticated, _ = actor.FromContext(r.Context())
			h.me(w, r)
		})).ServeHTTP(w, req)
		if w.Code != http.StatusOK || store.reads != 1 || accounts.calls != 1 {
			t.Fatalf("status=%d auth reads=%d identity reads=%d", w.Code, store.reads, accounts.calls)
		}
		if authenticated.UserID != id {
			t.Fatalf("invalid actor handoff: %+v", authenticated)
		}
		var body struct {
			Data map[string]string `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Data["email"] != store.email {
			t.Fatalf("invalid /me response: %v %s", err, w.Body.String())
		}
	})
}

func TestForgotPasswordMasksServiceFailuresButNotAdmissionFailures(t *testing.T) {
	newHandler := func(store *authenticationStore) *Handler {
		return &Handler{
			Failures: &RecoveryFailures{},
			Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
			Validate: validation.New(),
			Service:  application.Service{Store: store},
		}
	}
	request := func(h *Handler) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password",
			strings.NewReader(`{"email":"person@example.test"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.forgotPassword(w, req)
		return w
	}

	unknown := request(newHandler(&authenticationStore{verifiedErr: apperror.ErrUnauthenticated}))
	dependencyFailure := request(newHandler(&authenticationStore{verifiedErr: apperror.ErrDependencyUnavailable}))
	if unknown.Code != http.StatusAccepted || dependencyFailure.Code != unknown.Code ||
		dependencyFailure.Body.String() != unknown.Body.String() {
		t.Fatalf("forgot responses differ: unknown=%d %s dependency=%d %s",
			unknown.Code, unknown.Body.String(), dependencyFailure.Code, dependencyFailure.Body.String())
	}

	admissionFailure := request(newHandler(&authenticationStore{ipErr: apperror.ErrDependencyUnavailable}))
	if admissionFailure.Code != http.StatusServiceUnavailable {
		t.Fatalf("IP admission failure status=%d", admissionFailure.Code)
	}
}

func TestIPLimit(t *testing.T) {
	l := limits{clients: make(map[string]entry)}
	for range 30 {
		if !l.allow("ip:1", 30) {
			t.Fatal("early limit")
		}
	}
	if l.allow("ip:1", 30) || !l.allow("ip:2", 30) {
		t.Fatal("IP isolation")
	}
}

func TestAdmission(t *testing.T) {
	l := limits{clients: make(map[string]entry)}
	var wg sync.WaitGroup
	admitted := make(chan bool, 100)
	for range 100 {
		wg.Go(func() {
			if l.allow("same", 10) {
				admitted <- true
			}
		})
	}
	wg.Wait()
	if len(admitted) != 10 {
		t.Fatal(len(admitted))
	}
	for i := range 4095 {
		l.clients[string(rune(i))] = entry{last: time.Now().Add(-6 * time.Minute)}
	}
	if l.allow("new", 1) {
		t.Fatal("capacity exceeded")
	}
	l.sweep = time.Time{}
	if !l.allow("new", 1) || len(l.clients) != 2 {
		t.Fatal("cleanup")
	}
}

func TestStrictInput(t *testing.T) {
	h := Handler{Validate: validation.New(), limits: limits{clients: make(map[string]entry)}}
	for _, body := range []string{
		`{"email":"a@example.test","email":"b@example.test","password":"synthetic"}`,
		`{"Email":"a@example.test","password":"synthetic"}`,
		`{"email":"a@example.test","password":"synthetic","extra":true}`,
		`{"email":"a@example.test","password":"synthetic"}{}`,
		`{"email":"a@example.test","password":"` + strings.Repeat("é", 513) + `"}`,
	} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if err := h.read(httptest.NewRecorder(), req, &loginRequest{}); err == nil {
			t.Fatal("accepted malformed input")
		}
	}
}

func TestDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	deadline(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		end, ok := r.Context().Deadline()
		if !ok || time.Until(end) > 7*time.Second {
			t.Fatal("missing operation budget")
		}
		cancel()
		if !errors.Is(r.Context().Err(), context.Canceled) {
			t.Fatal("lost cancellation")
		}
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/", nil))
}

func TestCredentialIntegrityAudit(t *testing.T) {
	var log strings.Builder
	h := Handler{Logger: slog.New(slog.NewJSONHandler(&log, nil))}
	r := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader("private input"))
	h.audit(r, "auth.login", apperror.Wrap(password.ErrIntegrity, apperror.CodeUnauthenticated))
	if !strings.Contains(log.String(), "credential_integrity") || strings.Contains(log.String(), "private input") {
		t.Fatal("incorrect audit")
	}
}

type failedDelivery struct{}

func (failedDelivery) SendRecovery(context.Context, uuid.UUID, string, string, time.Time) error {
	return errors.New("private detail")
}

func TestRecoveryFailureAggregation(t *testing.T) {
	var logs strings.Builder
	store := &authenticationStore{}
	accounts := &authenticationAccounts{}
	h := Handler{Failures: &RecoveryFailures{}, Logger: slog.New(slog.NewJSONHandler(&logs, nil)), Validate: validation.New(), Service: application.Service{Store: store, Accounts: accounts, RecoveryDelivery: failedDelivery{}}}
	var body string
	request := func() {
		req := httptest.NewRequest("POST", "/", strings.NewReader(`{"email":"private@example.test"}`))
		req.RemoteAddr = "[::ffff:192.0.2.1]:123"
		req.Header.Set("X-Forwarded-For", "192.0.2.2")
		req.Header.Set("Forwarded", "for=192.0.2.3")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.forgotPassword(w, req)
		if body == "" {
			body = w.Body.String()
		}
		if w.Code != 202 || w.Body.String() != body || store.peer.String() != "192.0.2.1" {
			t.Fatal("response or peer changed")
		}
	}
	request() // suppressed
	store.verifiedErr = apperror.ErrUnauthenticated
	request()
	store.verifiedErr = nil
	accounts.err = apperror.ErrUnauthenticated
	request()
	h.Failures.Flush(h.Logger)
	if strings.Contains(logs.String(), "operational") {
		t.Fatal("suppression reported")
	}
	accounts.err = apperror.ErrDependencyUnavailable
	request()
	accounts.err = nil
	for _, err := range []error{context.Canceled, context.DeadlineExceeded, apperror.ErrInternal, errors.New("private database failure")} {
		store.verifiedErr = err
		request()
	}
	store.verifiedErr = nil
	store.reserveErr = apperror.ErrDependencyUnavailable
	request()
	store.reserveErr = nil
	store.reserved = time.Now().Add(time.Hour)
	request()
	if strings.Contains(logs.String(), "private") || strings.Count(logs.String(), `"outcome":"accepted"`) != 10 || strings.Contains(logs.String(), "operational") {
		t.Fatal("unsafe audit")
	}
	logs.Reset()
	h.Failures.Flush(h.Logger)
	h.Failures.Flush(h.Logger)
	if strings.Count(logs.String(), "operational_failures") != 1 || !strings.Contains(logs.String(), `"count":7`) || strings.Contains(logs.String(), "request_id") || strings.Contains(logs.String(), "private") {
		t.Fatal("unsafe aggregate")
	}
}

func TestRecoveryInputBoundaries(t *testing.T) {
	h := Handler{Validate: validation.New()}
	read := func(body string) error {
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		return h.read(httptest.NewRecorder(), req, &resetPassword{})
	}
	for _, n := range []int{14, 15, 512, 513} {
		if err := read(`{"token":"t","password":"` + strings.Repeat("é", n) + `"}`); (err == nil) != (n == 15 || n == 512) {
			t.Fatal(n)
		}
	}
	body := `{"token":"t","password":"synthetic password"}`
	body += strings.Repeat(" ", 4096-len(body))
	if read(body) != nil || !errors.Is(read(body+" "), apperror.ErrPayloadTooLarge) {
		t.Fatal("payload boundary")
	}
	for _, key := range []string{"token", "other"} {
		if !errors.Is(read(`{"token":"t","password":"synthetic password","`+key+`":"bad"}`), apperror.ErrInvalidRequest) {
			t.Fatal(key)
		}
	}
}
