package transport

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/httpserver/response"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/actor"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

const profilePath = "/api/v1/me/profile"

type ProfileHandler struct {
	Logger   *slog.Logger
	Service  application.ProfileService
	Validate *validator.Validate
}

type profileResponse struct {
	DisplayName *string `json:"display_name"`
	Version     int64   `json:"version"`
}

type profileVersion struct {
	Version int64 `validate:"gt=0"`
}

func (h *ProfileHandler) Routes(protect func(http.Handler) http.Handler) httpserver.RouteRegistrar {
	return func(r chi.Router) {
		r.With(protect).Get(profilePath, h.get)
		r.With(protect).Patch(profilePath, h.patch)
	}
}

func (h *ProfileHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := requestActor(r)
	if !ok {
		h.writeError(w, r, "identity.profile.get", apperror.ErrUnauthenticated)
		return
	}
	profile, err := h.Service.GetOwn(r.Context(), id)
	if err != nil {
		h.writeError(w, r, "identity.profile.get", err)
		return
	}
	h.audit(r, "identity.profile.get", "success")
	_ = response.WriteSuccess(w, r, http.StatusOK, "Profile retrieved successfully.", profileResponse{
		DisplayName: profile.DisplayName,
		Version:     profile.Version,
	})
}

func (h *ProfileHandler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := requestActor(r)
	if !ok {
		h.writeError(w, r, "identity.profile.patch", apperror.ErrUnauthenticated)
		return
	}
	name, version, err := h.readPatch(w, r)
	if err != nil {
		h.writeError(w, r, "identity.profile.patch", err)
		return
	}
	result, err := h.Service.UpdateOwn(r.Context(), id, name, version)
	if err != nil {
		h.writeError(w, r, "identity.profile.patch", err)
		return
	}
	outcome := "updated"
	if !result.Changed {
		outcome = "no_change"
	}
	h.audit(r, "identity.profile.patch", outcome)
	_ = response.WriteSuccess(w, r, http.StatusOK, "Profile updated successfully.", profileResponse{
		DisplayName: result.Profile.DisplayName,
		Version:     result.Profile.Version,
	})
}

func requestActor(r *http.Request) (uuid.UUID, bool) {
	authenticated, ok := actor.FromContext(r.Context())
	if !ok || !domain.ValidUserID(authenticated.UserID) {
		return uuid.Nil, false
	}
	return authenticated.UserID, true
}

func (h *ProfileHandler) readPatch(w http.ResponseWriter, r *http.Request) (*string, int64, error) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		return nil, 0, apperror.ErrInvalidRequest
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, 0, apperror.ErrPayloadTooLarge
	}
	if r.Context().Err() != nil {
		return nil, 0, r.Context().Err()
	}
	if err != nil || !utf8.Valid(raw) || !validUnicodeEscapes(raw) {
		return nil, 0, apperror.ErrInvalidRequest
	}
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 2 {
		return nil, 0, apperror.ErrInvalidRequest
	}
	nameValue, hasName := fields["display_name"]
	versionValue, hasVersion := fields["version"]
	if !hasName || !hasVersion {
		return nil, 0, apperror.ErrInvalidRequest
	}
	var name *string
	if nameValue.Kind() != jsontext.KindNull {
		if nameValue.Kind() != jsontext.KindString {
			return nil, 0, apperror.ErrInvalidRequest
		}
		var decoded string
		if err := json.Unmarshal(nameValue, &decoded); err != nil {
			return nil, 0, apperror.ErrInvalidRequest
		}
		name = &decoded
	}
	if versionValue.Kind() != jsontext.KindNumber {
		return nil, 0, apperror.ErrInvalidRequest
	}
	version, err := strconv.ParseInt(string(bytes.TrimSpace(versionValue)), 10, 64)
	if err != nil || h.Validate.Struct(profileVersion{Version: version}) != nil {
		return nil, 0, apperror.ErrInvalidRequest
	}
	return name, version, nil
}

func validUnicodeEscapes(raw []byte) bool {
	for i := 0; i < len(raw); {
		if raw[i] != '"' {
			i++
			continue
		}
		i++
		for i < len(raw) && raw[i] != '"' {
			if raw[i] != '\\' {
				i++
				continue
			}
			i++
			if i >= len(raw) {
				return false
			}
			if raw[i] != 'u' {
				i++
				continue
			}
			if i+5 > len(raw) {
				return false
			}
			unit, ok := unicodeUnit(raw[i+1 : i+5])
			if !ok {
				return false
			}
			i += 5
			switch {
			case unit >= 0xd800 && unit <= 0xdbff:
				if i+6 > len(raw) || raw[i] != '\\' || raw[i+1] != 'u' {
					return false
				}
				low, valid := unicodeUnit(raw[i+2 : i+6])
				if !valid || low < 0xdc00 || low > 0xdfff {
					return false
				}
				i += 6
			case unit >= 0xdc00 && unit <= 0xdfff:
				return false
			}
		}
		if i >= len(raw) {
			return false
		}
		i++
	}
	return true
}

func unicodeUnit(value []byte) (uint16, bool) {
	if len(value) != 4 {
		return 0, false
	}
	var result uint16
	for _, digit := range value {
		result <<= 4
		switch {
		case digit >= '0' && digit <= '9':
			result |= uint16(digit - '0')
		case digit >= 'a' && digit <= 'f':
			result |= uint16(digit-'a') + 10
		case digit >= 'A' && digit <= 'F':
			result |= uint16(digit-'A') + 10
		default:
			return 0, false
		}
	}
	return result, true
}

func (h *ProfileHandler) writeError(w http.ResponseWriter, r *http.Request, event string, err error) {
	outcome := "failure"
	switch {
	case errors.Is(err, apperror.ErrUnauthenticated):
		outcome = "denied"
		w.Header().Set("WWW-Authenticate", "Bearer")
	case errors.Is(err, apperror.ErrConflict):
		outcome = "conflict"
	case errors.Is(err, apperror.ErrInvalidRequest), errors.Is(err, apperror.ErrPayloadTooLarge):
		outcome = "invalid_request"
	case errors.Is(err, apperror.ErrDependencyUnavailable):
		outcome = "dependency_failure"
	case errors.Is(err, apperror.ErrInternal):
		outcome = "internal_failure"
	case errors.Is(err, context.DeadlineExceeded):
		outcome = "timeout"
	case errors.Is(err, context.Canceled):
		outcome = "canceled"
	}
	h.audit(r, event, outcome)
	_ = response.WriteError(w, r, err)
}

func (h *ProfileHandler) audit(r *http.Request, event, outcome string) {
	h.Logger.InfoContext(r.Context(), event,
		"request_id", httpserver.RequestID(r.Context()),
		"outcome", outcome)
}
