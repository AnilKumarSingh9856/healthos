// Package mailbox captures synthetic development mail in a private local directory.
package mailbox

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrDelivery = errors.New("local delivery unavailable")

type Local struct{ Directory string }

func (m Local) Send(ctx context.Context, id uuid.UUID, email, secret string) error {
	return m.send(ctx, id, email, "", "/verify-email", secret)
}

func (m Local) SendRecovery(ctx context.Context, id uuid.UUID, email, secret string) error {
	return m.send(ctx, id, email, "Password recovery", "/reset-password", secret)
}

func (m Local) send(ctx context.Context, id uuid.UUID, email, purpose, page, secret string) error {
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
	if os.Rename(f.Name(), filepath.Join(m.Directory, id.String()+".txt")) != nil {
		return ErrDelivery
	}
	return nil
}

func Cleanup(ctx context.Context, directory string, verificationTTL, recoveryTTL time.Duration, limit int) (int, error) {
	if limit < 1 || verificationTTL <= 0 || recoveryTTL <= 0 {
		return 0, errors.New("invalid mailbox cleanup policy")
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
		pending := strings.HasPrefix(entry.Name(), ".pending-")
		if removed >= limit || (!pending && !strings.HasSuffix(entry.Name(), ".txt")) || !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return removed, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if pending {
			ttl := verificationTTL
			if recoveryTTL > ttl {
				ttl = recoveryTTL
			}
			if info.ModTime().Before(now.Add(-ttl)) {
				if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
					return removed, err
				}
				removed++
			}
			continue
		}
		f, err := os.Open(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return removed, err
		}
		reader := bufio.NewReader(io.LimitReader(f, 512))
		_, _ = reader.ReadString('\n')
		purpose, _ := reader.ReadString('\n')
		closeErr := f.Close()
		if closeErr != nil {
			return removed, closeErr
		}
		var ttl time.Duration
		switch {
		case strings.TrimSpace(purpose) == "Purpose: Email verification",
			strings.HasPrefix(purpose, "http://127.0.0.1:18080/verify-email#"):
			ttl = verificationTTL
		case strings.TrimSpace(purpose) == "Purpose: Password recovery":
			ttl = recoveryTTL
		default:
			continue
		}
		if !info.ModTime().Before(now.Add(-ttl)) {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
		removed++
	}
	return removed, nil
}
