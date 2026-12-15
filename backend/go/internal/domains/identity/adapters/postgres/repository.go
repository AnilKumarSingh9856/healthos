package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = apperror.ErrNotFound

const publicIDCollisionRetries = 3

var errPublicIDCollision = errors.New("public identifier collision")

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) ResolveOrCreate(ctx context.Context, candidate domain.UserIdentity, now time.Time) (domain.User, domain.UserIdentity, error) {
	for attempt := 0; attempt < publicIDCollisionRetries; attempt++ {
		publicID, err := identifier.NewPublicID(identifier.UserPrefix)
		if err != nil {
			return domain.User{}, domain.UserIdentity{}, translateError(err)
		}
		newUser, err := domain.NewUser(publicID, now)
		if err != nil {
			return domain.User{}, domain.UserIdentity{}, translateError(err)
		}
		user, identity, err := r.resolveOrCreate(ctx, candidate, newUser, now)
		if !errors.Is(err, errPublicIDCollision) {
			return user, identity, err
		}
	}
	return domain.User{}, domain.UserIdentity{}, apperror.Wrap(errPublicIDCollision, apperror.CodeConflict)
}

func (r *Repository) resolveOrCreate(ctx context.Context, candidate domain.UserIdentity, newUser domain.User, now time.Time) (domain.User, domain.UserIdentity, error) {
	var user domain.User
	var identity domain.UserIdentity
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return user, identity, translateError(err)
	}
	defer func() { _ = database.Rollback(tx) }()
	// Lock the account before its identity, consistently with session creation.
	var ownerID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT user_id FROM healthos.user_identities WHERE issuer=$1 AND subject=$2`, candidate.Issuer, candidate.Subject).Scan(&ownerID)
	if err == nil {
		var status domain.AccountStatus
		err = tx.QueryRow(ctx, `SELECT status FROM healthos.users WHERE id=$1 FOR UPDATE`, ownerID).Scan(&status)
		if err != nil {
			return user, identity, translateError(err)
		}
		if status != domain.AccountActive {
			return user, identity, domain.ErrInactiveUser
		}

		err = scanIdentity(tx.QueryRow(ctx, `SELECT i.id,i.user_id,i.issuer,i.subject,i.email,i.email_verified,i.status,i.linked_at,i.last_used_at,i.revoked_at,i.created_at,i.updated_at,u.id,u.public_id,u.status,u.status_changed_at,u.last_login_at,u.created_at,u.updated_at,u.closed_at,u.version FROM healthos.user_identities i JOIN healthos.users u ON u.id=i.user_id WHERE i.issuer=$1 AND i.subject=$2 FOR UPDATE OF i`, candidate.Issuer, candidate.Subject), &identity, &user)
	}
	if err == nil {
		if !identity.CanAuthenticate() {
			return user, identity, domain.ErrRevokedIdentity
		}
		if candidate.EmailVerified && candidate.Email != "" {
			identity.Email, identity.EmailVerified, identity.UpdatedAt = candidate.Email, true, now
			_, err = tx.Exec(ctx, `UPDATE healthos.user_identities SET email=$2,email_verified=true,updated_at=$3 WHERE id=$1`, identity.ID, identity.Email, now)
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE healthos.user_profiles SET email=$2,updated_at=GREATEST(updated_at,$3),version=version+1 WHERE user_id=$1 AND email IS DISTINCT FROM $2`, identity.UserID, identity.Email, now)
			}
			if err == nil {
				err = insertVerifiedContact(ctx, tx, identity, now)
			}
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		return user, identity, translateError(err)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return user, identity, translateError(err)
	}
	user = newUser
	identity.ID = candidate.ID
	identity.UserID = user.ID
	identity.Issuer, identity.Subject = candidate.Issuer, candidate.Subject
	identity.Email, identity.EmailVerified = candidate.Email, candidate.EmailVerified
	identity.Status, identity.LinkedAt = domain.IdentityActive, now
	identity.CreatedAt, identity.UpdatedAt = now, now
	_, err = tx.Exec(ctx, `INSERT INTO healthos.users(id,public_id,status,status_changed_at,last_login_at,created_at,updated_at,version) VALUES($1,$2,$3,$4,NULL,$4,$4,1)`, user.ID, user.PublicID, user.Status, now)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO healthos.user_identities(id,user_id,issuer,subject,email,email_verified,status,linked_at,last_used_at,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,'active',$7,NULL,$7,$7)`, identity.ID, identity.UserID, identity.Issuer, identity.Subject, identity.Email, identity.EmailVerified, now)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO healthos.user_profiles(user_id,email,created_at,updated_at) VALUES($1,$2,$3,$3)`, user.ID, verifiedEmail(identity), now)
	}
	if err == nil && identity.EmailVerified {
		err = insertVerifiedContact(ctx, tx, identity, now)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_public_id_unique" {
			if rollbackErr := database.Rollback(tx); rollbackErr != nil {
				return user, identity, translateError(rollbackErr)
			}
			return user, identity, errPublicIDCollision
		}
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "user_identities_issuer_subject_unique" {
			if rollbackErr := database.Rollback(tx); rollbackErr != nil {
				return user, identity, translateError(rollbackErr)
			}
			return r.lookupIdentity(ctx, candidate.Issuer, candidate.Subject)
		}
		return user, identity, translateError(err)
	}
	user.CreatedAt, user.UpdatedAt = now, now
	return user, identity, nil
}

func (r *Repository) lookupIdentity(ctx context.Context, issuer, subject string) (domain.User, domain.UserIdentity, error) {
	var user domain.User
	var identity domain.UserIdentity
	err := scanIdentity(r.pool.QueryRow(ctx, `SELECT i.id,i.user_id,i.issuer,i.subject,i.email,i.email_verified,i.status,i.linked_at,i.last_used_at,i.revoked_at,i.created_at,i.updated_at,u.id,u.public_id,u.status,u.status_changed_at,u.last_login_at,u.created_at,u.updated_at,u.closed_at,u.version FROM healthos.user_identities i JOIN healthos.users u ON u.id=i.user_id WHERE i.issuer=$1 AND i.subject=$2`, issuer, subject), &identity, &user)
	return user, identity, translateError(err)
}

func (r *Repository) User(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `SELECT id,public_id,status,status_changed_at,last_login_at,created_at,updated_at,closed_at,version FROM healthos.users WHERE id=$1`, id).Scan(&u.ID, &u.PublicID, &u.Status, &u.StatusChangedAt, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt, &u.ClosedAt, &u.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, translateError(err)
}

func (r *Repository) UpdateUserStatus(ctx context.Context, user domain.User, expectedVersion int64, now time.Time) (domain.User, error) {
	now = user.StatusChangedAt.UTC()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, translateError(err)
	}
	defer func() { _ = database.Rollback(tx) }()
	var updated domain.User
	err = tx.QueryRow(ctx, `UPDATE healthos.users SET status=$2,status_changed_at=$3,updated_at=GREATEST(updated_at,$3),closed_at=$4,version=version+1 WHERE id=$1 AND version=$5 RETURNING id,public_id,status,status_changed_at,last_login_at,created_at,updated_at,closed_at,version`, user.ID, user.Status, now, user.ClosedAt, expectedVersion).Scan(&updated.ID, &updated.PublicID, &updated.Status, &updated.StatusChangedAt, &updated.LastLoginAt, &updated.CreatedAt, &updated.UpdatedAt, &updated.ClosedAt, &updated.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if checkErr := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM healthos.users WHERE id=$1)`, user.ID).Scan(&exists); checkErr != nil {
			return updated, translateError(checkErr)
		}
		if exists {
			return updated, apperror.ErrConflict
		}
		return updated, ErrNotFound
	}
	if err == nil && user.Status != domain.AccountActive {
		_, err = tx.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=GREATEST($2,created_at),revocation_reason=$3 WHERE user_id=$1 AND revoked_at IS NULL`, user.ID, now, "account_"+string(user.Status))
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	return updated, translateError(err)
}

func (r *Repository) RevokeIdentity(ctx context.Context, userID, identityID uuid.UUID, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return translateError(err)
	}
	defer func() { _ = database.Rollback(tx) }()
	var owner uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM healthos.users WHERE id=$1 FOR UPDATE`, userID).Scan(&owner); err != nil {
		return translateError(err)
	}
	result, err := tx.Exec(ctx, `UPDATE healthos.user_identities SET status='revoked',revoked_at=$3,updated_at=$3 WHERE id=$1 AND user_id=$2 AND status='active'`, identityID, userID, now)
	if err == nil && result.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=GREATEST($3,created_at),revocation_reason='identity_revoked' WHERE user_id=$1 AND user_identity_id=$2 AND revoked_at IS NULL`, userID, identityID, now)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	return translateError(err)
}

func (r *Repository) Profile(ctx context.Context, id uuid.UUID) (domain.UserProfile, error) {
	var p domain.UserProfile
	err := r.pool.QueryRow(ctx, `SELECT user_id,display_name,given_name,middle_name,family_name,preferred_name,locale,timezone,email,created_at,updated_at,version,oidc_initialized FROM healthos.user_profiles WHERE user_id=$1`, id).Scan(&p.UserID, &p.DisplayName, &p.GivenName, &p.MiddleName, &p.FamilyName, &p.PreferredName, &p.Locale, &p.Timezone, &p.Email, &p.CreatedAt, &p.UpdatedAt, &p.Version, &p.OIDCInitialized)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, translateError(err)
}

func (r *Repository) UpdateProfile(ctx context.Context, p domain.UserProfile) (domain.UserProfile, error) {
	_, err := r.pool.Exec(ctx, `UPDATE healthos.user_profiles SET display_name=$2,given_name=$3,family_name=$4,oidc_initialized=true,updated_at=$5,version=version+1 WHERE user_id=$1 AND NOT oidc_initialized`, p.UserID, p.DisplayName, p.GivenName, p.FamilyName, p.UpdatedAt)
	if err != nil {
		return p, translateError(err)
	}
	return r.Profile(ctx, p.UserID)
}

func (r *Repository) UpdateEditableProfile(ctx context.Context, userID uuid.UUID, patch application.ProfilePatch, updatedAt time.Time) (domain.UserProfile, error) {
	displayName, givenName := nullableText(patch.DisplayName), nullableText(patch.GivenName)
	familyName, middleName, preferredName := nullableText(patch.FamilyName.Value), nullableText(patch.MiddleName.Value), nullableText(patch.PreferredName.Value)
	locale, timezone := nullableText(patch.Locale), nullableText(patch.Timezone)
	var p domain.UserProfile
	err := r.pool.QueryRow(ctx, `UPDATE healthos.user_profiles SET display_name=COALESCE($2,display_name),given_name=COALESCE($3,given_name),middle_name=CASE WHEN $4 THEN $5 ELSE middle_name END,family_name=CASE WHEN $6 THEN $7 ELSE family_name END,preferred_name=CASE WHEN $8 THEN $9 ELSE preferred_name END,locale=COALESCE($10,locale),timezone=COALESCE($11,timezone),oidc_initialized=true,updated_at=$12,version=version+1 WHERE user_id=$1 AND ($13::bigint IS NULL OR version=$13) RETURNING user_id,display_name,given_name,middle_name,family_name,preferred_name,locale,timezone,email,created_at,updated_at,version,oidc_initialized`, userID, displayName, givenName, patch.MiddleName.Set, middleName, patch.FamilyName.Set, familyName, patch.PreferredName.Set, preferredName, locale, timezone, updatedAt, patch.ExpectedVersion).Scan(&p.UserID, &p.DisplayName, &p.GivenName, &p.MiddleName, &p.FamilyName, &p.PreferredName, &p.Locale, &p.Timezone, &p.Email, &p.CreatedAt, &p.UpdatedAt, &p.Version, &p.OIDCInitialized)
	if errors.Is(err, pgx.ErrNoRows) {
		if patch.ExpectedVersion != nil {
			var exists bool
			if checkErr := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM healthos.user_profiles WHERE user_id=$1)`, userID).Scan(&exists); checkErr != nil {
				return p, translateError(checkErr)
			}
			if exists {
				return p, apperror.ErrConflict
			}
		}
		return p, ErrNotFound
	}
	return p, translateError(err)
}

func nullableText(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func (r *Repository) CreateSession(ctx context.Context, s domain.ApplicationSession, digest [32]byte) error {
	var ipAddress any
	legacyIP := ""
	if s.IPAddress != nil {
		ipAddress = *s.IPAddress
		legacyIP = s.IPAddress.String()
	}
	var providerDigest []byte
	if s.ProviderSessionDigest != nil {
		providerDigest = s.ProviderSessionDigest[:]
	}
	err := database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if providerDigest != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO healthos.provider_session_markers(digest) VALUES($1) ON CONFLICT DO NOTHING`, providerDigest); err != nil {
				return err
			}
			var revoked *time.Time
			if err := tx.QueryRow(ctx, `SELECT revoked_at FROM healthos.provider_session_markers WHERE digest=$1 FOR UPDATE`, providerDigest).Scan(&revoked); err != nil {
				return err
			}
			if revoked != nil {
				return apperror.ErrUnauthenticated
			}
		}
		var status domain.AccountStatus
		if err := tx.QueryRow(ctx, `SELECT status FROM healthos.users WHERE id=$1 FOR UPDATE`, s.UserID).Scan(&status); err != nil {
			return err
		}
		if status != domain.AccountActive {
			return domain.ErrInactiveUser
		}
		var identityStatus domain.IdentityStatus
		if err := tx.QueryRow(ctx, `SELECT status FROM healthos.user_identities WHERE id=$1 AND user_id=$2 FOR UPDATE`, s.UserIdentityID, s.UserID).Scan(&identityStatus); err != nil {
			return err
		}
		if identityStatus != domain.IdentityActive {
			return domain.ErrRevokedIdentity
		}
		if _, err := tx.Exec(ctx, `INSERT INTO healthos.application_sessions(id,user_id,user_identity_id,token_digest,created_at,expires_at,last_seen_at,user_agent,ip_address,ip_address_inet,provider_session_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, s.ID, s.UserID, s.UserIdentityID, digest[:], s.CreatedAt, s.ExpiresAt, s.LastSeenAt, s.UserAgent, legacyIP, ipAddress, providerDigest); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE healthos.users SET last_login_at=GREATEST(last_login_at,$2),updated_at=GREATEST(updated_at,$2) WHERE id=$1`, s.UserID, s.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE healthos.user_identities SET last_used_at=GREATEST(last_used_at,$2) WHERE id=$1`, s.UserIdentityID, s.CreatedAt)
		return err
	})
	if errors.Is(err, domain.ErrInactiveUser) || errors.Is(err, domain.ErrRevokedIdentity) || errors.Is(err, apperror.ErrUnauthenticated) {
		return err
	}
	return translateError(err)
}

func (r *Repository) SessionByDigest(ctx context.Context, digest [32]byte, now time.Time) (domain.ApplicationSession, error) {
	var s domain.ApplicationSession
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return s, translateError(err)
	}
	defer func() { _ = database.Rollback(tx) }()
	var userID, identityID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT user_id,user_identity_id FROM healthos.application_sessions WHERE token_digest=$1 AND revoked_at IS NULL AND expires_at>$2 AND user_identity_id IS NOT NULL`, digest[:], now).Scan(&userID, &identityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, translateError(err)
	}
	var accountStatus domain.AccountStatus
	err = tx.QueryRow(ctx, `SELECT status FROM healthos.users WHERE id=$1 FOR SHARE`, userID).Scan(&accountStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, translateError(err)
	}
	if accountStatus != domain.AccountActive {
		return s, ErrNotFound
	}
	var identityStatus domain.IdentityStatus
	err = tx.QueryRow(ctx, `SELECT status FROM healthos.user_identities WHERE id=$1 AND user_id=$2 FOR SHARE`, identityID, userID).Scan(&identityStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, translateError(err)
	}
	if identityStatus != domain.IdentityActive {
		return s, ErrNotFound
	}
	err = tx.QueryRow(ctx, `SELECT id,user_id,user_identity_id,created_at,last_seen_at,expires_at,revoked_at,revocation_reason,user_agent,ip_address_inet FROM healthos.application_sessions WHERE token_digest=$1 AND revoked_at IS NULL AND expires_at>$2 FOR UPDATE`, digest[:], now).Scan(&s.ID, &s.UserID, &s.UserIdentityID, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.RevokedAt, &s.RevocationReason, &s.UserAgent, &s.IPAddress)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, translateError(err)
	}
	if s.LastSeenAt.Before(now.Add(-5 * time.Minute)) {
		if _, err = tx.Exec(ctx, `UPDATE healthos.application_sessions SET last_seen_at=$2 WHERE id=$1`, s.ID, now); err != nil {
			return s, translateError(err)
		}
		s.LastSeenAt = now
	}
	if err = tx.Commit(ctx); err != nil {
		return s, translateError(err)
	}
	return s, nil
}

func (r *Repository) Sessions(ctx context.Context, userID uuid.UUID, now time.Time) ([]domain.ApplicationSession, error) {
	rows, err := r.pool.Query(ctx, `SELECT s.id,s.user_id,s.user_identity_id,s.created_at,s.last_seen_at,s.expires_at,s.revoked_at,s.revocation_reason,s.user_agent,s.ip_address_inet FROM healthos.application_sessions s JOIN healthos.user_identities i ON i.id=s.user_identity_id AND i.user_id=s.user_id WHERE s.user_id=$1 AND s.revoked_at IS NULL AND s.expires_at>$2 AND i.status='active' ORDER BY s.created_at DESC`, userID, now)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	items := make([]domain.ApplicationSession, 0)
	for rows.Next() {
		var s domain.ApplicationSession
		if err := rows.Scan(&s.ID, &s.UserID, &s.UserIdentityID, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &s.RevokedAt, &s.RevocationReason, &s.UserAgent, &s.IPAddress); err != nil {
			return nil, translateError(err)
		}
		items = append(items, s)
	}
	return items, translateError(rows.Err())
}

func (r *Repository) RevokeSession(ctx context.Context, ownerID, sessionID uuid.UUID, now time.Time) (bool, error) {
	ct, err := r.pool.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=GREATEST($3,created_at),revocation_reason='user_requested' WHERE user_id=$1 AND id=$2 AND revoked_at IS NULL`, ownerID, sessionID, now)
	if err != nil {
		return false, translateError(err)
	}
	return ct.RowsAffected() == 1, nil
}

// RevokeAllSessions serializes with session creation using the account lock.
// New sessions established after this operation commits are not affected.
func (r *Repository) RevokeAllSessions(ctx context.Context, userID uuid.UUID, now time.Time) error {
	err := database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		var owner uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM healthos.users WHERE id=$1 FOR UPDATE`, userID).Scan(&owner); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=GREATEST($2,created_at),revocation_reason='user_logout_all' WHERE user_id=$1 AND revoked_at IS NULL`, userID, now)
		return err
	})
	return translateError(err)
}

func (r *Repository) RevokeByDigest(ctx context.Context, digest [32]byte, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=GREATEST($2,created_at),revocation_reason='user_logout' WHERE token_digest=$1 AND revoked_at IS NULL`, digest[:], now)
	return translateError(err)
}

func (r *Repository) CreateLoginTransaction(ctx context.Context, t application.LoginTransaction) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM healthos.oidc_login_transactions WHERE expires_at <= now()`)
	if err != nil {
		return translateError(err)
	}
	idDigest := sha256.Sum256([]byte(t.ID))
	_, err = r.pool.Exec(ctx, `INSERT INTO healthos.oidc_login_transactions(id_digest,state_digest,nonce,pkce_verifier,return_to,expires_at) VALUES($1,$2,$3,$4,$5,$6)`, idDigest[:], t.StateDigest[:], t.Nonce, t.Verifier, t.ReturnTo, t.ExpiresAt)
	return translateError(err)
}

func (r *Repository) ConsumeLoginTransaction(ctx context.Context, id string, now time.Time) (application.LoginTransaction, bool, error) {
	var t application.LoginTransaction
	var digest []byte
	idDigest := sha256.Sum256([]byte(id))
	err := r.pool.QueryRow(ctx, `DELETE FROM healthos.oidc_login_transactions WHERE id_digest=$1 AND expires_at>$2 RETURNING state_digest,nonce,pkce_verifier,return_to,expires_at`, idDigest[:], now).Scan(&digest, &t.Nonce, &t.Verifier, &t.ReturnTo, &t.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, false, nil
	}
	if err != nil {
		return t, false, translateError(err)
	}
	t.ID = id
	copy(t.StateDigest[:], digest)
	return t, true, nil
}

type rowScanner interface{ Scan(...any) error }

func scanIdentity(row rowScanner, identity *domain.UserIdentity, user *domain.User) error {
	err := row.Scan(&identity.ID, &identity.UserID, &identity.Issuer, &identity.Subject, &identity.Email, &identity.EmailVerified, &identity.Status, &identity.LinkedAt, &identity.LastUsedAt, &identity.RevokedAt, &identity.CreatedAt, &identity.UpdatedAt, &user.ID, &user.PublicID, &user.Status, &user.StatusChangedAt, &user.LastLoginAt, &user.CreatedAt, &user.UpdatedAt, &user.ClosedAt, &user.Version)
	return err
}

func insertVerifiedContact(ctx context.Context, tx pgx.Tx, identity domain.UserIdentity, now time.Time) error {
	normalized, err := domain.NormalizeContact(domain.ContactEmail, identity.Email)
	if err != nil {
		return nil
	}
	contactID, err := identifier.NewUUID()
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO healthos.user_contacts(id,user_id,type,value,normalized_value,is_primary,verified_at,verified_identity_id,created_at,updated_at) VALUES($1,$2,'email',$3,$4,NOT EXISTS(SELECT 1 FROM healthos.user_contacts WHERE user_id=$2 AND type='email' AND is_primary AND revoked_at IS NULL),$5,$6,$5,$5) ON CONFLICT (user_id,type,normalized_value) WHERE revoked_at IS NULL DO UPDATE SET verified_at=EXCLUDED.verified_at,verified_identity_id=EXCLUDED.verified_identity_id WHERE healthos.user_contacts.verified_at IS NULL`, contactID, identity.UserID, identity.Email, normalized, now, identity.ID)
	return err
}

func translateError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, context.Canceled):
		return apperror.Wrap(err, apperror.CodeCanceled)
	case errors.Is(err, context.DeadlineExceeded):
		return apperror.Wrap(err, apperror.CodeTimeout)
	case errors.Is(err, pgx.ErrNoRows):
		return apperror.Wrap(err, apperror.CodeNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperror.Wrap(err, apperror.CodeConflict)
	}
	return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func verifiedEmail(i domain.UserIdentity) string {
	if i.EmailVerified {
		return i.Email
	}
	return ""
}
