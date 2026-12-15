package postgres

import "context"

// PurgeOldSessions removes at most 500 expired or revoked sessions older than
// the database-enforced development retention floor. It never deletes users,
// identities, contacts, or durable security history.
func (r *Repository) PurgeOldSessions(ctx context.Context) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `SELECT healthos.purge_old_identity_sessions(NULL)`).Scan(&count)
	return count, translateError(err)
}
