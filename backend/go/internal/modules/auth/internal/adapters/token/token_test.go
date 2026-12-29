package token

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestClaimsAndRotation(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	key := make([]byte, 32)
	rand.Read(key)
	old, err := New("a", map[string][]byte{"a": key})
	if err != nil {
		t.Fatal(err)
	}
	old.now = func() time.Time { return now }
	id := uuid.New()
	raw, err := old.Issue(id)
	if err != nil {
		t.Fatal(err)
	}
	next := make([]byte, 32)
	rand.Read(next)
	rotating, _ := New("b", map[string][]byte{"a": key, "b": next})
	retired, _ := New("b", map[string][]byte{"b": next})
	if got, err := rotating.Verify(raw); err != nil || got != id {
		t.Fatal("overlap")
	}
	if _, err := retired.Verify(raw); err == nil {
		t.Fatal("retired key")
	}
	fresh, _ := rotating.Issue(id)
	if _, err := retired.Verify(fresh); err != nil {
		t.Fatal("new key")
	}
	if _, err := New("a", map[string][]byte{"a": key[:16]}); err == nil {
		t.Fatal("short key")
	}
	for _, bad := range []string{"", raw + "x", "a.b.c", raw[:len(raw)-8] + "AAAAAAAA"} {
		if _, err := old.Verify(bad); err == nil {
			t.Fatal("malformed token")
		}
	}
	for _, field := range []string{"iss", "aud", "sub", "iat", "exp", "nbf", "missing iat", "missing exp", "wrong key", "HS384", "none"} {
		t.Run(field, func(t *testing.T) {
			c := jwt.MapClaims{"iss": issuer, "aud": audience, "sub": id.String(), "iat": now.Unix(), "exp": now.Add(Lifetime).Unix()}
			var method jwt.SigningMethod = jwt.SigningMethodHS256
			var signing any = key
			switch field {
			case "iat", "nbf":
				c[field] = now.Add(time.Minute).Unix()
			case "exp":
				c[field] = now.Add(time.Hour).Unix()
			case "missing iat", "missing exp":
				delete(c, field[8:])
			case "wrong key":
				signing = next
			case "HS384":
				method = jwt.SigningMethodHS384
			case "none":
				method = jwt.SigningMethodNone
				signing = jwt.UnsafeAllowNoneSignatureType
			default:
				c[field] = "invalid"
			}
			tok := jwt.NewWithClaims(method, c)
			tok.Header["kid"] = "a"
			bad, err := tok.SignedString(signing)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = old.Verify(bad); err == nil {
				t.Fatal("accepted invalid claims")
			}
		})
	}
	now = now.Add(Lifetime + skew)
	if _, err := old.Verify(raw); err == nil {
		t.Fatal("expired token")
	}
}

func TestDuplicateMaterial(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	if _, err := New("new", map[string][]byte{"new": key, "old": key}); err == nil {
		t.Fatal("same signing key")
	}
}
