package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

var ErrInvalidProviderSession = errors.New("invalid provider session binding")

// ProviderSessionDigest binds a provider session to the exact issuer and
// subject. Length prefixes avoid ambiguous concatenation. The digest is not
// an authentication credential and must only be derived from verified claims.
func ProviderSessionDigest(issuer, subject, sid string) ([32]byte, error) {
	if len(issuer) == 0 || len(issuer) > 8192 || len(subject) == 0 || len(subject) > 2048 || len(sid) == 0 || len(sid) > 512 {
		return [32]byte{}, ErrInvalidProviderSession
	}
	h := sha256.New()
	for _, part := range []string{issuer, subject, sid} {
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(len(part)))
		_, _ = h.Write(length[:])
		_, _ = h.Write([]byte(part))
	}
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	return digest, nil
}
