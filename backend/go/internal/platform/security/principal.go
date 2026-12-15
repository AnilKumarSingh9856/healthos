// Package security contains narrow authentication and security primitives.
package security

import (
	"context"

	"github.com/google/uuid"
)

// Principal identifies a verified application actor. It does not authorize
// access to any tenant or business resource and contains no credential material or profile/contact attributes.
type Principal struct {
	UserID     uuid.UUID
	PublicID   string
	IdentityID uuid.UUID
	SessionID  uuid.UUID
}

type principalKey struct{}

// WithPrincipal is for trusted authentication middleware after session validation.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

// PrincipalFromContext returns only a complete authenticated actor.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok && p.UserID != uuid.Nil && p.IdentityID != uuid.Nil && p.SessionID != uuid.Nil && p.PublicID != ""
}
