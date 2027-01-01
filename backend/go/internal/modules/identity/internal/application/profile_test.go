package application

import (
	"context"
	"errors"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type profileStoreStub struct {
	profile     domain.Profile
	changed     bool
	getErr      error
	updateErr   error
	getCalls    int
	updateCalls int
	userID      uuid.UUID
	name        *string
	version     int64
}

func (s *profileStoreStub) GetProfile(_ context.Context, id uuid.UUID) (domain.Profile, error) {
	s.getCalls++
	s.userID = id
	return s.profile, s.getErr
}

func (s *profileStoreStub) UpdateProfile(_ context.Context, id uuid.UUID, name *string, version int64) (domain.Profile, bool, error) {
	s.updateCalls++
	s.userID, s.name, s.version = id, name, version
	return s.profile, s.changed, s.updateErr
}

func TestProfileServiceUsesValidatedUserAndNormalizedName(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{profile: domain.Profile{Version: 2}, changed: true}
	service := ProfileService{Store: store}
	if _, err := service.GetOwn(t.Context(), id); err != nil || store.userID != id || store.getCalls != 1 {
		t.Fatalf("get profile: %v", err)
	}
	input := "  Cafe\u0301  "
	result, err := service.UpdateOwn(t.Context(), id, &input, 1)
	if err != nil || !result.Changed || store.userID != id || store.version != 1 ||
		store.name == nil || *store.name != "Café" {
		t.Fatalf("update profile: result=%+v name=%v err=%v", result, store.name, err)
	}
}

func TestProfileServiceRejectsInvalidActorAndDisplayNameBeforeStorage(t *testing.T) {
	store := &profileStoreStub{}
	service := ProfileService{Store: store}
	if _, err := service.GetOwn(t.Context(), uuid.Nil); !errors.Is(err, apperror.ErrUnauthenticated) {
		t.Fatalf("invalid actor: %v", err)
	}
	id := uuid.New()
	empty := " \u00a0 "
	if _, err := service.UpdateOwn(t.Context(), id, &empty, 1); !errors.Is(err, apperror.ErrInvalidRequest) {
		t.Fatalf("invalid name: %v", err)
	}
	if _, err := service.UpdateOwn(t.Context(), id, nil, 0); !errors.Is(err, apperror.ErrInvalidRequest) {
		t.Fatalf("invalid version: %v", err)
	}
	if store.getCalls != 0 || store.updateCalls != 0 {
		t.Fatal("invalid input reached storage")
	}
}

func TestProfileServicePropagatesNoOpConflictAndDependencyResults(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{profile: domain.Profile{Version: 4}, changed: false}
	service := ProfileService{Store: store}
	result, err := service.UpdateOwn(t.Context(), id, nil, 4)
	if err != nil || result.Changed || result.Profile.Version != 4 {
		t.Fatalf("no-op result: %+v %v", result, err)
	}
	store.updateErr = apperror.ErrConflict
	if _, err := service.UpdateOwn(t.Context(), id, nil, 3); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}
	store.updateErr = apperror.ErrDependencyUnavailable
	if _, err := service.UpdateOwn(t.Context(), id, nil, 4); !errors.Is(err, apperror.ErrDependencyUnavailable) {
		t.Fatalf("dependency error: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	store.getErr = ctx.Err()
	if _, err := service.GetOwn(ctx, id); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
