// Package request contains bounded HTTP request decoding helpers.
package request

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
)

// DecodeObject accepts exactly one JSON object and rejects unknown fields.
// An absent Content-Type is retained for existing clients; an explicit type must be JSON.
func DecodeObject(w http.ResponseWriter, r *http.Request, limit int64, out any) error {
	if contentType := r.Header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != "application/json" {
			return apperror.ErrInvalidRequest
		}
	}
	// net/http owns the incoming request body and closes it after the handler.
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return apperror.ErrPayloadTooLarge
		}
		return apperror.ErrInvalidRequest
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return apperror.ErrInvalidRequest
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return apperror.ErrInvalidRequest
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return apperror.ErrInvalidRequest
	}
	return nil
}
