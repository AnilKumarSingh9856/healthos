package application

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type testStore struct {
	mu                sync.Mutex
	credential        Credential
	email             string
	accountVersion    int64
	credentialErr     error
	accountErr        error
	credentialReads   int
	accountReads      int
	onPasswordChecked func()
}

func (s *testStore) Reserve(context.Context, Challenge, Policy) (bool, error) {
	panic("unexpected Reserve")
}

func (s *testStore) Pending(context.Context, [32]byte) (string, error) {
	panic("unexpected Pending")
}

func (s *testStore) Activate(context.Context, string, [32]byte, string) error {
	panic("unexpected Activate")
}

func (s *testStore) Credential(context.Context, string) (Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.credentialReads++
	return s.credential, s.credentialErr
}

func (s *testStore) AccountCredential(context.Context, uuid.UUID) (string, int64, error) {
	s.accountReads++
	return s.email, s.accountVersion, s.accountErr
}

type testPasswords struct {
	store *testStore
}

func (p testPasswords) Hash(context.Context, string) (string, error) {
	panic("unexpected Hash")
}

func (p testPasswords) Verify(context.Context, string, string) error {
	if p.store.onPasswordChecked != nil {
		p.store.onPasswordChecked()
	}
	return nil
}

type testAccounts struct {
	publicID string
	err      error
	calls    int
}

func (a *testAccounts) ActivePublicID(context.Context, uuid.UUID) (string, error) {
	a.calls++
	return a.publicID, a.err
}

type testIssuer struct {
	userID  uuid.UUID
	version int64
}

func (i *testIssuer) Issue(id uuid.UUID, version int64) (string, error) {
	i.userID = id
	i.version = version
	return "issued", nil
}

func TestLoginIssuesVersionFromCredentialSnapshot(t *testing.T) {
	id := uuid.New()
	store := &testStore{credential: Credential{
		UserID: id, PasswordHash: "hash", CredentialVersion: 7,
	}}
	accounts := &testAccounts{publicID: "usr-0123456789abcdef"}
	issuer := &testIssuer{}
	checked := make(chan struct{})
	continueVerify := make(chan struct{})
	store.onPasswordChecked = func() {
		close(checked)
		<-continueVerify
	}
	service := Service{
		Store: store, Passwords: testPasswords{store: store},
		Accounts: accounts, Tokens: issuer,
	}

	changed := make(chan struct{})
	go func() {
		<-checked
		store.mu.Lock()
		store.credential.CredentialVersion = 8
		store.mu.Unlock()
		close(continueVerify)
		close(changed)
	}()
	if _, err := service.Login(context.Background(), "person@example.test", "password"); err != nil {
		t.Fatal(err)
	}
	<-changed
	if store.credentialReads != 1 || issuer.userID != id || issuer.version != 7 {
		t.Fatalf("issued version %d for %v after %d credential reads", issuer.version, issuer.userID, store.credentialReads)
	}
}

func TestAuthenticateValidatesCredentialAndIdentity(t *testing.T) {
	id := uuid.New()
	tests := []struct {
		name        string
		claim       int64
		email       string
		version     int64
		storeErr    error
		accountErr  error
		wantErr     error
		wantAccount bool
	}{
		{name: "valid", claim: 3, email: "person@example.test", version: 3, wantAccount: true},
		{name: "stale version", claim: 2, email: "person@example.test", version: 3, wantErr: apperror.ErrUnauthenticated},
		{name: "unverified or missing", claim: 1, storeErr: apperror.ErrUnauthenticated, wantErr: apperror.ErrUnauthenticated},
		{name: "database failure", claim: 1, storeErr: apperror.ErrDependencyUnavailable, wantErr: apperror.ErrDependencyUnavailable},
		{name: "suspended or closed", claim: 3, email: "person@example.test", version: 3, accountErr: apperror.ErrUnauthenticated, wantErr: apperror.ErrUnauthenticated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &testStore{email: tt.email, accountVersion: tt.version, accountErr: tt.storeErr}
			accounts := &testAccounts{publicID: "usr-0123456789abcdef", err: tt.accountErr}
			service := Service{Store: store, Accounts: accounts}
			account, err := service.Authenticate(context.Background(), id, tt.claim)
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && err != nil {
				t.Fatal(err)
			}
			if tt.wantAccount && (account.UserID != id || account.CredentialVersion != tt.version ||
				account.Email != tt.email || account.PublicID != accounts.publicID) {
				t.Fatalf("unexpected account projection: %+v", account)
			}
			if tt.name == "stale version" && accounts.calls != 0 {
				t.Fatal("queried Identity for a stale credential version")
			}
		})
	}
}
