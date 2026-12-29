package identifier

import (
	"crypto/rand"
	"io"

	"github.com/google/uuid"
)

// NewUUID returns a cryptographically random RFC 4122 version 4 UUID.
func NewUUID() (uuid.UUID, error) { return NewUUIDFrom(rand.Reader) }

// NewUUIDFrom allows callers and tests to verify random-source error handling.
func NewUUIDFrom(source io.Reader) (uuid.UUID, error) { return uuid.NewRandomFromReader(source) }

// NewUUIDv7 returns a time-ordered UUID. Its timestamp is observable.
func NewUUIDv7() (uuid.UUID, error) { return uuid.NewV7() }
