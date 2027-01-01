package auth

import (
	"context"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/mailbox"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/auth/internal/adapters/postgres"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MaintenanceResult struct {
	Challenges, IPBuckets int64
	MailboxMessages       int
}

func Maintain(ctx context.Context, pool *pgxpool.Pool, verificationTTL, recoveryTTL time.Duration) (MaintenanceResult, error) {
	store := postgres.Store{Pool: pool}
	challenges, buckets, err := store.CleanupRecovery(ctx)
	if err != nil {
		return MaintenanceResult{}, err
	}
	messages, err := mailbox.Cleanup(ctx, "/mailbox", verificationTTL, recoveryTTL, 32)
	if err != nil {
		return MaintenanceResult{}, apperror.Wrap(err, apperror.CodeDependencyUnavailable)
	}
	return MaintenanceResult{Challenges: challenges, IPBuckets: buckets, MailboxMessages: messages}, nil
}
