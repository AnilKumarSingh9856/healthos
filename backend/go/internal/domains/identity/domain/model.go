package domain

import (
	"errors"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
	"golang.org/x/text/language"
)

var (
	ErrInvalidIdentity   = errors.New("invalid identity")
	ErrInactiveUser      = errors.New("account is inactive")
	ErrInvalidProfile    = errors.New("invalid profile")
	ErrInvalidContact    = errors.New("invalid contact")
	ErrInvalidTransition = errors.New("invalid account status transition")
	ErrRevokedIdentity   = errors.New("identity is revoked")
)

type AccountStatus string

const (
	AccountPending   AccountStatus = "pending"
	AccountActive    AccountStatus = "active"
	AccountSuspended AccountStatus = "suspended"
	AccountClosed    AccountStatus = "closed"
)

type User struct {
	ID              uuid.UUID
	PublicID        string
	Status          AccountStatus
	StatusChangedAt time.Time
	LastLoginAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	ClosedAt        *time.Time
	Version         int64
}

func NewUser(publicID string, now time.Time) (User, error) {
	if err := identifier.ValidatePublicID(publicID, identifier.UserPrefix); err != nil {
		return User{}, ErrInvalidIdentity
	}
	id, err := identifier.NewUUIDv7()
	if err != nil {
		return User{}, err
	}
	now = now.UTC()
	return User{ID: id, PublicID: publicID, Status: AccountActive, StatusChangedAt: now, CreatedAt: now, UpdatedAt: now, Version: 1}, nil
}

// ValidUserID accepts both legacy UUIDv4 and newly issued UUIDv7 account keys.
func ValidUserID(id uuid.UUID) bool {
	return id.Variant() == uuid.RFC4122 && (id.Version() == 4 || id.Version() == 7)
}

func (u User) CanAuthenticate() bool {
	return ValidUserID(u.ID) && identifier.ValidatePublicID(u.PublicID, identifier.UserPrefix) == nil && u.Status == AccountActive
}

func (u *User) TransitionStatus(next AccountStatus, now time.Time) error {
	if u == nil || !ValidUserID(u.ID) || u.Status == AccountClosed || !validAccountStatus(next) || next == u.Status {
		return ErrInvalidTransition
	}
	allowed := (u.Status == AccountPending && (next == AccountActive || next == AccountSuspended || next == AccountClosed)) ||
		(u.Status == AccountActive && (next == AccountSuspended || next == AccountClosed)) ||
		(u.Status == AccountSuspended && (next == AccountActive || next == AccountClosed))
	if !allowed {
		return ErrInvalidTransition
	}
	now = now.UTC()
	if !now.After(u.StatusChangedAt.Add(time.Microsecond)) {
		now = u.StatusChangedAt.Add(2 * time.Microsecond)
	}
	u.Status = next
	u.StatusChangedAt = now
	u.UpdatedAt = now
	u.Version++
	if next == AccountClosed {
		u.ClosedAt = &now
	} else {
		u.ClosedAt = nil
	}
	return nil
}

func (u *User) RecordLogin(now time.Time) {
	if u == nil {
		return
	}
	now = now.UTC()
	u.LastLoginAt = &now
	u.UpdatedAt = now
}

func validAccountStatus(status AccountStatus) bool {
	return status == AccountPending || status == AccountActive || status == AccountSuspended || status == AccountClosed
}

type IdentityStatus string

const (
	IdentityActive  IdentityStatus = "active"
	IdentityRevoked IdentityStatus = "revoked"
)

type UserIdentity struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	Issuer        string
	Subject       string
	Email         string // legacy OIDC attribute retained for migration compatibility
	EmailVerified bool
	Status        IdentityStatus
	LinkedAt      time.Time
	LastUsedAt    *time.Time
	RevokedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func NewUserIdentity(userID uuid.UUID, issuer, subject string, now time.Time) (UserIdentity, error) {
	if !ValidUserID(userID) {
		return UserIdentity{}, ErrInvalidIdentity
	}
	identity, err := NewIdentityCandidate(issuer, subject, now)
	if err != nil {
		return UserIdentity{}, err
	}
	identity.UserID = userID
	return identity, nil
}

// NewIdentityCandidate leaves ownership unset until issuer and subject are resolved.
func NewIdentityCandidate(issuer, subject string, now time.Time) (UserIdentity, error) {
	parsed, err := url.Parse(issuer)
	secure := parsed != nil && parsed.Scheme == "https"
	loopbackDev := parsed != nil && parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || func() bool { ip := net.ParseIP(parsed.Hostname()); return ip != nil && ip.IsLoopback() }())
	if err != nil || !secure && !loopbackDev || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || strings.TrimSpace(subject) == "" || utf8.RuneCountInString(issuer) > 2048 || utf8.RuneCountInString(subject) > 512 {
		return UserIdentity{}, ErrInvalidIdentity
	}
	id, err := identifier.NewUUID()
	if err != nil {
		return UserIdentity{}, err
	}
	now = now.UTC()
	return UserIdentity{ID: id, Issuer: issuer, Subject: subject, Status: IdentityActive, LinkedAt: now, CreatedAt: now, UpdatedAt: now}, nil
}

func (i UserIdentity) CanAuthenticate() bool {
	return i.ID != uuid.Nil && ValidUserID(i.UserID) && i.Status == IdentityActive && i.RevokedAt == nil
}

type UserProfile struct {
	OIDCInitialized bool

	UserID        uuid.UUID
	GivenName     string
	MiddleName    *string
	FamilyName    *string
	DisplayName   string
	PreferredName *string
	AvatarFileID  *uuid.UUID
	Locale        string
	Timezone      string
	Email         string // deprecated compatibility field; verified contact data lives in UserContact
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Version       int64
}

func (p UserProfile) Validate() error {
	if !ValidUserID(p.UserID) || utf8.RuneCountInString(p.GivenName) > 100 || runeLength(p.MiddleName) > 100 || runeLength(p.FamilyName) > 100 || utf8.RuneCountInString(p.DisplayName) > 200 || runeLength(p.PreferredName) > 100 || utf8.RuneCountInString(p.Email) > 254 || p.Locale == "" || p.Timezone == "" {
		return ErrInvalidProfile
	}
	if _, err := language.Parse(p.Locale); err != nil {
		return ErrInvalidProfile
	}
	if p.Timezone == "Local" {
		return ErrInvalidProfile
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return ErrInvalidProfile
	}
	return nil
}

func runeLength(value *string) int {
	if value == nil {
		return 0
	}
	return utf8.RuneCountInString(*value)
}

type ContactType string

const (
	ContactEmail ContactType = "email"
	ContactPhone ContactType = "phone"
)

type UserContact struct {
	ID                 uuid.UUID
	UserID             uuid.UUID
	Type               ContactType
	Value              string
	NormalizedValue    string
	Label              *string
	IsPrimary          bool
	VerifiedAt         *time.Time
	VerifiedIdentityID *uuid.UUID
	CreatedAt          time.Time
	UpdatedAt          time.Time
	RevokedAt          *time.Time
}

func NewUserContact(userID uuid.UUID, kind ContactType, value string, label *string, now time.Time) (UserContact, error) {
	if !ValidUserID(userID) || label != nil && utf8.RuneCountInString(*label) > 80 {
		return UserContact{}, ErrInvalidContact
	}
	normalized, err := NormalizeContact(kind, value)
	if err != nil {
		return UserContact{}, err
	}
	id, err := identifier.NewUUID()
	if err != nil {
		return UserContact{}, err
	}
	now = now.UTC()
	return UserContact{ID: id, UserID: userID, Type: kind, Value: strings.TrimSpace(value), NormalizedValue: normalized, Label: label, CreatedAt: now, UpdatedAt: now}, nil
}

func (c *UserContact) ChangeValue(value string, now time.Time) error {
	if c == nil || c.ID == uuid.Nil || c.RevokedAt != nil {
		return ErrInvalidContact
	}
	normalized, err := NormalizeContact(c.Type, value)
	if err != nil {
		return err
	}
	c.Value, c.NormalizedValue = strings.TrimSpace(value), normalized
	c.VerifiedAt, c.VerifiedIdentityID = nil, nil
	c.UpdatedAt = now.UTC()
	return nil
}

func (c *UserContact) VerifyFromIdentity(identity UserIdentity, now time.Time) error {
	if c == nil || c.RevokedAt != nil || c.Type != ContactEmail || !identity.CanAuthenticate() || identity.UserID != c.UserID || !identity.EmailVerified {
		return ErrInvalidContact
	}
	normalized, err := NormalizeContact(ContactEmail, identity.Email)
	if err != nil || normalized != c.NormalizedValue {
		return ErrInvalidContact
	}
	verifiedAt := now.UTC()
	c.VerifiedAt, c.VerifiedIdentityID = &verifiedAt, &identity.ID
	c.UpdatedAt = verifiedAt
	return nil
}

func NormalizeContact(kind ContactType, value string) (string, error) {
	value = strings.TrimSpace(value)
	switch kind {
	case ContactEmail:
		if utf8.RuneCountInString(value) > 254 {
			return "", ErrInvalidContact
		}
		parsed, err := mail.ParseAddress(value)
		if err != nil || parsed.Address != value || strings.Count(value, "@") != 1 {
			return "", ErrInvalidContact
		}
		parts := strings.SplitN(value, "@", 2)
		if parts[0] == "" || parts[1] == "" || strings.ContainsAny(value, "\r\n\x00") {
			return "", ErrInvalidContact
		}
		return parts[0] + "@" + strings.ToLower(parts[1]), nil
	case ContactPhone:
		if value == "" || value[0] != '+' {
			return "", ErrInvalidContact
		}
		var digits strings.Builder
		for _, char := range value[1:] {
			if char >= '0' && char <= '9' {
				digits.WriteRune(char)
				continue
			}
			if strings.ContainsRune(" -().", char) {
				continue
			}
			return "", ErrInvalidContact
		}
		if digits.Len() < 3 || digits.Len() > 15 || digits.String()[0] == '0' {
			return "", ErrInvalidContact
		}
		return "+" + digits.String(), nil
	default:
		return "", ErrInvalidContact
	}
}

type ApplicationSession struct {
	ID                    uuid.UUID
	UserID                uuid.UUID
	UserIdentityID        uuid.UUID
	CreatedAt             time.Time
	LastSeenAt            time.Time
	ExpiresAt             time.Time
	RevokedAt             *time.Time
	RevocationReason      *string
	UserAgent             string
	IPAddress             *netip.Addr
	ProviderSessionDigest *[32]byte
}

func (s ApplicationSession) ActiveAt(now time.Time) bool {
	return s.ID != uuid.Nil && ValidUserID(s.UserID) && s.UserIdentityID != uuid.Nil && s.RevokedAt == nil && now.Before(s.ExpiresAt)
}
