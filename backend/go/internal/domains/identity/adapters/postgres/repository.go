package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = apperror.ErrNotFound

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) ResolveOrCreate(ctx context.Context, candidate domain.UserIdentity, now time.Time) (domain.User, domain.UserIdentity, error) {
	var user domain.User
	var identity domain.UserIdentity
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return user, identity, translateError(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	err = scanIdentity(tx.QueryRow(ctx, `SELECT i.id,i.user_id,i.issuer,i.subject,i.email,i.email_verified,i.created_at,i.updated_at,u.status,u.created_at,u.updated_at FROM healthos.user_identities i JOIN healthos.users u ON u.id=i.user_id WHERE i.issuer=$1 AND i.subject=$2 FOR UPDATE OF i,u`, candidate.Issuer, candidate.Subject), &identity, &user)
	if err == nil {
		if candidate.EmailVerified {
			identity.Email, identity.EmailVerified, identity.UpdatedAt = candidate.Email, true, now
			_, err = tx.Exec(ctx, `UPDATE healthos.user_identities SET email=$2,email_verified=true,updated_at=$3 WHERE id=$1`, identity.ID, identity.Email, now)
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		return user, identity, translateError(err)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return user, identity, translateError(err)
	}
	user = domain.NewUser(now)
	identity.ID = candidate.ID
	identity.UserID = user.ID
	identity.Issuer, identity.Subject = candidate.Issuer, candidate.Subject
	identity.Email, identity.EmailVerified = candidate.Email, candidate.EmailVerified
	identity.CreatedAt, identity.UpdatedAt = now, now
	_, err = tx.Exec(ctx, `INSERT INTO healthos.users(id,status,created_at,updated_at) VALUES($1,$2,$3,$3)`, user.ID, user.Status, now)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO healthos.user_identities(id,user_id,issuer,subject,email,email_verified,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7)`, identity.ID, identity.UserID, identity.Issuer, identity.Subject, identity.Email, identity.EmailVerified, now)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO healthos.user_profiles(user_id,email,updated_at) VALUES($1,$2,$3)`, user.ID, verifiedEmail(identity), now)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "user_identities_issuer_subject_unique" {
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
	err := scanIdentity(r.pool.QueryRow(ctx, `SELECT i.id,i.user_id,i.issuer,i.subject,i.email,i.email_verified,i.created_at,i.updated_at,u.status,u.created_at,u.updated_at FROM healthos.user_identities i JOIN healthos.users u ON u.id=i.user_id WHERE i.issuer=$1 AND i.subject=$2`, issuer, subject), &identity, &user)
	return user, identity, translateError(err)
}

func (r *Repository) User(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `SELECT id,status,created_at,updated_at FROM healthos.users WHERE id=$1`, id).Scan(&u.ID, &u.Status, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, translateError(err)
}

func (r *Repository) Profile(ctx context.Context, id uuid.UUID) (domain.UserProfile, error) {
	var p domain.UserProfile
	err := r.pool.QueryRow(ctx, `SELECT user_id,display_name,given_name,family_name,email,updated_at FROM healthos.user_profiles WHERE user_id=$1`, id).Scan(&p.UserID, &p.DisplayName, &p.GivenName, &p.FamilyName, &p.Email, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, translateError(err)
}

func (r *Repository) UpdateProfile(ctx context.Context, p domain.UserProfile) (domain.UserProfile, error) {
	err := r.pool.QueryRow(ctx, `UPDATE healthos.user_profiles SET display_name=$2,given_name=$3,family_name=$4,email=$5,updated_at=$6 WHERE user_id=$1 RETURNING updated_at`, p.UserID, p.DisplayName, p.GivenName, p.FamilyName, p.Email, p.UpdatedAt).Scan(&p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, translateError(err)
}

func (r *Repository) CreateSession(ctx context.Context, s domain.ApplicationSession, digest [32]byte) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO healthos.application_sessions(id,user_id,token_digest,created_at,expires_at,last_seen_at,user_agent,ip_address) VALUES($1,$2,$3,$4,$5,$4,$6,$7)`, s.ID, s.UserID, digest[:], s.CreatedAt, s.ExpiresAt, s.UserAgent, s.IP)
	return translateError(err)
}

func (r *Repository) SessionByDigest(ctx context.Context, digest [32]byte, now time.Time) (domain.ApplicationSession, error) {
	var s domain.ApplicationSession
	err := r.pool.QueryRow(ctx, `SELECT id,user_id,created_at,expires_at,revoked_at,user_agent,ip_address FROM healthos.application_sessions WHERE token_digest=$1 AND revoked_at IS NULL AND expires_at>$2`, digest[:], now).Scan(&s.ID, &s.UserID, &s.CreatedAt, &s.ExpiresAt, &s.RevokedAt, &s.UserAgent, &s.IP)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if err == nil {
		_, err = r.pool.Exec(ctx, `UPDATE healthos.application_sessions SET last_seen_at=$2 WHERE id=$1 AND revoked_at IS NULL`, s.ID, now)
	}
	return s, translateError(err)
}

func (r *Repository) Sessions(ctx context.Context, userID uuid.UUID, now time.Time) ([]domain.ApplicationSession, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,user_id,created_at,expires_at,revoked_at,user_agent,ip_address FROM healthos.application_sessions WHERE user_id=$1 AND revoked_at IS NULL AND expires_at>$2 ORDER BY created_at DESC`, userID, now)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	items := make([]domain.ApplicationSession, 0)
	for rows.Next() {
		var s domain.ApplicationSession
		if err := rows.Scan(&s.ID, &s.UserID, &s.CreatedAt, &s.ExpiresAt, &s.RevokedAt, &s.UserAgent, &s.IP); err != nil {
			return nil, translateError(err)
		}
		items = append(items, s)
	}
	return items, translateError(rows.Err())
}

func (r *Repository) RevokeSession(ctx context.Context, ownerID, sessionID uuid.UUID, now time.Time) (bool, error) {
	ct, err := r.pool.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=$3 WHERE user_id=$1 AND id=$2 AND revoked_at IS NULL`, ownerID, sessionID, now)
	if err != nil {
		return false, translateError(err)
	}
	return ct.RowsAffected() == 1, nil
}

func (r *Repository) RevokeByDigest(ctx context.Context, digest [32]byte, now time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=$2 WHERE token_digest=$1 AND revoked_at IS NULL`, digest[:], now)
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
	err := row.Scan(&identity.ID, &identity.UserID, &identity.Issuer, &identity.Subject, &identity.Email, &identity.EmailVerified, &identity.CreatedAt, &identity.UpdatedAt, &user.Status, &user.CreatedAt, &user.UpdatedAt)
	user.ID = identity.UserID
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
