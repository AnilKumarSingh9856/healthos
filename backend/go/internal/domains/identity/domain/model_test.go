package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
)

func testUser(t *testing.T, now time.Time) User {
	t.Helper()
	publicID, err := identifier.NewPublicID(identifier.UserPrefix)
	if err != nil {
		t.Fatal(err)
	}
	u, err := NewUser(publicID, now)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestUserIDVersions(t *testing.T) {
	now := time.Now().UTC()
	u := testUser(t, now)
	if u.ID.Version() != 7 || !u.CanAuthenticate() {
		t.Fatal("new account needs a valid UUIDv7")
	}
	u.ID = uuid.New()
	if !u.CanAuthenticate() {
		t.Fatal("legacy UUIDv4 account denied")
	}
	wrongVariant := u.ID
	wrongVariant[8] = 0
	for _, id := range []uuid.UUID{uuid.Nil, uuid.NameSpaceDNS, wrongVariant} {
		u.ID = id
		if u.CanAuthenticate() || u.TransitionStatus(AccountClosed, now) == nil {
			t.Fatal("invalid account ID accepted")
		}
		if _, err := NewUserIdentity(id, "https://issuer.example", "subject", now); err == nil {
			t.Fatal("invalid identity owner accepted")
		}
	}
}

func TestIdentityCandidateRequiresResolution(t *testing.T) {
	candidate, err := NewIdentityCandidate("https://issuer.example", "subject", time.Now())
	if err != nil || candidate.ID.Version() != 4 || candidate.UserID != uuid.Nil || candidate.CanAuthenticate() {
		t.Fatal("candidate must have a v4 mapping ID and no authenticated owner")
	}
}

func TestIdentityUsesTrustedIssuerSubjectAndNeverEmail(t *testing.T) {
	now := time.Now()
	u := testUser(t, now)
	first, err := NewUserIdentity(u.ID, "http://localhost:18081", "subject-1", now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewUserIdentity(u.ID, "http://localhost:18081", "subject-2", now)
	if err != nil {
		t.Fatal(err)
	}
	first.Email, second.Email = "same@example.test", "same@example.test"
	if first.UserID != second.UserID || first.Subject == second.Subject || first.ID == second.ID {
		t.Fatal("email must not determine identity mapping")
	}
}

func TestIdentityRejectsUntrustedIssuerShapes(t *testing.T) {
	for _, issuer := range []string{"", "http://id.example", "https://id.example?tenant=x", "https://id.example/#fragment"} {
		if _, err := NewUserIdentity(uuid.New(), issuer, "subject", time.Now()); err == nil {
			t.Fatalf("accepted issuer %q", issuer)
		}
	}
	if _, err := NewUserIdentity(uuid.Nil, "https://id.example", "subject", time.Now()); err == nil {
		t.Fatal("accepted empty user ID")
	}
}

func TestIdentityPreservesExactIssuerIdentifier(t *testing.T) {
	issuer := "http://localhost:18081/"
	identity, err := NewUserIdentity(uuid.New(), issuer, "synthetic-subject", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if identity.Issuer != issuer {
		t.Fatalf("issuer was normalized from %q to %q", issuer, identity.Issuer)
	}
}

func TestProfileLimitsCountUnicodeCharacters(t *testing.T) {
	familyName := strings.Repeat("名", 100)
	profile := UserProfile{UserID: uuid.New(), DisplayName: strings.Repeat("名", 200), GivenName: strings.Repeat("名", 100), FamilyName: &familyName, Email: strings.Repeat("名", 254), Locale: "en-IN", Timezone: "Asia/Kolkata"}
	if err := profile.Validate(); err != nil {
		t.Fatalf("profile at character limits was rejected: %v", err)
	}
	profile.DisplayName += "名"
	if err := profile.Validate(); err == nil {
		t.Fatal("profile over character limit was accepted")
	}
}

func TestSessionExpiryAndRevocation(t *testing.T) {
	now := time.Now()
	s := ApplicationSession{ID: uuid.New(), UserID: uuid.New(), UserIdentityID: uuid.New(), CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if !s.ActiveAt(now) || s.ActiveAt(s.ExpiresAt) {
		t.Fatal("unexpected expiry behavior")
	}
	revoked := now
	s.RevokedAt = &revoked
	if s.ActiveAt(now) {
		t.Fatal("revoked session is active")
	}
}

func TestAccountLifecycleAndAuthentication(t *testing.T) {
	now := time.Now().UTC()
	u := testUser(t, now)
	if !u.CanAuthenticate() {
		t.Fatal("new first-login account should be active")
	}
	if err := u.TransitionStatus(AccountSuspended, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if u.CanAuthenticate() || u.Version != 2 || u.StatusChangedAt != now.Add(time.Minute) {
		t.Fatalf("suspension not applied: %+v", u)
	}
	if err := u.TransitionStatus(AccountActive, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !u.CanAuthenticate() {
		t.Fatal("reactivated account should authenticate")
	}
	if err := u.TransitionStatus(AccountClosed, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if u.CanAuthenticate() || u.ClosedAt == nil {
		t.Fatal("closed account remained active")
	}
	if err := u.TransitionStatus(AccountActive, now.Add(4*time.Minute)); err == nil {
		t.Fatal("closed account was reopened")
	}
	pending := u
	pending.Status, pending.ClosedAt = AccountPending, nil
	if pending.CanAuthenticate() {
		t.Fatal("pending account authenticated")
	}
}

func TestProfileSupportsInternationalAndSingleNames(t *testing.T) {
	profile := UserProfile{UserID: uuid.New(), GivenName: "王小明", DisplayName: "王小明", Locale: "zh-Hant-TW", Timezone: "Asia/Taipei"}
	if err := profile.Validate(); err != nil {
		t.Fatal(err)
	}
	profile.Locale = "not a locale"
	if err := profile.Validate(); err == nil {
		t.Fatal("invalid BCP 47 locale accepted")
	}
	profile.Locale, profile.Timezone = "en-IN", "Not/A_Timezone"
	if err := profile.Validate(); err == nil {
		t.Fatal("unknown IANA timezone accepted")
	}
	profile.Timezone = "Local"
	if err := profile.Validate(); err == nil {
		t.Fatal("host-local timezone accepted")
	}
}

func TestContactNormalizationAndVerificationProvenance(t *testing.T) {
	now := time.Now().UTC()
	userID := uuid.New()
	contact, err := NewUserContact(userID, ContactEmail, "  Person@Example.TEST ", nil, now)
	if err != nil || contact.NormalizedValue != "Person@example.test" || contact.VerifiedAt != nil {
		t.Fatalf("email contact=%+v err=%v", contact, err)
	}
	identity, err := NewUserIdentity(userID, "https://issuer.example", "subject", now)
	if err != nil {
		t.Fatal(err)
	}
	identity.Email, identity.EmailVerified = "Person@example.test", true
	if err := contact.VerifyFromIdentity(identity, now); err != nil {
		t.Fatal(err)
	}
	if contact.VerifiedIdentityID == nil || *contact.VerifiedIdentityID != identity.ID {
		t.Fatal("verification provenance missing")
	}
	if err := contact.ChangeValue("Other@example.test", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if contact.VerifiedAt != nil || contact.VerifiedIdentityID != nil {
		t.Fatal("value change did not invalidate verification")
	}
	phone, err := NormalizeContact(ContactPhone, "+1 (415) 555-0100")
	if err != nil || phone != "+14155550100" {
		t.Fatalf("phone=%q err=%v", phone, err)
	}
	if _, err := NormalizeContact(ContactPhone, "4155550100"); err == nil {
		t.Fatal("local phone accepted without country context")
	}
	foreign := identity
	foreign.UserID = uuid.New()
	foreign.Email = "Other@example.test"
	if err := contact.VerifyFromIdentity(foreign, now); err == nil {
		t.Fatal("foreign identity verified this contact")
	}
}
