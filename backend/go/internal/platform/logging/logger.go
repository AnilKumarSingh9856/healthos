package logging

import (
	"errors"
	"io"
	"log/slog"
	"strings"
)

// New retains the existing JSON field names and severity thresholds.
func New(output io.Writer, level, service string) (*slog.Logger, error) {
	levels := map[string]slog.Level{"trace": -8, "debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError, "fatal": 12}
	threshold, ok := levels[strings.ToLower(strings.TrimSpace(level))]
	if !ok || service == "" {
		return nil, errors.New("invalid logger configuration")
	}
	opts := slog.HandlerOptions{Level: threshold, ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.MessageKey:
			a.Key = "message"
		case slog.LevelKey:
			return slog.String(a.Key, strings.ToLower(a.Value.String()))
		}
		return a
	}}
	return slog.New(slog.NewJSONHandler(output, &opts)).With("service", service), nil
}
