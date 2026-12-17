package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
)

var (
	ErrUnauthenticated = apperror.ErrUnauthenticated
	ErrNotFound        = apperror.ErrNotFound
	ErrConflict        = apperror.ErrConflict
	ErrInvalidInput    = apperror.ErrInvalidRequest
)

type Service struct {
	identities IdentityRepository
	profiles   ProfileRepository
	sessions   SessionRepository
	now        func() time.Time
	duration   time.Duration
}

func NewService(identities IdentityRepository, profiles ProfileRepository, sessions SessionRepository, duration time.Duration) *Service {
	return &Service{identities: identities, profiles: profiles, sessions: sessions, now: time.Now, duration: duration}
}

type SessionCredential struct {
	Session domain.ApplicationSession
	Token   string
}

type OperationError struct {
	Stage string
	Cause error
}

func (e *OperationError) Error() string { return e.Stage }
func (e *OperationError) Unwrap() error { return e.Cause }

func operationError(stage string, err error) error {
	if err == nil {
		return nil
	}
	code := apperror.CodeDependencyUnavailable
	switch {
	case errors.Is(err, context.Canceled):
		code = apperror.CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code = apperror.CodeTimeout
	default:
		if existing, ok := apperror.CodeOf(err); ok {
			code = existing
		}
	}
	return apperror.Wrap(&OperationError{Stage: stage, Cause: err}, code)
}

func (s *Service) SignIn(ctx context.Context, verified VerifiedIdentity, userAgent, remoteAddr string) (SessionCredential, error) {
	if strings.TrimSpace(verified.Issuer) == "" || strings.TrimSpace(verified.Subject) == "" {
		return SessionCredential{}, ErrInvalidInput
	}
	now := s.now().UTC()
	identity, err := domain.NewIdentityCandidate(verified.Issuer, verified.Subject, now)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidIdentity) {
			return SessionCredential{}, ErrInvalidInput
		}
		return SessionCredential{}, operationError("generate_identity_id", err)
	}
	identity.EmailVerified = verified.EmailVerified
	if verified.EmailVerified {
		identity.Email = verified.Email
	}
	user, resolved, err := s.identities.ResolveOrCreate(ctx, identity, now)
	if errors.Is(err, domain.ErrRevokedIdentity) || errors.Is(err, domain.ErrInactiveUser) {
		return SessionCredential{}, ErrUnauthenticated
	}
	if err != nil {
		return SessionCredential{}, operationError("resolve_identity", err)
	}
	if !resolved.CanAuthenticate() {
		return SessionCredential{}, domain.ErrRevokedIdentity
	}
	if !user.CanAuthenticate() || resolved.UserID != user.ID {
		return SessionCredential{}, domain.ErrInactiveUser
	}
	if verified.Phone != nil {
		if err := s.identities.SyncPhone(ctx, user.ID, resolved.ID, *verified.Phone); err != nil {
			if errors.Is(err, ErrUnauthenticated) {
				return SessionCredential{}, ErrUnauthenticated
			}
			return SessionCredential{}, operationError("sync_phone_contact", err)
		}
	}
	profile, err := s.profiles.Profile(ctx, user.ID)
	if err != nil {
		return SessionCredential{}, operationError("load_profile", err)
	}
	if resolved.EmailVerified {
		profile.Email = resolved.Email
	}
	if !profile.OIDCInitialized {
		profile.GivenName = firstNonEmpty(profile.GivenName, verified.GivenName)
		if (profile.FamilyName == nil || *profile.FamilyName == "") && verified.FamilyName != "" {
			familyName := verified.FamilyName
			profile.FamilyName = &familyName
		}
		profile.DisplayName = firstNonEmpty(profile.DisplayName, verified.DisplayName)
		profile.UpdatedAt = now
		if err := profile.Validate(); err != nil {
			return SessionCredential{}, apperror.Wrap(err, apperror.CodeInvalidRequest)
		}
		if _, err := s.profiles.UpdateProfile(ctx, profile); err != nil {
			return SessionCredential{}, operationError("update_profile", err)
		}
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return SessionCredential{}, operationError("generate_session", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	clear(raw)
	sessionID, err := identifier.NewUUID()
	if err != nil {
		return SessionCredential{}, operationError("generate_session_id", err)
	}
	var ipAddress *netip.Addr
	if parsed, parseErr := netip.ParseAddr(strings.TrimSpace(remoteAddr)); parseErr == nil {
		ipAddress = &parsed
	}
	session := domain.ApplicationSession{ID: sessionID, UserID: user.ID, UserIdentityID: resolved.ID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(s.duration), UserAgent: safeMetadata(userAgent, 512), IPAddress: ipAddress}
	if verified.ProviderSID != "" {
		binding, err := domain.ProviderSessionDigest(verified.Issuer, verified.Subject, verified.ProviderSID)
		if err != nil {
			return SessionCredential{}, ErrUnauthenticated
		}
		session.ProviderSessionDigest = &binding
	}
	if err := s.sessions.CreateSession(ctx, session, sha256.Sum256([]byte(token))); err != nil {
		if errors.Is(err, domain.ErrInactiveUser) || errors.Is(err, domain.ErrRevokedIdentity) {
			return SessionCredential{}, ErrUnauthenticated
		}
		return SessionCredential{}, operationError("create_session", err)
	}
	return SessionCredential{Session: session, Token: token}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (domain.User, domain.UserProfile, domain.ApplicationSession, error) {
	if len(token) < 40 || len(token) > 64 {
		return domain.User{}, domain.UserProfile{}, domain.ApplicationSession{}, ErrUnauthenticated
	}
	now := s.now().UTC()
	session, err := s.sessions.SessionByDigest(ctx, sha256.Sum256([]byte(token)), now)
	if errors.Is(err, ErrNotFound) || err == nil && !session.ActiveAt(now) {
		return domain.User{}, domain.UserProfile{}, domain.ApplicationSession{}, ErrUnauthenticated
	}
	if err != nil {
		return domain.User{}, domain.UserProfile{}, domain.ApplicationSession{}, operationError("load_session", err)
	}
	user, err := s.identities.User(ctx, session.UserID)
	if errors.Is(err, ErrNotFound) || err == nil && !user.CanAuthenticate() {
		return domain.User{}, domain.UserProfile{}, domain.ApplicationSession{}, ErrUnauthenticated
	}
	if err != nil {
		return domain.User{}, domain.UserProfile{}, domain.ApplicationSession{}, operationError("load_user", err)
	}
	profile, err := s.profiles.Profile(ctx, user.ID)
	if err != nil {
		return domain.User{}, domain.UserProfile{}, domain.ApplicationSession{}, operationError("load_profile", err)
	}
	return user, profile, session, nil
}

func (s *Service) RevokeCurrent(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return operationError("revoke_session", s.sessions.RevokeByDigest(ctx, sha256.Sum256([]byte(token)), s.now().UTC()))
}

// RevokeAllSessions invalidates all application sessions owned by the authenticated account.
func (s *Service) RevokeAllSessions(ctx context.Context, userID uuid.UUID) error {
	if !domain.ValidUserID(userID) {
		return ErrUnauthenticated
	}
	return operationError("revoke_all_sessions", s.sessions.RevokeAllSessions(ctx, userID, s.now().UTC()))
}

func (s *Service) ListSessions(ctx context.Context, userID uuid.UUID) ([]domain.ApplicationSession, error) {
	if !domain.ValidUserID(userID) {
		return nil, ErrUnauthenticated
	}
	items, err := s.sessions.Sessions(ctx, userID, s.now().UTC())
	if err != nil {
		return nil, operationError("list_sessions", err)
	}
	return items, nil
}

func (s *Service) RevokeSession(ctx context.Context, ownerID, sessionID uuid.UUID) error {
	if !domain.ValidUserID(ownerID) || sessionID == uuid.Nil {
		return ErrNotFound
	}
	owned, err := s.sessions.RevokeSession(ctx, ownerID, sessionID, s.now().UTC())
	if err != nil {
		return operationError("revoke_session", err)
	}
	if !owned {
		return ErrNotFound
	}
	return nil
}

func (s *Service) Profile(ctx context.Context, userID uuid.UUID) (domain.User, domain.UserProfile, error) {
	if !domain.ValidUserID(userID) {
		return domain.User{}, domain.UserProfile{}, ErrUnauthenticated
	}
	user, err := s.identities.User(ctx, userID)
	if errors.Is(err, ErrNotFound) || err == nil && !user.CanAuthenticate() {
		return domain.User{}, domain.UserProfile{}, ErrUnauthenticated
	}
	if err != nil {
		return domain.User{}, domain.UserProfile{}, operationError("load_user", err)
	}
	profile, err := s.profiles.Profile(ctx, userID)
	if err != nil {
		return domain.User{}, domain.UserProfile{}, operationError("load_profile", err)
	}
	return user, profile, nil
}

// TransitionAccount applies a lifecycle transition using optimistic concurrency.
// No HTTP route exposes this operation until an authorized account-management module exists.
func (s *Service) TransitionAccount(ctx context.Context, userID uuid.UUID, expectedVersion int64, next domain.AccountStatus) (domain.User, error) {
	if !domain.ValidUserID(userID) {
		return domain.User{}, ErrInvalidInput
	}
	user, err := s.identities.User(ctx, userID)
	if err != nil {
		return domain.User{}, operationError("load_user", err)
	}
	if user.Version != expectedVersion {
		return domain.User{}, apperror.ErrConflict
	}
	now := s.now().UTC()
	if err := user.TransitionStatus(next, now); err != nil {
		return domain.User{}, ErrInvalidInput
	}
	updated, err := s.identities.UpdateUserStatus(ctx, user, expectedVersion)
	if err != nil {
		return domain.User{}, operationError("update_user_status", err)
	}
	return updated, nil
}

// RevokeIdentity is an internal use case; it is not currently exposed over HTTP.
func (s *Service) RevokeIdentity(ctx context.Context, userID, identityID uuid.UUID) error {
	if !domain.ValidUserID(userID) || identityID == uuid.Nil {
		return ErrNotFound
	}
	return operationError("revoke_identity", s.identities.RevokeIdentity(ctx, userID, identityID, s.now().UTC()))
}

func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, patch ProfilePatch) (domain.UserProfile, error) {
	if !domain.ValidUserID(userID) {
		return domain.UserProfile{}, ErrUnauthenticated
	}
	profile, err := s.profiles.Profile(ctx, userID)
	if err != nil {
		return domain.UserProfile{}, operationError("load_profile", err)
	}
	if patch.ExpectedVersion == nil {
		loadedVersion := profile.Version
		patch.ExpectedVersion = &loadedVersion
	}
	now := s.now().UTC()
	patch.DisplayName, err = applyProfileField(&profile.DisplayName, patch.DisplayName, 200)
	if err != nil {
		return domain.UserProfile{}, ErrInvalidInput
	}
	patch.GivenName, err = applyProfileField(&profile.GivenName, patch.GivenName, 100)
	if err != nil {
		return domain.UserProfile{}, ErrInvalidInput
	}
	if patch.FamilyName.Set {
		patch.FamilyName.Value, err = applyNullableField(patch.FamilyName.Value, 100)
		if err != nil {
			return domain.UserProfile{}, ErrInvalidInput
		}
		profile.FamilyName = patch.FamilyName.Value
	}
	if patch.MiddleName.Set {
		patch.MiddleName.Value, err = applyNullableField(patch.MiddleName.Value, 100)
		if err != nil {
			return domain.UserProfile{}, ErrInvalidInput
		}
		profile.MiddleName = patch.MiddleName.Value
	}
	if patch.PreferredName.Set {
		patch.PreferredName.Value, err = applyNullableField(patch.PreferredName.Value, 100)
		if err != nil {
			return domain.UserProfile{}, ErrInvalidInput
		}
		profile.PreferredName = patch.PreferredName.Value
	}
	if patch.Locale != nil {
		value := strings.TrimSpace(*patch.Locale)
		profile.Locale, patch.Locale = value, &value
	}
	if patch.Timezone != nil {
		value := strings.TrimSpace(*patch.Timezone)
		profile.Timezone, patch.Timezone = value, &value
	}
	profile.UpdatedAt = now
	if err := profile.Validate(); err != nil {
		return domain.UserProfile{}, ErrInvalidInput
	}
	updated, err := s.profiles.UpdateEditableProfile(ctx, userID, patch, now)
	if err != nil {
		return domain.UserProfile{}, operationError("update_profile", err)
	}
	return updated, nil
}

func applyNullableField(value *string, limit int) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if utf8.RuneCountInString(trimmed) > limit {
		return nil, ErrInvalidInput
	}
	return &trimmed, nil
}

func applyProfileField(current *string, requested *string, limit int) (*string, error) {
	if requested == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*requested)
	if utf8.RuneCountInString(value) > limit {
		return nil, ErrInvalidInput
	}
	*current = value
	return &value, nil
}

func firstNonEmpty(current, fallback string) string {
	if current != "" {
		return current
	}
	return fallback
}

func safeMetadata(value string, max int) string {
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	if len(value) > max {
		value = value[:max]
		for !utf8.ValidString(value) {
			value = value[:len(value)-1]
		}
	}
	return value
}
