package domain

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

var (
	ErrInvalidIdentity = errors.New("invalid identity")
	ErrInactiveUser    = errors.New("account is inactive")
	ErrInvalidProfile  = errors.New("invalid profile")
)

type AccountStatus string

const (
	AccountActive    AccountStatus = "active"
	AccountSuspended AccountStatus = "suspended"
	AccountClosed    AccountStatus = "closed"
)

type User struct {
	ID        uuid.UUID
	Status    AccountStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewUser(now time.Time) User {
	return User{ID: uuid.New(), Status: AccountActive, CreatedAt: now.UTC(), UpdatedAt: now.UTC()}
}

func (u User) CanAuthenticate() bool { return u.ID != uuid.Nil && u.Status == AccountActive }

type UserIdentity struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func NewUserIdentity(userID uuid.UUID, issuer, subject string, now time.Time) (UserIdentity, error) {
	parsed, err := url.Parse(issuer)
	secure := parsed != nil && parsed.Scheme == "https"
	loopbackDev := parsed != nil && parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || func() bool { ip := net.ParseIP(parsed.Hostname()); return ip != nil && ip.IsLoopback() }())
	if err != nil || !secure && !loopbackDev || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" || strings.TrimSpace(subject) == "" || utf8.RuneCountInString(issuer) > 2048 || utf8.RuneCountInString(subject) > 512 {
		return UserIdentity{}, ErrInvalidIdentity
	}
	if userID == uuid.Nil {
		return UserIdentity{}, ErrInvalidIdentity
	}
	now = now.UTC()
	return UserIdentity{ID: uuid.New(), UserID: userID, Issuer: issuer, Subject: subject, CreatedAt: now, UpdatedAt: now}, nil
}

type UserProfile struct {
	UserID      uuid.UUID
	DisplayName string
	GivenName   string
	FamilyName  string
	Email       string
	UpdatedAt   time.Time
}

func (p UserProfile) Validate() error {
	if p.UserID == uuid.Nil || utf8.RuneCountInString(p.DisplayName) > 120 || utf8.RuneCountInString(p.GivenName) > 80 || utf8.RuneCountInString(p.FamilyName) > 80 || utf8.RuneCountInString(p.Email) > 254 {
		return ErrInvalidProfile
	}
	return nil
}

type ApplicationSession struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
	UserAgent string
	IP        string
}

func (s ApplicationSession) ActiveAt(now time.Time) bool {
	return s.ID != uuid.Nil && s.UserID != uuid.Nil && s.RevokedAt == nil && now.Before(s.ExpiresAt)
}
