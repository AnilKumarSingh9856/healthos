package application

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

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
	verifiedUser      uuid.UUID
	verifiedErr       error
	reserveRecovery   bool
	reserveErr        error
	pendingUser       uuid.UUID
	pendingErr        error
	resetErr          error
}

func (*testStore) Reserve(context.Context, Challenge, Policy) (time.Time, error) {
	panic("unexpected registration Reserve")
}
func (*testStore) Pending(context.Context, [32]byte) (string, error) {
	panic("unexpected registration Pending")
}
func (*testStore) Activate(context.Context, string, [32]byte, string) error {
	panic("unexpected registration Activate")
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
func (s *testStore) VerifiedCredential(context.Context, string) (uuid.UUID, error) {
	return s.verifiedUser, s.verifiedErr
}
func (s *testStore) ReserveRecovery(context.Context, RecoveryChallenge, RecoveryPolicy) (time.Time, error) {
	if !s.reserveRecovery {
		return time.Time{}, s.reserveErr
	}
	return time.Now().Add(time.Hour), s.reserveErr
}
func (s *testStore) PendingRecovery(context.Context, [32]byte) (uuid.UUID, error) {
	return s.pendingUser, s.pendingErr
}
func (s *testStore) ResetRecovery(context.Context, uuid.UUID, [32]byte, string) error {
	return s.resetErr
}
func (*testStore) TakeRecoveryIP(context.Context, RecoveryEndpoint, netip.Addr) (bool, error) {
	return true, nil
}
func (*testStore) CleanupRecovery(context.Context) (int64, int64, error) {
	return 0, 0, nil
}

type testPasswords struct {
	store  *testStore
	hashes int
}

func (p *testPasswords) Hash(context.Context, string) (string, error) {
	p.hashes++
	return "hash", nil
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
	store := &testStore{credential: Credential{UserID: id, PasswordHash: "hash", CredentialVersion: 7}}
	accounts := &testAccounts{publicID: "usr-0123456789abcdef"}
	issuer := &testIssuer{}
	checked := make(chan struct{})
	continueVerify := make(chan struct{})
	store.onPasswordChecked = func() {
		close(checked)
		<-continueVerify
	}
	service := Service{
		Store: store, Passwords: &testPasswords{store: store},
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

type testRecoveryDelivery struct {
	calls  int
	email  string
	secret string
	err    error
}

func (d *testRecoveryDelivery) SendRecovery(_ context.Context, _ uuid.UUID, email, secret string, _ time.Time) error {
	d.calls++
	d.email = email
	d.secret = secret
	return d.err
}

func TestForgotPasswordMasksIneligibleAndDeliveryOutcomes(t *testing.T) {
	id := uuid.New()
	tests := []struct {
		name        string
		verifiedErr error
		identityErr error
		reserved    bool
		deliveryErr error
		wantError   bool
		wantSend    int
	}{
		{name: "unknown or unverified", verifiedErr: apperror.ErrUnauthenticated},
		{name: "suspended or closed", identityErr: apperror.ErrUnauthenticated},
		{name: "account quota suppression"},
		{name: "delivery failure", reserved: true, deliveryErr: errors.New("delivery failure"), wantError: true, wantSend: 1},
		{name: "eligible", reserved: true, wantSend: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &testStore{verifiedUser: id, verifiedErr: tt.verifiedErr, reserveRecovery: tt.reserved}
			delivery := &testRecoveryDelivery{err: tt.deliveryErr}
			service := Service{
				Store: store, RecoveryDelivery: delivery,
				RecoveryPolicy: RecoveryPolicy{PerHour: 5},
				Accounts:       &testAccounts{publicID: "usr-0123456789abcdef", err: tt.identityErr},
			}
			err := service.ForgotPassword(context.Background(), " Person@Example.Test ")
			if (err != nil) != tt.wantError {
				t.Fatalf("got %v, wantError %t", err, tt.wantError)
			}
			if delivery.calls != tt.wantSend {
				t.Fatalf("delivery calls %d, want %d", delivery.calls, tt.wantSend)
			}
			if delivery.calls == 1 && (delivery.email != "person@example.test" || len(delivery.secret) != 43) {
				t.Fatal("delivery did not receive normalized email and canonical token")
			}
		})
	}
}

func TestResetPasswordRejectsBadTokenBeforeHashing(t *testing.T) {
	store := &testStore{}
	passwords := &testPasswords{store: store}
	service := Service{Store: store, Passwords: passwords}
	if err := service.ResetPassword(context.Background(), strings.Repeat("x", 43), "synthetic password phrase"); !errors.Is(err, apperror.ErrInvalidRecovery) {
		t.Fatalf("got %v", err)
	}
	store.pendingErr = apperror.ErrInvalidRecovery
	if err := service.ResetPassword(t.Context(), strings.Repeat("A", 43), "synthetic password phrase"); !errors.Is(err, apperror.ErrInvalidRecovery) {
		t.Fatal("unknown canonical challenge")
	}
	if passwords.hashes != 0 {
		t.Fatal("hashed a password for an invalid token")
	}
}
