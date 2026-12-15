package postgres

import (
	"context"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// RevokeProviderSession is idempotent. The marker prevents any later issuance
// against a terminated upstream sid, including a callback already in flight.
func (r *Repository) RevokeProviderSession(ctx context.Context, digest [32]byte, now time.Time) error {
	err := database.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO healthos.provider_session_markers(digest,revoked_at) VALUES($1,$2) ON CONFLICT (digest) DO UPDATE SET revoked_at=COALESCE(healthos.provider_session_markers.revoked_at,EXCLUDED.revoked_at)`, digest[:], now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE healthos.application_sessions SET revoked_at=GREATEST($2,created_at),revocation_reason='provider_session_revoked' WHERE provider_session_digest=$1 AND revoked_at IS NULL`, digest[:], now)
		return err
	})
	return translateError(err)
}
