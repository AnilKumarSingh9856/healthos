package logging

import (
	"errors"
	"io"
	"strings"

	"github.com/rs/zerolog"
)

// New constructs a JSON operational logger with stable service metadata.
func New(output io.Writer, level, service string) (zerolog.Logger, error) {
	parsed, err := zerolog.ParseLevel(strings.ToLower(strings.TrimSpace(level)))
	if err != nil || parsed == zerolog.NoLevel || service == "" {
		return zerolog.Logger{}, errors.New("invalid logger configuration")
	}
	return zerolog.New(output).Level(parsed).With().Timestamp().Str("service", service).Logger(), nil
}
