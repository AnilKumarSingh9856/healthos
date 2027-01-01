package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
)

type Policy struct {
	Lifetime, Cooldown time.Duration
	PerHour            int
}

type Challenge struct {
	ID     uuid.UUID
	Email  string
	Digest [32]byte
}

type Delivery interface {
	Send(context.Context, uuid.UUID, string, string, time.Time) error
}

type RecoveryDelivery interface {
	SendRecovery(context.Context, uuid.UUID, string, string, time.Time) error
}

// Register only reserves a delivery. Never persist the raw secret in PostgreSQL.
func (s Service) Register(ctx context.Context, email string) error {
	id, err := identifier.NewUUID()
	if err != nil {
		return apperror.ErrInternal
	}
	var secret [32]byte
	rand.Read(secret[:])
	c := Challenge{ID: id, Email: Normalize(email), Digest: sha256.Sum256(secret[:])}
	expires, err := s.Store.Reserve(ctx, c, s.Policy)
	if err != nil || expires.IsZero() {
		return err
	}
	return s.Delivery.Send(ctx, id, c.Email, base64.RawURLEncoding.EncodeToString(secret[:]), expires)
}

func (s Service) VerifyEmail(ctx context.Context, token, p string) error {
	if utf8.RuneCountInString(p) < 15 {
		return apperror.ErrInvalidRequest
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if len(token) != 43 || err != nil || len(raw) != 32 {
		return apperror.ErrInvalidVerification
	}
	digest := sha256.Sum256(raw)
	email, err := s.Store.Pending(ctx, digest)
	if err != nil {
		return err
	}
	// Argon2 runs outside the transaction. Activation rechecks ownership under lock.
	hash, err := s.Passwords.Hash(ctx, p)
	if err != nil {
		return err
	}
	return s.Store.Activate(ctx, email, digest, hash)
}
