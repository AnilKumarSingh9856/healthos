package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/jackc/pgx/v5"
)

// Serialize both use cases by normalized address, including first registration
// when no row exists. A hash collision only serializes unrelated requests.
func (s Store) withEmail(ctx context.Context, email string, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 728003))", email); err != nil {
			return err
		}
		return fn(tx)
	})
	if errors.Is(err, apperror.ErrInvalidVerification) {
		return apperror.ErrInvalidVerification
	}
	return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) Reserve(ctx context.Context, c application.Challenge, p application.Policy) (time.Time, error) {
	var expires time.Time
	err := s.withEmail(ctx, c.Email, func(tx pgx.Tx) error {
		// Never clean up live challenges or recent delivery history.
		_, err := tx.Exec(ctx, `DELETE FROM auth.email_registrations WHERE id IN
 (SELECT id FROM auth.email_registrations WHERE created_at < statement_timestamp()-interval '24 hours'
 AND expires_at <= statement_timestamp() ORDER BY created_at,id LIMIT 32)`)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO auth.email_registrations(id,email_normalized,token_hash,expires_at)
 SELECT $1::uuid,$2::text,$3::bytea,statement_timestamp()+$4*interval '1 second'
 WHERE NOT EXISTS (SELECT FROM auth.credentials WHERE email_normalized=$2)
 AND NOT EXISTS (SELECT FROM auth.email_registrations WHERE email_normalized=$2
 AND created_at > statement_timestamp()-$5*interval '1 second')
 AND (SELECT count(*) FROM auth.email_registrations WHERE email_normalized=$2
 AND created_at > statement_timestamp()-interval '1 hour') < $6 RETURNING expires_at`,
			c.ID, c.Email, c.Digest[:], p.Lifetime.Seconds(), p.Cooldown.Seconds(), p.PerHour).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return expires, err
}

func (s Store) Pending(ctx context.Context, digest [32]byte) (string, error) {
	var email string
	err := s.Pool.QueryRow(ctx, `SELECT email_normalized FROM auth.email_registrations
 WHERE token_hash=$1 AND expires_at>statement_timestamp()`, digest[:]).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.ErrInvalidVerification
	}
	return email, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) Activate(ctx context.Context, email string, digest [32]byte, hash string) error {
	return s.withEmail(ctx, email, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM auth.email_registrations WHERE email_normalized=$1
 AND token_hash=$2 AND expires_at>clock_timestamp()`, email, digest[:])
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperror.ErrInvalidVerification
		}
		id, err := identity.CreateIn(ctx, tx)
		if err != nil {
			return err
		}
		tag, err = tx.Exec(ctx, `INSERT INTO auth.credentials(user_id,email_normalized,password_hash,email_verified_at)
 VALUES ($1,$2,$3,statement_timestamp()) ON CONFLICT (email_normalized) DO NOTHING`, id, email, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperror.ErrInvalidVerification
		}
		_, err = tx.Exec(ctx, "DELETE FROM auth.email_registrations WHERE email_normalized=$1", email)
		return err
	})
}
