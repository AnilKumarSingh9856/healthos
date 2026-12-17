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
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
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
		if !i.CanAuthenticate() {
			return f.users[i.UserID], i, domain.ErrRevokedIdentity
		}
		if candidate.EmailVerified {
			i.Email, i.EmailVerified = candidate.Email, true
			f.identities[k] = i
			profile := f.profiles[i.UserID]
			profile.Email = candidate.Email
			f.profiles[i.UserID] = profile
		}
		return f.users[i.UserID], i, nil
	}
	publicID, err := identifier.NewPublicID(identifier.UserPrefix)
	if err != nil {
		return domain.User{}, domain.UserIdentity{}, err
	}
	u, err := domain.NewUser(publicID, now)
	if err != nil {
		return domain.User{}, domain.UserIdentity{}, err
	}
	candidate.UserID = u.ID
	f.identities[k], f.users[u.ID] = candidate, u
	email := ""
	if candidate.EmailVerified {
		email = candidate.Email
	}
	f.profiles[u.ID] = domain.UserProfile{UserID: u.ID, Email: email, Locale: "en", Timezone: "UTC", CreatedAt: now, UpdatedAt: now, Version: 1}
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
func (f *fakeRepository) UpdateUserStatus(_ context.Context, user domain.User, expected int64) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	current, ok := f.users[user.ID]
	if !ok {
		return domain.User{}, ErrNotFound
	}
	if current.Version != expected {
		return domain.User{}, apperror.ErrConflict
	}
	user.Version = expected + 1
	user.StatusChangedAt = user.StatusChangedAt.UTC()
	user.UpdatedAt = user.StatusChangedAt
	f.users[user.ID] = user
	if user.Status != domain.AccountActive {
		revokedAt := user.StatusChangedAt
		for digest, session := range f.sessions {
			if session.UserID == user.ID {
				session.RevokedAt = &revokedAt
				f.sessions[digest] = session
			}
		}
	}
	return user, nil
}
func (f *fakeRepository) SyncPhone(context.Context, uuid.UUID, uuid.UUID, domain.PhoneObservation) error {
	return nil
}
func (f *fakeRepository) Contacts(context.Context, uuid.UUID) ([]domain.UserContact, error) {
	return []domain.UserContact{}, nil
}
func (f *fakeRepository) RevokeIdentity(_ context.Context, userID, identityID uuid.UUID, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, identity := range f.identities {
		if identity.ID == identityID && identity.UserID == userID {
			identity.Status, identity.RevokedAt = domain.IdentityRevoked, &now
			f.identities[k] = identity
			for digest, session := range f.sessions {
				if session.UserIdentityID == identityID {
					session.RevokedAt = &now
					f.sessions[digest] = session
				}
			}
			return nil
		}
	}
	return ErrNotFound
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
	if current.OIDCInitialized {
		return current, nil
	}
	current.OIDCInitialized = true
	if current.DisplayName == "" {
		current.DisplayName = p.DisplayName
	}
	if current.GivenName == "" {
		current.GivenName = p.GivenName
	}
	if current.FamilyName == nil || *current.FamilyName == "" {
		current.FamilyName = p.FamilyName
	}
	current.UpdatedAt = p.UpdatedAt
	current.Version++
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
	if patch.ExpectedVersion != nil && profile.Version != *patch.ExpectedVersion {
		return domain.UserProfile{}, apperror.ErrConflict
	}
	if patch.DisplayName != nil {
		profile.DisplayName = *patch.DisplayName
	}
	if patch.GivenName != nil {
		profile.GivenName = *patch.GivenName
	}
	if patch.FamilyName.Set {
		profile.FamilyName = patch.FamilyName.Value
	}
	if patch.MiddleName.Set {
		profile.MiddleName = patch.MiddleName.Value
	}
	if patch.PreferredName.Set {
		profile.PreferredName = patch.PreferredName.Value
	}
	if patch.Locale != nil {
		profile.Locale = *patch.Locale
	}
	if patch.Timezone != nil {
		profile.Timezone = *patch.Timezone
	}
	profile.OIDCInitialized = true
	profile.UpdatedAt = updatedAt
	profile.Version++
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
func (f *fakeRepository) RevokeProviderSession(_ context.Context, binding [32]byte, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for digest, session := range f.sessions {
		if session.ProviderSessionDigest != nil && *session.ProviderSessionDigest == binding && session.RevokedAt == nil {
			session.RevokedAt = &now
			f.sessions[digest] = session
		}
	}
	return nil
}

func (f *fakeRepository) RevokeAllSessions(_ context.Context, uid uuid.UUID, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for digest, session := range f.sessions {
		if session.UserID == uid && session.RevokedAt == nil {
			session.RevokedAt = &now
			f.sessions[digest] = session
		}
	}
	return nil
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
	credential, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example/realm", Subject: "zitadel-sub", Email: "person@example.test", EmailVerified: true, DisplayName: "Synthetic Person"}, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(credential.Token) < 40 || len(f.sessions) != 1 {
		t.Fatal("expected opaque session token and server-side record")
	}
	user, profile, session, err := s.Authenticate(context.Background(), credential.Token)
	if err != nil || user.ID != credential.Session.UserID || profile.Email != "person@example.test" || session.ID != credential.Session.ID || user.PublicID == "" || session.UserIdentityID == uuid.Nil {
		t.Fatalf("authenticate: user=%v profile=%v session=%v err=%v", user, profile, session, err)
	}
	if _, ok := f.sessions[sha256.Sum256([]byte(credential.Token))]; !ok {
		t.Fatal("repository must store token digest")
	}
	if user.ID.Version() != 7 || session.ID.Version() != 4 || session.UserIdentityID.Version() != 4 {
		t.Fatal("only new user IDs should be UUIDv7")
	}
}

func TestInvalidUserIDRejectedBeforeRepositoryAccess(t *testing.T) {
	// No repository should be needed to reject malformed account keys.
	s := NewService(nil, nil, nil, time.Hour)
	ctx := t.Context()
	for _, id := range []uuid.UUID{uuid.Nil, uuid.NameSpaceDNS} {
		if _, _, err := s.Profile(ctx, id); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("profile: %v", err)
		}
		if _, err := s.UpdateProfile(ctx, id, ProfilePatch{}); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("update profile: %v", err)
		}
		if _, err := s.Contacts(ctx, id); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("contacts: %v", err)
		}
		if _, err := s.ListSessions(ctx, id); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("list sessions: %v", err)
		}
		if err := s.RevokeAllSessions(ctx, id); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("logout all: %v", err)
		}
		if err := s.RevokeSession(ctx, id, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("revoke session: %v", err)
		}
		if err := s.RevokeIdentity(ctx, id, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Errorf("revoke identity: %v", err)
		}
		if _, err := s.TransitionAccount(ctx, id, 1, domain.AccountSuspended); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("transition account: %v", err)
		}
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

func TestOIDCLoginPreservesManuallyEditedProfile(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	verified := VerifiedIdentity{Issuer: "https://issuer.example", Subject: "profile-preservation", DisplayName: "Provider Name", GivenName: "Provider", FamilyName: "Name"}
	first, err := s.SignIn(context.Background(), verified, "", "")
	if err != nil {
		t.Fatal(err)
	}
	manualDisplay, manualGiven := "Manual Display", "Manual Given"
	if _, err := s.UpdateProfile(context.Background(), first.Session.UserID, ProfilePatch{DisplayName: &manualDisplay, GivenName: &manualGiven}); err != nil {
		t.Fatal(err)
	}
	verified.DisplayName, verified.GivenName = "Changed Provider", "Changed"
	if _, err := s.SignIn(context.Background(), verified, "", ""); err != nil {
		t.Fatal(err)
	}
	_, profile, err := s.Profile(context.Background(), first.Session.UserID)
	if err != nil || profile.DisplayName != manualDisplay || profile.GivenName != manualGiven {
		t.Fatalf("provider overwrote edited profile: %+v %v", profile, err)
	}
}

func TestProfilePatchOptimisticConcurrencyAndNullableClearing(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	c, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "profile-version"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	middle := "Middle"
	_, current, err := s.Profile(context.Background(), c.Session.UserID)
	if err != nil {
		t.Fatal(err)
	}
	version := current.Version
	updated, err := s.UpdateProfile(context.Background(), c.Session.UserID, ProfilePatch{MiddleName: NullableStringPatch{Set: true, Value: &middle}, ExpectedVersion: &version})
	if err != nil || updated.MiddleName == nil || *updated.MiddleName != middle || updated.Version != current.Version+1 {
		t.Fatalf("profile set: %+v %v", updated, err)
	}
	if _, err := s.UpdateProfile(context.Background(), c.Session.UserID, ProfilePatch{ExpectedVersion: &version}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale version accepted: %v", err)
	}
	nextVersion := updated.Version
	cleared, err := s.UpdateProfile(context.Background(), c.Session.UserID, ProfilePatch{MiddleName: NullableStringPatch{Set: true}, ExpectedVersion: &nextVersion})
	if err != nil || cleared.MiddleName != nil {
		t.Fatalf("explicit nullable clearing failed: %+v %v", cleared, err)
	}
}

func TestAccountSuspensionInvalidatesExistingApplicationSessions(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	c, err := s.SignIn(context.Background(), VerifiedIdentity{Issuer: "https://issuer.example", Subject: "lifecycle"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	user := f.users[c.Session.UserID]
	suspended, err := s.TransitionAccount(context.Background(), user.ID, user.Version, domain.AccountSuspended)
	if err != nil || suspended.CanAuthenticate() {
		t.Fatalf("suspend account: %+v %v", suspended, err)
	}
	if _, _, _, err := s.Authenticate(context.Background(), c.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("suspended account session remained valid: %v", err)
	}
	if _, err := s.TransitionAccount(context.Background(), user.ID, user.Version, domain.AccountClosed); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale lifecycle version was accepted: %v", err)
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
	if want.Version() != 7 || len(f.users) != 1 {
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

func TestExplicitlyClearedNamesSurviveSignIn(t *testing.T) {
	f := newFake()
	s := NewService(f, f, f, time.Hour)
	ctx := context.Background()
	verified := VerifiedIdentity{Issuer: "https://issuer.example", Subject: "clear-name", DisplayName: "Provider", FamilyName: "Family"}
	first, err := s.SignIn(ctx, verified, "", "")
	if err != nil {
		t.Fatal(err)
	}
	empty := ""
	if _, err := s.UpdateProfile(ctx, first.Session.UserID, ProfilePatch{DisplayName: &empty, FamilyName: NullableStringPatch{Set: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(ctx, verified, "", ""); err != nil {
		t.Fatal(err)
	}
	profile, err := f.Profile(ctx, first.Session.UserID)
	if err != nil || profile.FamilyName != nil || profile.DisplayName != "" {
		t.Fatal("provider login repopulated explicitly cleared names")
	}
}

func TestRevokeAllSessionsIsOwnerScoped(t *testing.T) {
	f := newFake()
	service := NewService(f, f, f, time.Hour)
	ctx := context.Background()
	identity := VerifiedIdentity{Issuer: "https://issuer.example", Subject: "owner", Email: "owner@example.test", EmailVerified: true}
	first, err := service.SignIn(ctx, identity, "", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.SignIn(ctx, identity, "", "")
	if err != nil {
		t.Fatal(err)
	}
	identity.Subject = "other"
	other, err := service.SignIn(ctx, identity, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeAllSessions(ctx, first.Session.UserID); err != nil {
		t.Fatal(err)
	}
	for _, credential := range []SessionCredential{first, second} {
		if _, _, _, err := service.Authenticate(ctx, credential.Token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatal("revoked session still authenticates")
		}
	}
	if _, _, _, err := service.Authenticate(ctx, other.Token); err != nil {
		t.Fatal("unrelated account session revoked")
	}
}
