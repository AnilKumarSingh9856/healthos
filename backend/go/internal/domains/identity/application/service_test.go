package application

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/google/uuid"
)

type fakeRepository struct {
	mu         sync.Mutex
	users      map[uuid.UUID]domain.User
	identities map[string]domain.UserIdentity
	profiles   map[uuid.UUID]domain.UserProfile
	sessions   map[[32]byte]domain.ApplicationSession
}

func newFake() *fakeRepository {
	return &fakeRepository{users: map[uuid.UUID]domain.User{}, identities: map[string]domain.UserIdentity{}, profiles: map[uuid.UUID]domain.UserProfile{}, sessions: map[[32]byte]domain.ApplicationSession{}}
}
func key(issuer, subject string) string { return issuer + "\x00" + subject }
func (f *fakeRepository) ResolveOrCreate(_ context.Context, candidate domain.UserIdentity, now time.Time) (domain.User, domain.UserIdentity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := key(candidate.Issuer, candidate.Subject)
	if i, ok := f.identities[k]; ok {
		if candidate.EmailVerified {
			i.Email, i.EmailVerified = candidate.Email, true
			f.identities[k] = i
			profile := f.profiles[i.UserID]
			profile.Email = candidate.Email
			f.profiles[i.UserID] = profile
		}
		return f.users[i.UserID], i, nil
	}
	u := domain.NewUser(now)
	candidate.UserID = u.ID
	f.identities[k], f.users[u.ID] = candidate, u
	email := ""
	if candidate.EmailVerified {
		email = candidate.Email
	}
	f.profiles[u.ID] = domain.UserProfile{UserID: u.ID, Email: email, UpdatedAt: now}
	return u, candidate, nil
}
func (f *fakeRepository) User(_ context.Context, id uuid.UUID) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return u, ErrNotFound
	}
	return u, nil
}
func (f *fakeRepository) Profile(_ context.Context, id uuid.UUID) (domain.UserProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.profiles[id]
	if !ok {
		return p, ErrNotFound
	}
	return p, nil
}
func (f *fakeRepository) UpdateProfile(_ context.Context, p domain.UserProfile) (domain.UserProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	current := f.profiles[p.UserID]
	if current.DisplayName == "" {
		current.DisplayName = p.DisplayName
	}
	if current.GivenName == "" {
		current.GivenName = p.GivenName
	}
	if current.FamilyName == "" {
		current.FamilyName = p.FamilyName
	}
	current.UpdatedAt = p.UpdatedAt
	f.profiles[p.UserID] = current
	return current, nil
}
func (f *fakeRepository) UpdateEditableProfile(_ context.Context, userID uuid.UUID, patch ProfilePatch, updatedAt time.Time) (domain.UserProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	profile, ok := f.profiles[userID]
	if !ok {
		return domain.UserProfile{}, ErrNotFound
	}
	if patch.DisplayName != nil {
		profile.DisplayName = *patch.DisplayName
	}
	if patch.GivenName != nil {
		profile.GivenName = *patch.GivenName
	}
	if patch.FamilyName != nil {
		profile.FamilyName = *patch.FamilyName
	}
	profile.UpdatedAt = updatedAt
	f.profiles[userID] = profile
	return profile, nil
}
func (f *fakeRepository) CreateSession(_ context.Context, s domain.ApplicationSession, d [32]byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[d] = s
	return nil
}
func (f *fakeRepository) SessionByDigest(_ context.Context, d [32]byte, now time.Time) (domain.ApplicationSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[d]
	if !ok || !s.ActiveAt(now) {
		return s, ErrNotFound
	}
	return s, nil
}
func (f *fakeRepository) Sessions(_ context.Context, uid uuid.UUID, now time.Time) ([]domain.ApplicationSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []domain.ApplicationSession{}
	for _, s := range f.sessions {
		if s.UserID == uid && s.ActiveAt(now) {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeRepository) RevokeSession(_ context.Context, uid, sid uuid.UUID, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for d, s := range f.sessions {
		if s.UserID == uid && s.ID == sid && s.RevokedAt == nil {
			s.RevokedAt = &now
			f.sessions[d] = s
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepository) RevokeByDigest(_ context.Context, d [32]byte, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.sessions[d]
	if ok {
		s.RevokedAt = &now
		f.sessions[d] = s
	}
	return nil
}

func TestSignInAndAuthenticateKeepsOpaqueSessionServerSide(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	now := time.Date(2026, 12, 13, 1, 2, 3, 0, time.UTC)
	s.now = func() time.Time { return now }
	credential, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example/realm", Subject: "keycloak-sub", Email: "person@example.test", EmailVerified: true, DisplayName: "Synthetic Person"}, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(credential.Token) < 40 || len(f.sessions) != 1 {
		t.Fatal("expected opaque session token and server-side record")
	}
	user, profile, session, err := s.Authenticate(context.Background(), credential.Token)
	if err != nil || user.ID != credential.Session.UserID || profile.Email != "person@example.test" || session.ID != credential.Session.ID {
		t.Fatalf("authenticate: user=%v profile=%v session=%v err=%v", user, profile, session, err)
	}
	if _, ok := f.sessions[sha256.Sum256([]byte(credential.Token))]; !ok {
		t.Fatal("repository must store token digest")
	}
}

func TestUnverifiedEmailIsNotSaved(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	c, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "subject", Email: "unverified@example.test"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	_, p, _, err := s.Authenticate(context.Background(), c.Token)
	if err != nil || p.Email != "" {
		t.Fatalf("unverified email persisted: %q, %v", p.Email, err)
	}
}

func TestVerifiedEmailChangesDoNotAcceptUnverifiedReplacement(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	identity := VerifiedIdentity{Issuer: "https://issuer.example", Subject: "email-update", Email: "first@example.test", EmailVerified: true}
	credential, err := s.SignIn(context.Background(), identity, "", "")
	if err != nil {
		t.Fatal(err)
	}
	identity.Email, identity.EmailVerified = "unverified@example.test", false
	if _, err := s.SignIn(context.Background(), identity, "", ""); err != nil {
		t.Fatal(err)
	}
	_, profile, err := s.Profile(context.Background(), credential.Session.UserID)
	if err != nil || profile.Email != "first@example.test" {
		t.Fatalf("unverified email replaced verified email: %q, %v", profile.Email, err)
	}
	identity.Email, identity.EmailVerified = "updated@example.test", true
	if _, err := s.SignIn(context.Background(), identity, "", ""); err != nil {
		t.Fatal(err)
	}
	_, profile, err = s.Profile(context.Background(), credential.Session.UserID)
	if err != nil || profile.Email != "updated@example.test" {
		t.Fatalf("verified email was not synchronized: %q, %v", profile.Email, err)
	}
}

func TestSafeMetadataTruncationPreservesUTF8(t *testing.T) {
	value := strings.Repeat("x", 511) + "名"
	got := safeMetadata(value, 512)
	if len(got) > 512 || !utf8.ValidString(got) {
		t.Fatalf("metadata truncation produced invalid UTF-8 or exceeded limit: %d bytes", len(got))
	}
}

func TestConcurrentFirstSignInResolvesStableInternalUser(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	const n = 32
	users := make(chan uuid.UUID, n)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "same-subject"}, "", "")
			if err != nil {
				errs <- err
				return
			}
			users <- c.Session.UserID
		}()
	}
	wg.Wait()
	close(users)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	var want uuid.UUID
	for id := range users {
		if want == uuid.Nil {
			want = id
		}
		if id != want {
			t.Fatalf("first login race created multiple users: %s and %s", want, id)
		}
	}
	if len(f.users) != 1 {
		t.Fatalf("created %d users", len(f.users))
	}
}

func TestInactiveAccountCannotAuthenticateAndSessionOwnershipIsEnforced(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	c, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "subject"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	u := f.users[c.Session.UserID]
	u.Status = domain.AccountSuspended
	f.users[u.ID] = u
	f.mu.Unlock()
	if _, _, _, err = s.Authenticate(context.Background(), c.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("suspended user authenticated: %v", err)
	}
	if err := s.RevokeSession(context.Background(), uuid.New(), c.Session.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user revoke was not hidden: %v", err)
	}
}

func TestRevocationInvalidatesSessionImmediately(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	c, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "subject"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeSession(context.Background(), c.Session.UserID, c.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Authenticate(context.Background(), c.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked session authenticated: %v", err)
	}
}

func TestExpiredSessionCannotAuthenticate(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	now := time.Date(2026, 12, 13, 1, 2, 3, 0, time.UTC)
	s.now = func() time.Time { return now }
	credential, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "expired-session"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	session := f.sessions[sha256.Sum256([]byte(credential.Token))]
	session.ExpiresAt = now.Add(-time.Second)
	f.sessions[sha256.Sum256([]byte(credential.Token))] = session
	f.mu.Unlock()
	if _, _, _, err := s.Authenticate(context.Background(), credential.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired session authenticated: %v", err)
	}
}
