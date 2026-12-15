package identityprovider

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"golang.org/x/oauth2"
)

type memoryTransactions struct {
	mu        sync.Mutex
	values    map[string]application.LoginTransaction
	createErr error
}

func (m *memoryTransactions) CreateLoginTransaction(_ context.Context, t application.LoginTransaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createErr != nil {
		return m.createErr
	}
	m.values[t.ID] = t
	return nil
}
func (m *memoryTransactions) ConsumeLoginTransaction(_ context.Context, id string, now time.Time) (application.LoginTransaction, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.values[id]
	if ok {
		delete(m.values, id)
	}
	return t, ok && now.Before(t.ExpiresAt), nil
}

func TestAuthorizationCodeLoginUsesStateNonceAndS256PKCE(t *testing.T) {
	tx := &memoryTransactions{values: map[string]application.LoginTransaction{}}
	c := &Client{oauth: oauthConfigForTest(), transactions: tx, clock: time.Now}
	authURL, id, err := c.Begin(context.Background(), "/settings")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	for _, key := range []string{"state", "nonce", "code_challenge"} {
		if q.Get(key) == "" {
			t.Fatalf("missing %s", key)
		}
	}
	if q.Get("code_challenge_method") != "S256" || strings.Contains(authURL, "code_verifier") {
		t.Fatalf("PKCE not safely configured: %s", authURL)
	}
	tx.mu.Lock()
	stored, ok := tx.values[id]
	tx.mu.Unlock()
	if !ok || stored.Nonce != q.Get("nonce") || stored.Verifier == "" || stored.StateDigest != sha256.Sum256([]byte(q.Get("state"))) {
		t.Fatal("transaction did not retain state, nonce and verifier server-side")
	}
}

func TestCallbackStateIsOneTimeAndMismatchFailsBeforeCodeExchange(t *testing.T) {
	tx := &memoryTransactions{values: map[string]application.LoginTransaction{}}
	c := &Client{oauth: oauthConfigForTest(), transactions: tx, clock: time.Now}
	_, id, err := c.Begin(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Complete(context.Background(), id, "wrong-state", "synthetic-code"); err != ErrInvalidCallback {
		t.Fatalf("state mismatch accepted: %v", err)
	}
	if _, _, err := c.Complete(context.Background(), id, "wrong-state", "synthetic-code"); err != ErrInvalidCallback {
		t.Fatalf("replayed callback accepted: %v", err)
	}
}

func TestCallbackRejectsMissingParameters(t *testing.T) {
	c := &Client{}
	if _, _, err := c.Complete(context.Background(), "", "", ""); err != ErrInvalidCallback {
		t.Fatalf("accepted empty callback: %v", err)
	}
}

func TestBeginMapsTransactionDependencyFailure(t *testing.T) {
	tx := &memoryTransactions{values: map[string]application.LoginTransaction{}, createErr: errors.New("synthetic datastore detail")}
	c := &Client{oauth: oauthConfigForTest(), transactions: tx, clock: time.Now}
	_, _, err := c.Begin(context.Background(), "/")
	if !errors.Is(err, apperror.ErrDependencyUnavailable) || err.Error() != apperror.CodeDependencyUnavailable.Message() {
		t.Fatalf("dependency error was not safely classified: %v", err)
	}
}

func oauthConfigForTest() oauth2.Config {
	return oauth2.Config{ClientID: "synthetic-client", Endpoint: oauth2.Endpoint{AuthURL: "https://id.example/authorize", TokenURL: "https://id.example/token"}, RedirectURL: "http://localhost/callback"}
}

func TestRegistrationUsesProviderPromptAndSameTransactionSecurity(t *testing.T) {
	tx := &memoryTransactions{values: map[string]application.LoginTransaction{}}
	c := &Client{oauth: oauthConfigForTest(), transactions: tx, clock: time.Now}
	authURL, id, err := c.BeginRegistration(context.Background(), "/welcome")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	stored, ok := tx.values[id]
	if q.Get("prompt") != "create" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("nonce") == "" || !ok || stored.ReturnTo != "/welcome" || stored.Nonce != q.Get("nonce") || stored.StateDigest != sha256.Sum256([]byte(q.Get("state"))) {
		t.Fatal("registration did not use the standard protected authorization flow")
	}
}

func TestUserInfoVerificationIsBoundToItsEmailClaim(t *testing.T) {
	for _, tc := range []struct {
		name         string
		token, info  identityClaims
		wantEmail    string
		wantVerified bool
		wantErr      bool
	}{
		{"fallback without proof", identityClaims{EmailVerified: true}, identityClaims{Email: "first@example.test"}, "first@example.test", false, false},
		{"conflicting addresses", identityClaims{Email: "first@example.test", EmailVerified: true}, identityClaims{Email: "other@example.test"}, "first@example.test", true, true},
		{"missing proof", identityClaims{Email: "first@example.test", EmailVerified: true}, identityClaims{Email: "first@example.test"}, "first@example.test", false, false},
		{"proof without address", identityClaims{Email: "first@example.test"}, identityClaims{EmailVerified: true}, "first@example.test", false, false},
		{"verified userinfo", identityClaims{}, identityClaims{Email: "first@example.test", EmailVerified: true}, "first@example.test", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := tc.token
			err := claims.mergeUserInfo(tc.info)
			if (err != nil) != tc.wantErr || claims.Email != tc.wantEmail || claims.EmailVerified != tc.wantVerified {
				t.Fatal("email verification provenance was not preserved")
			}
		})
	}
}

func TestRecoveryStartsFreshProtectedAuthorization(t *testing.T) {
	tx := &memoryTransactions{values: map[string]application.LoginTransaction{}}
	c := &Client{oauth: oauthConfigForTest(), transactions: tx, clock: time.Now}
	raw, id, err := c.BeginRecovery(context.Background(), "/settings")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	stored, ok := tx.values[id]
	if q.Get("prompt") != "login" || q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" || !ok || stored.ReturnTo != "/settings" {
		t.Fatal("recovery did not start a protected fresh authorization")
	}
}
