package actor

import (
	"context"

	"github.com/google/uuid"
)

type Actor struct {
	UserID uuid.UUID
}

type contextKey struct{}

func WithAuthenticated(ctx context.Context, authenticated Actor) context.Context {
	return context.WithValue(ctx, contextKey{}, authenticated)
}

func FromContext(ctx context.Context) (Actor, bool) {
	authenticated, ok := ctx.Value(contextKey{}).(Actor)
	if !ok || authenticated.UserID == uuid.Nil {
		return Actor{}, false
	}
	return authenticated, true
}
