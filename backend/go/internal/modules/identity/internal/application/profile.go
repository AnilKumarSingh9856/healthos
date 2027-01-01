package application

import (
	"context"
	"errors"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type ProfileStore interface {
	GetProfile(context.Context, uuid.UUID) (domain.Profile, error)
	UpdateProfile(context.Context, uuid.UUID, *string, int64) (domain.Profile, bool, error)
}

type ProfileService struct {
	Store ProfileStore
}

type ProfileUpdate struct {
	Profile domain.Profile
	Changed bool
}

func (s ProfileService) GetOwn(ctx context.Context, userID uuid.UUID) (domain.Profile, error) {
	if !domain.ValidUserID(userID) {
		return domain.Profile{}, apperror.ErrUnauthenticated
	}
	return s.Store.GetProfile(ctx, userID)
}

func (s ProfileService) UpdateOwn(ctx context.Context, userID uuid.UUID, displayName *string, version int64) (ProfileUpdate, error) {
	if !domain.ValidUserID(userID) {
		return ProfileUpdate{}, apperror.ErrUnauthenticated
	}
	if version <= 0 {
		return ProfileUpdate{}, apperror.ErrInvalidRequest
	}
	normalized, err := domain.NormalizeDisplayName(displayName)
	if errors.Is(err, domain.ErrInvalidDisplayName) {
		return ProfileUpdate{}, apperror.ErrInvalidRequest
	}
	if err != nil {
		return ProfileUpdate{}, apperror.ErrInternal
	}
	profile, changed, err := s.Store.UpdateProfile(ctx, userID, normalized, version)
	if err != nil {
		return ProfileUpdate{}, err
	}
	return ProfileUpdate{Profile: profile, Changed: changed}, nil
}
