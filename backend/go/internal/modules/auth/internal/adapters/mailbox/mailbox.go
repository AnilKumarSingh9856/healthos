// Package mailbox captures synthetic development mail in a private local directory.
package mailbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

var ErrDelivery = errors.New("local delivery unavailable")

type Local struct{ Directory string }

func (m Local) Send(ctx context.Context, id uuid.UUID, email, secret string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.CreateTemp(m.Directory, ".pending-")
	if err != nil {
		return ErrDelivery
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, writeErr := f.WriteString("To: " + email + "\nhttp://127.0.0.1:18080/verify-email#" + secret + "\n")
	if f.Close() != nil || writeErr != nil {
		return ErrDelivery
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if os.Rename(f.Name(), filepath.Join(m.Directory, id.String()+".txt")) != nil {
		return ErrDelivery
	}
	return nil
}
