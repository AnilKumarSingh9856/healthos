package security

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestPrincipalContext(t *testing.T) {
	ctx := context.Background()
	if _, ok := PrincipalFromContext(ctx); ok {
		t.Fatal("anonymous context has a principal")
	}
	p := Principal{UserID: uuid.New(), PublicID: "usr-7k9m4x2p8r6t3w5n", IdentityID: uuid.New(), SessionID: uuid.New()}
	derived := WithPrincipal(ctx, p)
	if got, ok := PrincipalFromContext(derived); !ok || got != p {
		t.Fatal("authenticated actor was not propagated")
	}
	if _, ok := PrincipalFromContext(ctx); ok {
		t.Fatal("parent context was modified")
	}
	if _, ok := PrincipalFromContext(WithPrincipal(ctx, Principal{})); ok {
		t.Fatal("incomplete actor accepted")
	}
}
