package postgres

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	recoveryLockSeed = 728004
	recoveryIPSeed   = 728005
	recoveryIPCap    = 4096
	recoveryIPTTL    = 5 * time.Minute
	recoveryIPBatch  = 32
	recoveryBatch    = 128
)

func (s Store) VerifiedCredential(ctx context.Context, email string) (uuid.UUID, error) {
	var userID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM auth.credentials
 WHERE email_normalized=$1 AND email_verified_at IS NOT NULL`, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apperror.ErrUnauthenticated
	}
	return userID, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) withRecoveryUser(ctx context.Context, userID uuid.UUID, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 728004))", userID.String()); err != nil {
			return err
		}
		return fn(tx)
	})
	switch {
	case errors.Is(err, apperror.ErrInvalidRecovery):
		return apperror.ErrInvalidRecovery
	case errors.Is(err, apperror.ErrInternal):
		return apperror.ErrInternal
	default:
		return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
	}
}

func (s Store) ReserveRecovery(ctx context.Context, c application.RecoveryChallenge, p application.RecoveryPolicy) (time.Time, error) {
	var expires time.Time
	err := s.withRecoveryUser(ctx, c.UserID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `WITH clock AS (SELECT clock_timestamp() AS now)
 INSERT INTO auth.password_recovery_challenges(id,user_id,token_hash,expires_at)
 SELECT $1,$2,$3,clock.now+$4*interval '1 second' FROM clock
 WHERE NOT EXISTS (
   SELECT FROM auth.password_recovery_challenges
   WHERE user_id=$2 AND created_at>clock.now-$5*interval '1 second'
 )
 AND (SELECT count(*) FROM auth.password_recovery_challenges
      WHERE user_id=$2 AND created_at>clock.now-interval '1 hour')<$6
 RETURNING expires_at`, c.ID, c.UserID, c.Digest[:], p.Lifetime.Seconds(), p.Cooldown.Seconds(), p.PerHour).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return expires, err
}

func (s Store) PendingRecovery(ctx context.Context, digest [32]byte) (uuid.UUID, error) {
	var userID uuid.UUID
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM auth.password_recovery_challenges
 WHERE token_hash=$1 AND consumed_at IS NULL AND expires_at>clock_timestamp()`, digest[:]).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apperror.ErrInvalidRecovery
	}
	return userID, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
}

func (s Store) ResetRecovery(ctx context.Context, userID uuid.UUID, digest [32]byte, passwordHash string) error {
	return s.withRecoveryUser(ctx, userID, func(tx pgx.Tx) error {
		var challengeID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM auth.password_recovery_challenges
 WHERE user_id=$1 AND token_hash=$2 AND consumed_at IS NULL
   AND expires_at>clock_timestamp()
 FOR UPDATE`, userID, digest[:]).Scan(&challengeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.ErrInvalidRecovery
		}
		if err != nil {
			return err
		}

		var version int64
		err = tx.QueryRow(ctx, `SELECT credential_version FROM auth.credentials
 WHERE user_id=$1 AND email_verified_at IS NOT NULL`, userID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.ErrInvalidRecovery
		}
		if err != nil {
			return err
		}
		if version == math.MaxInt64 {
			return apperror.ErrInternal
		}
		tag, err := tx.Exec(ctx, `UPDATE auth.credentials
 SET password_hash=$2,credential_version=credential_version+1
 WHERE user_id=$1 AND email_verified_at IS NOT NULL AND credential_version=$3`,
			userID, passwordHash, version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperror.ErrInvalidRecovery
		}
		tag, err = tx.Exec(ctx, `UPDATE auth.password_recovery_challenges
 SET consumed_at=clock_timestamp() WHERE id=$1 AND consumed_at IS NULL`, challengeID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperror.ErrInvalidRecovery
		}
		_, err = tx.Exec(ctx, `UPDATE auth.password_recovery_challenges
 SET consumed_at=clock_timestamp() WHERE user_id=$1 AND consumed_at IS NULL`, userID)
		return err
	})
}

func (s Store) TakeRecoveryIP(ctx context.Context, endpoint application.RecoveryEndpoint, ip netip.Addr) (bool, error) {
	burst := 30
	if endpoint == application.RecoveryResetEndpoint {
		burst = 5
	}
	var allowed bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tokens, lastRefill, now, found, err := recoveryIPBucket(ctx, tx, endpoint, ip)
		if err != nil {
			return err
		}
		if !found {
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 728005))", string(endpoint)); err != nil {
				return err
			}
			tokens, lastRefill, now, found, err = recoveryIPBucket(ctx, tx, endpoint, ip)
			if err != nil {
				return err
			}
			if !found {
				if err := pruneRecoveryIP(ctx, tx, endpoint, recoveryIPBatch); err != nil {
					return err
				}
				var count int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM auth.password_recovery_ip_buckets WHERE endpoint=$1", string(endpoint)).Scan(&count); err != nil {
					return err
				}
				if count >= recoveryIPCap {
					allowed = false
					return nil
				}
				err := tx.QueryRow(ctx, `WITH clock AS (SELECT clock_timestamp() AS now)
 INSERT INTO auth.password_recovery_ip_buckets(endpoint,peer_ip,tokens,last_refill_at,last_seen_at)
 SELECT $1,$2::inet,$3-1,clock.now,clock.now FROM clock RETURNING true`,
					string(endpoint), ip.String(), burst).Scan(&allowed)
				return err
			}
		}

		steps := int64(0)
		if elapsed := now.Sub(lastRefill); elapsed > 0 {
			steps = int64(elapsed / (2 * time.Second))
		}
		if steps > int64(burst) {
			steps = int64(burst)
		}
		filled := tokens + int(steps)
		if filled > burst {
			filled = burst
		}
		allowed = filled > 0
		if allowed {
			filled--
		}
		if tokens+int(steps) >= burst {
			lastRefill = now
		} else {
			lastRefill = lastRefill.Add(time.Duration(steps) * 2 * time.Second)
		}
		_, err = tx.Exec(ctx, `UPDATE auth.password_recovery_ip_buckets
 SET tokens=$3,last_refill_at=$4,last_seen_at=$5
 WHERE endpoint=$1 AND peer_ip=$2::inet`, string(endpoint), ip.String(), filled, lastRefill, now)
		return err
	})
	if err != nil {
		return false, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
	}
	return allowed, nil
}

func recoveryIPBucket(ctx context.Context, tx pgx.Tx, endpoint application.RecoveryEndpoint, ip netip.Addr) (int, time.Time, time.Time, bool, error) {
	var tokens int
	var lastRefill, now time.Time
	// Sample time after acquiring the row lock, including an unchanged row
	// held by another transaction. A target-list clock may precede LockRows.
	err := tx.QueryRow(ctx, `WITH locked AS MATERIALIZED (SELECT tokens,last_refill_at
 FROM auth.password_recovery_ip_buckets
 WHERE endpoint=$1 AND peer_ip=$2::inet FOR UPDATE) SELECT tokens,last_refill_at,clock_timestamp() FROM locked`, string(endpoint), ip.String()).Scan(&tokens, &lastRefill, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, time.Time{}, time.Time{}, false, nil
	}
	return tokens, lastRefill, now, err == nil, err
}

func pruneRecoveryIP(ctx context.Context, tx pgx.Tx, endpoint application.RecoveryEndpoint, limit int) error {
	_, err := tx.Exec(ctx, `WITH stale AS (
 SELECT endpoint,peer_ip FROM auth.password_recovery_ip_buckets
 WHERE endpoint=$1 AND last_seen_at<clock_timestamp()-$2*interval '1 second'
 ORDER BY last_seen_at,peer_ip LIMIT $3 FOR UPDATE SKIP LOCKED
 )
 DELETE FROM auth.password_recovery_ip_buckets b USING stale s
 WHERE b.endpoint=s.endpoint AND b.peer_ip=s.peer_ip`, string(endpoint), recoveryIPTTL.Seconds(), limit)
	return err
}

func (s Store) CleanupRecovery(ctx context.Context) (int64, int64, error) {
	var challenges, ipBuckets int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `WITH stale AS (
 SELECT id FROM auth.password_recovery_challenges
 WHERE created_at<clock_timestamp()-interval '1 hour'
   AND (consumed_at IS NOT NULL OR expires_at<=clock_timestamp())
 ORDER BY created_at,id LIMIT $1 FOR UPDATE SKIP LOCKED
 )
 DELETE FROM auth.password_recovery_challenges c USING stale s WHERE c.id=s.id`, recoveryBatch)
		if err != nil {
			return err
		}
		challenges = tag.RowsAffected()
		tag, err = tx.Exec(ctx, `WITH stale AS (
 SELECT endpoint,peer_ip FROM auth.password_recovery_ip_buckets
 WHERE last_seen_at<clock_timestamp()-$1*interval '1 second'
 ORDER BY last_seen_at,endpoint,peer_ip LIMIT $2 FOR UPDATE SKIP LOCKED
 )
 DELETE FROM auth.password_recovery_ip_buckets b USING stale s
 WHERE b.endpoint=s.endpoint AND b.peer_ip=s.peer_ip`, recoveryIPTTL.Seconds(), recoveryBatch)
		if err != nil {
			return err
		}
		ipBuckets = tag.RowsAffected()
		return nil
	})
	if err != nil {
		return 0, 0, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
	}
	return challenges, ipBuckets, nil
}
