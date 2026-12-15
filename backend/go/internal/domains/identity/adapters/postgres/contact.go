package postgres

import (
	"context"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SyncPhone stores only a trusted verified phone and retires outdated proof
// for that same identity. Other mappings and contacts are not modified.
// Provider snapshots are ordered by the locally observed timestamp; this is
// not a continuous upstream revocation feed or an authorization decision.
func (r *Repository) SyncPhone(ctx context.Context, userID, identityID uuid.UUID, observation domain.PhoneObservation) error {
	if userID == uuid.Nil || identityID == uuid.Nil || observation.ObservedAt.IsZero() {
		return apperror.ErrInvalidRequest
	}
	now := observation.ObservedAt.UTC()
	number := observation.VerifiedNumber()
	err := database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		var account domain.AccountStatus
		if err := tx.QueryRow(ctx, `SELECT status FROM healthos.users WHERE id=$1 FOR UPDATE`, userID).Scan(&account); err != nil {
			return err
		}
		if account != domain.AccountActive {
			return apperror.ErrUnauthenticated
		}
		var status domain.IdentityStatus
		var last *time.Time
		if err := tx.QueryRow(ctx, `SELECT status,phone_observed_at FROM healthos.user_identities WHERE id=$1 AND user_id=$2 FOR UPDATE`, identityID, userID).Scan(&status, &last); err != nil {
			return err
		}
		if status != domain.IdentityActive {
			return apperror.ErrUnauthenticated
		}
		if last != nil && !now.After(*last) {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE healthos.user_contacts SET revoked_at=GREATEST($3,created_at) WHERE user_id=$1 AND verified_identity_id=$2 AND type='phone' AND revoked_at IS NULL AND ($4='' OR normalized_value<>$4)`, userID, identityID, now, number); err != nil {
			return err
		}
		if number != "" {
			contact, err := domain.NewUserContact(userID, domain.ContactPhone, number, nil, now)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `INSERT INTO healthos.user_contacts(id,user_id,type,value,normalized_value,is_primary,verified_at,verified_identity_id,created_at,updated_at) VALUES($1,$2,'phone',$3,$3,NOT EXISTS(SELECT 1 FROM healthos.user_contacts WHERE user_id=$2 AND type='phone' AND is_primary AND revoked_at IS NULL),$4,$5,$4,$4) ON CONFLICT (user_id,type,normalized_value) WHERE revoked_at IS NULL DO UPDATE SET verified_at=EXCLUDED.verified_at,verified_identity_id=EXCLUDED.verified_identity_id WHERE healthos.user_contacts.verified_at IS NULL`, contact.ID, userID, number, now, identityID)
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE healthos.user_identities SET phone_observed_at=$2 WHERE id=$1`, identityID, now)
		return err
	})
	if _, ok := apperror.CodeOf(err); ok {
		return err
	}
	return translateError(err)
}

// Contacts returns only the caller's active contacts. A revoked identity is
// not presented as current verification evidence.
func (r *Repository) Contacts(ctx context.Context, userID uuid.UUID) ([]domain.UserContact, error) {
	rows, err := r.pool.Query(ctx, `SELECT c.id,c.user_id,c.type,c.value,c.normalized_value,c.label,c.is_primary,CASE WHEN i.status='active' THEN c.verified_at END,CASE WHEN i.status='active' THEN c.verified_identity_id END,c.created_at,c.updated_at,c.revoked_at FROM healthos.user_contacts c JOIN healthos.users u ON u.id=c.user_id LEFT JOIN healthos.user_identities i ON i.id=c.verified_identity_id AND i.user_id=c.user_id WHERE c.user_id=$1 AND c.revoked_at IS NULL AND u.status='active' ORDER BY c.type,c.is_primary DESC,c.created_at,c.id`, userID)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	items := make([]domain.UserContact, 0)
	for rows.Next() {
		var item domain.UserContact
		if err := rows.Scan(&item.ID, &item.UserID, &item.Type, &item.Value, &item.NormalizedValue, &item.Label, &item.IsPrimary, &item.VerifiedAt, &item.VerifiedIdentityID, &item.CreatedAt, &item.UpdatedAt, &item.RevokedAt); err != nil {
			return nil, translateError(err)
		}
		items = append(items, item)
	}
	return items, translateError(rows.Err())
}
