package application

import (
	"context"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/google/uuid"
)

func (s *Service) Contacts(ctx context.Context, userID uuid.UUID) ([]domain.UserContact, error) {
	if !domain.ValidUserID(userID) {
		return nil, ErrUnauthenticated
	}
	items, err := s.identities.Contacts(ctx, userID)
	if err != nil {
		return nil, operationError("list_contacts", err)
	}
	return items, nil
}
