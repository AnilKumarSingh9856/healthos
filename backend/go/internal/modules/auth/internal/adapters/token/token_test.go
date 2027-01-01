package token

import (
	"crypto/rand"
	"encoding/json"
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
	raw, err := old.Issue(id, 4)
	if err != nil {
		t.Fatal(err)
	}
	gotID, gotVersion, err := old.Verify(raw)
	if err != nil || gotID != id || gotVersion != 4 {
		t.Fatal("credential version claim")
	}
	next := make([]byte, 32)
	rand.Read(next)
	rotating, _ := New("b", map[string][]byte{"a": key, "b": next})
	retired, _ := New("b", map[string][]byte{"b": next})
	if got, version, err := rotating.Verify(raw); err != nil || got != id || version != 4 {
		t.Fatal("overlap")
	}
	if _, _, err := retired.Verify(raw); err == nil {
		t.Fatal("retired key")
	}
	fresh, _ := rotating.Issue(id, 4)
	if _, _, err := retired.Verify(fresh); err != nil {
		t.Fatal("new key")
	}
	if _, err := New("a", map[string][]byte{"a": key[:16]}); err == nil {
		t.Fatal("short key")
	}
	for _, bad := range []string{"", raw + "x", "a.b.c", raw[:len(raw)-8] + "AAAAAAAA"} {
		if _, _, err := old.Verify(bad); err == nil {
			t.Fatal("malformed token")
		}
	}
	for _, field := range []string{"iss", "aud", "sub", "iat", "exp", "nbf", "missing iat", "missing exp", "wrong key", "HS384", "none"} {
		t.Run(field, func(t *testing.T) {
			c := jwt.MapClaims{"credential_version": 1, "iss": issuer, "aud": audience, "sub": id.String(), "iat": now.Unix(), "exp": now.Add(Lifetime).Unix()}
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
			if _, _, err = old.Verify(bad); err == nil {
				t.Fatal("accepted invalid claims")
			}
		})
	}
	now = now.Add(Lifetime + skew)
	if _, _, err := old.Verify(raw); err == nil {
		t.Fatal("expired token")
	}
}

func TestCredentialVersionClaimRequiresPositiveInt64(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	key := make([]byte, 32)
	signer, err := New("test", map[string][]byte{"test": key})
	if err != nil {
		t.Fatal(err)
	}
	signer.now = func() time.Time { return now }
	id := uuid.New()
	tests := []struct {
		name    string
		include bool
		value   any
	}{
		{name: "missing"},
		{name: "null", include: true, value: nil},
		{name: "string", include: true, value: "1"},
		{name: "zero", include: true, value: json.Number("0")},
		{name: "negative", include: true, value: json.Number("-1")},
		{name: "fractional", include: true, value: json.Number("1.5")},
		{name: "exponent", include: true, value: json.Number("1e0")},
		{name: "overflow", include: true, value: json.Number("9223372036854775808")},
		{name: "underflow", include: true, value: json.Number("-9223372036854775809")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.MapClaims{
				"iss": issuer, "aud": audience, "sub": id.String(),
				"iat": now.Unix(), "exp": now.Add(Lifetime).Unix(),
			}
			if tt.include {
				claims["credential_version"] = tt.value
			}
			tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
			tok.Header["kid"] = "test"
			raw, err := tok.SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := signer.Verify(raw); err == nil {
				t.Fatal("accepted invalid credential version")
			}
		})
	}
	if _, err := signer.Issue(id, 0); err == nil {
		t.Fatal("issued zero credential version")
	}
	if _, err := signer.Issue(id, -1); err == nil {
		t.Fatal("issued negative credential version")
	}
}

func TestDuplicateMaterial(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)
	if _, err := New("new", map[string][]byte{"new": key, "old": key}); err == nil {
		t.Fatal("same signing key")
	}
}
