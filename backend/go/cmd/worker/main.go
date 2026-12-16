package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/config"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/events"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/observability/logging"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"github.com/twmb/franz-go/pkg/kgo"
)

func publish(ctx context.Context, pool *pgxpool.Pool, client *kgo.Client, logger zerolog.Logger) error {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		claim, err := events.ClaimNext(attempt, pool)
		cancel()
		if errors.Is(err, pgx.ErrNoRows) {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		if err != nil {
			return err
		}
		send, cancel := context.WithTimeout(ctx, 20*time.Second)
		err = events.Publish(send, client, claim.ID, claim.Body)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ack, cancel := context.WithTimeout(ctx, 5*time.Second)
		finishErr := events.Finish(ack, pool, claim, err == nil)
		cancel()
		if finishErr != nil {
			return finishErr
		}
		if err != nil {
			logger.Warn().Msg("synthetic publication failed; retry scheduled or quarantined")
		}
	}
	return ctx.Err()
}

func consume(ctx context.Context, pool *pgxpool.Pool, client *kgo.Client) error {
	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 1)
		if err := fetches.Err(); err != nil {
			client.AllowRebalance()
			return err
		}
		for _, record := range fetches.Records() {
			process, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := events.Apply(process, pool, record)
			cancel()
			if err != nil {
				client.AllowRebalance()
				return err
			}
			commit, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = client.CommitRecords(commit, record)
			cancel()
			if err != nil {
				client.AllowRebalance()
				return err
			}
		}
		client.AllowRebalance()
	}
	return ctx.Err()
}

func run(ctx context.Context, cfg config.Config, logger zerolog.Logger) error {
	pool, err := database.OpenLocal(ctx, "control", cfg.Container)
	if err != nil {
		return err
	}
	defer pool.Close()
	if len(os.Args) == 2 && os.Args[1] == "seed" {
		seed, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		id, err := events.Seed(seed, pool)
		if err == nil {
			fmt.Println(id)
		}
		return err
	}
	if len(os.Args) != 1 {
		return errors.New("unsupported worker command")
	}
	producer, err := events.Producer()
	if err != nil {
		return err
	}
	defer producer.Close()
	consumer, err := events.Consumer()
	if err != nil {
		return err
	}
	defer consumer.CloseAllowingRebalance()
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 2)
	go func() { done <- publish(child, pool, producer, logger) }()
	go func() { done <- consume(child, pool, consumer) }()
	first := <-done
	cancel()
	second := <-done
	if ctx.Err() != nil {
		return nil
	}
	// The sibling normally exits on cancellation. Preserve simultaneous failures.
	if errors.Is(second, context.Canceled) {
		return first
	}
	return errors.Join(first, second)
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		_, _ = os.Stderr.WriteString("configuration invalid\n")
		os.Exit(1)
	}
	logger, err := logging.New(os.Stderr, cfg.Log.Level, "worker")
	if err != nil {
		_, _ = os.Stderr.WriteString("logger configuration invalid\n")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, cfg, logger); err != nil {
		logger.Error().Msg("synthetic worker stopped; inspect dependency health")
		os.Exit(1)
	}
}
