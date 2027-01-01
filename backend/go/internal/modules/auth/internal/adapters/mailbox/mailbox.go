// Package mailbox captures synthetic development mail in a private local directory.
package mailbox

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrDelivery = errors.New("local delivery unavailable")

type Local struct{ Directory string }

func (m Local) Send(ctx context.Context, id uuid.UUID, email, secret string, expires time.Time) error {
	return m.send(ctx, id, email, "", "/verify-email", secret, expires)
}

func (m Local) SendRecovery(ctx context.Context, id uuid.UUID, email, secret string, expires time.Time) error {
	return m.send(ctx, id, email, "Password recovery", "/reset-password", secret, expires)
}

func (m Local) send(ctx context.Context, id uuid.UUID, email, purpose, page, secret string, expires time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.CreateTemp(m.Directory, ".pending-")
	if err != nil {
		return ErrDelivery
	}
	defer func() { _ = os.Remove(f.Name()) }()
	message := "To: " + email + "\n"
	if purpose != "" {
		message += "Purpose: " + purpose + "\n"
	}
	message += "http://127.0.0.1:18080" + page + "#" + secret + "\n"
	written, writeErr := f.WriteString(message)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil || written != len(message) {
		return ErrDelivery
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if os.Rename(f.Name(), filepath.Join(m.Directory, messageName(id, expires))) != nil {
		return ErrDelivery
	}
	return nil
}

// Keep the message body unchanged. The checksum detects accidental filename
// corruption, not malicious modification by the private directory owner.
func messageName(id uuid.UUID, expires time.Time) string {
	stem := fmt.Sprintf("%s.%d", id, expires.UnixMicro())
	return fmt.Sprintf("%s.%08x.txt", stem, crc32.ChecksumIEEE([]byte(stem)))
}

func expired(name string, now time.Time) bool {
	parts := strings.Split(name, ".")
	if len(parts) != 4 || parts[3] != "txt" {
		return false
	}
	id, err := uuid.Parse(parts[0])
	if err != nil || id.Version() != 4 || id.Variant() != uuid.RFC4122 {
		return false
	}
	micros, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || micros <= 0 {
		return false
	}
	expires := time.UnixMicro(micros)
	return name == messageName(id, expires) && !now.Before(expires)
}

func Cleanup(ctx context.Context, directory string, limit int) (int, error) {
	if limit < 1 {
		return 0, errors.New("invalid mailbox cleanup policy")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	removed := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		name := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}
		if suffix, pending := strings.CutPrefix(name, ".pending-"); pending {
			// Only CreateTemp's decimal suffix. Unpublished files have no challenge metadata.
			if _, err := strconv.ParseUint(suffix, 10, 32); err != nil {
				continue
			}
			info, err := entry.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return removed, err
			}
			if !info.Mode().IsRegular() || !info.ModTime().Before(now.Add(-time.Hour)) {
				continue
			}
		} else if !expired(name, now) {
			continue
		}
		err := os.Remove(filepath.Join(directory, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return removed, err
		}
		removed++
		if removed == limit {
			break
		}
	}
	return removed, nil
}
