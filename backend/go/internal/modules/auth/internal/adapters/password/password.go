package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"golang.org/x/crypto/argon2"
)

// Accept only the deployed PHC profile. Stored parameters cannot increase work.
const profile = "$argon2id$v=19$m=65536,t=3,p=1$"
const MaxBytes = 1024

type Hasher struct {
	slots chan struct{}
	dummy string
}

func New() (*Hasher, error) {
	h := &Hasher{slots: make(chan struct{}, 2)}
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	dummy, err := encode(string(seed))
	if err != nil {
		return nil, err
	}
	h.dummy = dummy
	return h, nil
}

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
}

func encode(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	b := base64.RawStdEncoding
	return profile + b.EncodeToString(salt) + "$" + b.EncodeToString(derive(password, salt)), nil
}

func (h *Hasher) acquire(ctx context.Context, p string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(p) == 0 || len(p) > MaxBytes {
		return apperror.ErrInvalidRequest
	}
	select {
	case h.slots <- struct{}{}:
		return nil
	default:
		return apperror.ErrRateLimited
	}
}

func (h *Hasher) Hash(ctx context.Context, p string) (string, error) {
	if err := h.acquire(ctx, p); err != nil {
		return "", err
	}
	defer func() { <-h.slots }()
	hash, err := encode(p)
	if err != nil {
		return "", apperror.Wrap(err, apperror.CodeInternal)
	}
	return hash, ctx.Err()
}

func (h *Hasher) Verify(ctx context.Context, p, stored string) error {
	if err := h.acquire(ctx, p); err != nil {
		return err
	}
	defer func() { <-h.slots }()
	salt, digest, valid := parse(stored)
	if !valid {
		salt, digest, _ = parse(h.dummy)
	}
	match := subtle.ConstantTimeCompare(derive(p, salt), digest)
	if err := ctx.Err(); err != nil {
		return err
	}
	if !valid && stored != "" {
		return apperror.Wrap(ErrIntegrity, apperror.CodeUnauthenticated)
	}
	if !valid || match != 1 {
		return apperror.ErrUnauthenticated
	}
	return nil
}

var ErrIntegrity = errors.New("credential integrity failure")

func parse(stored string) ([]byte, []byte, bool) {
	tail, ok := strings.CutPrefix(stored, profile)
	salt, hash, sep := strings.Cut(tail, "$")
	if !ok || !sep || len(salt) != 22 || len(hash) != 43 {
		return nil, nil, false
	}
	b := base64.RawStdEncoding.Strict()
	s, e1 := b.DecodeString(salt)
	d, e2 := b.DecodeString(hash)
	if e1 != nil || e2 != nil || len(s) != 16 || len(d) != 32 {
		return nil, nil, false
	}
	return s, d, true
}
