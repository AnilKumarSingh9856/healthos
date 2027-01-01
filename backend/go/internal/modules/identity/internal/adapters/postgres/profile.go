package postgres

import (
	"context"
	"errors"
	"math"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProfileStore struct {
	Pool *pgxpool.Pool
}

func (s ProfileStore) GetProfile(ctx context.Context, id uuid.UUID) (domain.Profile, error) {
	profile, status, err := readProfile(ctx, s.Pool, id)
	if err != nil {
		return domain.Profile{}, mapProfileError(err)
	}
	if status != string(domain.AccountActive) {
		return domain.Profile{}, apperror.ErrUnauthenticated
	}
	return profile, nil
}

func (s ProfileStore) UpdateProfile(ctx context.Context, id uuid.UUID, name *string, expected int64) (domain.Profile, bool, error) {
	var profile domain.Profile
	changed := false
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		current, status, err := readProfileTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if status != string(domain.AccountActive) {
			return apperror.ErrUnauthenticated
		}
		if current.Version != expected {
			return apperror.ErrConflict
		}
		if sameDisplayName(current.DisplayName, name) {
			profile = current
			return nil
		}
		if current.Version == math.MaxInt64 {
			return apperror.ErrInternal
		}
		var updatedName pgtype.Text
		err = tx.QueryRow(ctx, `UPDATE identity.users
 SET display_name=$2,profile_version=profile_version+1,updated_at=clock_timestamp()
 WHERE id=$1 AND status='active' AND profile_version=$3
   AND profile_version<9223372036854775807
   AND display_name IS DISTINCT FROM $2
 RETURNING display_name,profile_version`, id, name, expected).
			Scan(&updatedName, &profile.Version)
		if err != nil {
			return err
		}
		if updatedName.Valid {
			value := updatedName.String
			profile.DisplayName = &value
		}
		changed = true
		return nil
	})
	if err != nil {
		return domain.Profile{}, false, mapProfileError(err)
	}
	return profile, changed, nil
}

func readProfile(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id uuid.UUID) (domain.Profile, string, error) {
	return readProfileQuery(ctx, q, id, false)
}

func readProfileTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (domain.Profile, string, error) {
	return readProfileQuery(ctx, tx, id, lock)
}

func readProfileQuery(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id uuid.UUID, lock bool) (domain.Profile, string, error) {
	query := `SELECT display_name,profile_version,status FROM identity.users WHERE id=$1`
	if lock {
		query += " FOR UPDATE"
	}
	var name pgtype.Text
	var profile domain.Profile
	var status string
	err := q.QueryRow(ctx, query, id).Scan(&name, &profile.Version, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Profile{}, "", apperror.ErrUnauthenticated
	}
	if err != nil {
		return domain.Profile{}, "", err
	}
	if profile.Version <= 0 {
		return domain.Profile{}, "", apperror.ErrInternal
	}
	if name.Valid {
		value := name.String
		profile.DisplayName = &value
	}
	return profile, status, nil
}

func sameDisplayName(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func mapProfileError(err error) error {
	switch {
	case errors.Is(err, apperror.ErrUnauthenticated):
		return apperror.ErrUnauthenticated
	case errors.Is(err, apperror.ErrConflict):
		return apperror.ErrConflict
	case errors.Is(err, apperror.ErrInternal):
		return apperror.ErrInternal
	default:
		return apperror.Wrap(err, apperror.CodeDependencyUnavailable)
	}
}
