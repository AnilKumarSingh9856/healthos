package token

import (
	"bytes"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	Lifetime = 15 * time.Minute
	issuer   = "healthos-api"
	audience = "healthos-client"
	skew     = 30 * time.Second
)

type Signer struct {
	active string
	keys   map[string][]byte
	now    func() time.Time
}

type Claims struct {
	CredentialVersion int64 `json:"credential_version"`
	jwt.RegisteredClaims
}

func New(active string, keys map[string][]byte) (*Signer, error) {
	if active == "" || len(keys[active]) != 32 || len(keys) > 2 {
		return nil, apperror.ErrInternal
	}
	for id, key := range keys {
		if id == "" || len(key) != 32 || (id != active && bytes.Equal(key, keys[active])) {
			return nil, apperror.ErrInternal
		}
	}
	return &Signer{active, keys, time.Now}, nil
}

func (s *Signer) Issue(id uuid.UUID, credentialVersion int64) (string, error) {
	if !identity.ValidUserID(id) || credentialVersion <= 0 {
		return "", apperror.ErrUnauthenticated
	}
	now := s.now()
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		CredentialVersion: credentialVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: id.String(),
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(Lifetime)),
		},
	})
	t.Header["kid"] = s.active
	raw, err := t.SignedString(s.keys[s.active])
	return raw, apperror.Wrap(err, apperror.CodeInternal)
}

func (s *Signer) Verify(raw string) (uuid.UUID, int64, error) {
	deny := apperror.ErrUnauthenticated
	if len(raw) > 2048 {
		return uuid.Nil, 0, deny
	}
	c := new(Claims)
	t, err := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		key, ok := s.keys[kid]
		if !ok || t.Method != jwt.SigningMethodHS256 {
			return nil, deny
		}
		return key, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(s.now), jwt.WithLeeway(skew), jwt.WithStrictDecoding())
	if err != nil || !t.Valid || c.IssuedAt == nil || len(c.Audience) != 1 {
		return uuid.Nil, 0, deny
	}
	ttl := c.ExpiresAt.Sub(c.IssuedAt.Time)
	id, err := uuid.Parse(c.Subject)
	if err != nil || id.String() != c.Subject || !identity.ValidUserID(id) ||
		c.CredentialVersion <= 0 || ttl <= 0 || ttl > Lifetime {
		return uuid.Nil, 0, deny
	}
	return id, c.CredentialVersion, nil
}
