package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestTranslateErrorClassifiesPostgresAndContextFailures(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "missing", err: pgx.ErrNoRows, want: apperror.ErrNotFound},
		{name: "duplicate", err: &pgconn.PgError{Code: "23505", Message: "private duplicate detail"}, want: apperror.ErrConflict},
		{name: "timeout", err: context.DeadlineExceeded, want: apperror.ErrTimeout},
		{name: "canceled", err: context.Canceled, want: apperror.ErrCanceled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := translateError(test.err)
			if !errors.Is(got, test.want) || errors.Is(got, test.err) == false {
				t.Fatalf("translateError(%v) = %v", test.err, got)
			}
			if test.name == "duplicate" && got.Error() == "private duplicate detail" {
				t.Fatal("translated error must not expose raw PostgreSQL details")
			}
		})
	}
}
