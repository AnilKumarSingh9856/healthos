package actor

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestFromContextRequiresAuthenticatedActor(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("empty context produced an actor")
	}
	if _, ok := FromContext(WithAuthenticated(context.Background(), Actor{})); ok {
		t.Fatal("zero user ID produced an actor")
	}
	id := uuid.New()
	got, ok := FromContext(WithAuthenticated(context.Background(), Actor{UserID: id}))
	if !ok || got.UserID != id {
		t.Fatal("authenticated actor was not preserved")
	}
}
