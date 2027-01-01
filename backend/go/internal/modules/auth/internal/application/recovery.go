package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
)

func (s Service) ForgotPassword(ctx context.Context, email string) error {
	email = Normalize(email)
	userID, err := s.Store.VerifiedCredential(ctx, email)
	if errors.Is(err, apperror.ErrUnauthenticated) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = s.Accounts.ActivePublicID(ctx, userID); errors.Is(err, apperror.ErrUnauthenticated) {
		return nil
	} else if err != nil {
		return err
	}

	id, err := identifier.NewUUID()
	if err != nil {
		return apperror.ErrInternal
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return apperror.ErrInternal
	}
	challenge := RecoveryChallenge{ID: id, UserID: userID, Digest: sha256.Sum256(secret[:])}
	expires, err := s.Store.ReserveRecovery(ctx, challenge, s.RecoveryPolicy)
	if err != nil || expires.IsZero() {
		return err
	}
	return s.RecoveryDelivery.SendRecovery(ctx, id, email, base64.RawURLEncoding.EncodeToString(secret[:]), expires)
}

func (s Service) ResetPassword(ctx context.Context, encodedToken, newPassword string) error {
	if utf8.RuneCountInString(newPassword) < 15 || len(newPassword) > 1024 {
		return apperror.ErrInvalidRequest
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encodedToken)
	if err != nil || len(encodedToken) != 43 || len(raw) != 32 ||
		base64.RawURLEncoding.EncodeToString(raw) != encodedToken {
		return apperror.ErrInvalidRecovery
	}
	digest := sha256.Sum256(raw)
	userID, err := s.Store.PendingRecovery(ctx, digest)
	if err != nil {
		return err
	}
	if _, err = s.Accounts.ActivePublicID(ctx, userID); errors.Is(err, apperror.ErrUnauthenticated) {
		return apperror.ErrInvalidRecovery
	} else if err != nil {
		return err
	}
	hash, err := s.Passwords.Hash(ctx, newPassword)
	if err != nil {
		return err
	}
	return s.Store.ResetRecovery(ctx, userID, digest, hash)
}

func (s Service) TakeRecoveryIP(ctx context.Context, endpoint RecoveryEndpoint, ip netip.Addr) (bool, error) {
	if endpoint != RecoveryForgotEndpoint && endpoint != RecoveryResetEndpoint {
		return false, apperror.ErrInternal
	}
	if !ip.IsValid() {
		return false, apperror.ErrInvalidRequest
	}
	return s.Store.TakeRecoveryIP(ctx, endpoint, ip.Unmap())
}

func (s Service) CleanupRecovery(ctx context.Context) (int64, int64, error) {
	return s.Store.CleanupRecovery(ctx)
}
