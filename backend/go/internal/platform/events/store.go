package events

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
)

func Seed(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	event, err := New()
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	err = database.InTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO healthos.dev_probe(event_id) VALUES ($1)", event.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO healthos.dev_outbox(event_id,body) VALUES ($1,$2)", event.ID, body)
		return err
	})
	return event.ID, err
}

type Claim struct {
	ID, Token string
	Body      []byte
}

func ClaimNext(ctx context.Context, pool *pgxpool.Pool) (Claim, error) {
	var c Claim
	token, err := ID()
	if err != nil {
		return c, err
	}
	c.Token = token
	err = pool.QueryRow(ctx, `WITH candidate AS (
		SELECT event_id FROM healthos.dev_outbox
		WHERE published_at IS NULL AND quarantined_at IS NULL
		  AND next_attempt_at <= now() AND (lease_until IS NULL OR lease_until <= now())
		ORDER BY created_at,event_id LIMIT 1 FOR UPDATE SKIP LOCKED
	)
	UPDATE healthos.dev_outbox o SET lease_token=$1,lease_until=now()+interval '60 seconds'
	FROM candidate c WHERE o.event_id=c.event_id
	RETURNING o.event_id::text,o.body`, token).Scan(&c.ID, &c.Body)
	return c, err
}

// Finish fences stale claims. A successful send followed by a failed database
// acknowledgement intentionally produces at-least-once redelivery.
func Finish(ctx context.Context, pool *pgxpool.Pool, c Claim, published bool) error {
	result, err := pool.Exec(ctx, `UPDATE healthos.dev_outbox SET
		published_at=CASE WHEN $3 THEN now() ELSE published_at END,
		attempts=attempts+CASE WHEN $3 THEN 0 ELSE 1 END,
		quarantined_at=CASE WHEN NOT $3 AND attempts+1>=8 THEN now() ELSE quarantined_at END,
		next_attempt_at=now()+make_interval(secs=>LEAST(60, (1 << LEAST(attempts,6)))),
		lease_token=NULL,lease_until=NULL
		WHERE event_id=$1 AND lease_token=$2 AND lease_until>now()`, c.ID, c.Token, published)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return errors.New("outbox claim lost")
	}
	return nil
}

func Apply(ctx context.Context, pool *pgxpool.Pool, record *kgo.Record) error {
	hash := sha256.Sum256(record.Value)
	event, decodeErr := Decode(record.Value)
	return database.InTx(ctx, pool, func(tx pgx.Tx) error {
		quarantine := func(reason string) error {
			_, err := tx.Exec(ctx, `INSERT INTO healthos.dev_quarantine(topic,partition,record_offset,body_hash,reason)
			VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, record.Topic, record.Partition, record.Offset, hash[:], reason)
			return err
		}
		if decodeErr != nil || record.Topic != Topic || string(record.Key) != event.ID {
			return quarantine("invalid_event")
		}
		tag, err := tx.Exec(ctx, "INSERT INTO healthos.dev_inbox(event_id,body_hash) VALUES ($1,$2) ON CONFLICT DO NOTHING", event.ID, hash[:])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var previous []byte
			if err := tx.QueryRow(ctx, "SELECT body_hash FROM healthos.dev_inbox WHERE event_id=$1", event.ID).Scan(&previous); err != nil {
				return err
			}
			if !bytes.Equal(hash[:], previous) {
				return quarantine("event_conflict")
			}
		} else {
			if _, err = tx.Exec(ctx, "INSERT INTO healthos.dev_effect(event_id) VALUES ($1)", event.ID); err != nil {
				return err
			}
		}
		// A distinct broker offset proves the duplicate reached the consumer.
		_, err = tx.Exec(ctx, "INSERT INTO healthos.dev_delivery_observation(topic,partition,record_offset,event_id) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING", record.Topic, record.Partition, record.Offset, event.ID)
		return err
	})
}
