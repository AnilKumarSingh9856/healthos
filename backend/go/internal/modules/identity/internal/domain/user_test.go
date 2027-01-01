package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/identifier"
	"github.com/google/uuid"
)

func TestNewUser(t *testing.T) {
	publicID, err := identifier.NewPublicID(identifier.UserPrefix)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	user, err := NewUser(publicID, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidUserID(user.ID) || user.ID.Version() != 7 || user.PublicID != publicID || user.Status != AccountActive ||
		user.DisplayName != nil || user.ProfileVersion != 1 || user.CreatedAt != now.UTC() || user.UpdatedAt != user.CreatedAt {
		t.Fatal("invalid initial user")
	}
	if _, err := NewUser("invalid", now); !errors.Is(err, ErrInvalidIdentity) {
		t.Fatal("accepted invalid public ID")
	}
	if !ValidUserID(uuid.New()) || ValidUserID(uuid.Nil) {
		t.Fatal("invalid legacy ID handling")
	}
}
