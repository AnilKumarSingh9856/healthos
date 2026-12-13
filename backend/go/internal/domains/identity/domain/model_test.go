package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestIdentityUsesTrustedIssuerSubjectAndNeverEmail(t *testing.T) {
	now := time.Now()
	u := NewUser(now)
	first, err := NewUserIdentity(u.ID, "https://id.example/realms/healthos", "subject-1", now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewUserIdentity(u.ID, "https://id.example/realms/healthos", "subject-2", now)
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

func TestSessionExpiryAndRevocation(t *testing.T) {
	now := time.Now()
	s := ApplicationSession{ID: uuid.New(), UserID: uuid.New(), CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if !s.ActiveAt(now) || s.ActiveAt(s.ExpiresAt) {
		t.Fatal("unexpected expiry behavior")
	}
	revoked := now
	s.RevokedAt = &revoked
	if s.ActiveAt(now) {
		t.Fatal("revoked session is active")
	}
}
