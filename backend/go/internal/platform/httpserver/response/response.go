package response

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-playground/validator/v10"
)

type SuccessResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type ErrorResponse struct {
	Success   bool         `json:"success"`
	Message   string       `json:"message"`
	ErrorCode string       `json:"error_code"`
	Errors    []FieldError `json:"errors,omitempty"`
}

type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Pagination struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int   `json:"total_pages"`
}

type PageData struct {
	Items      any        `json:"items"`
	Pagination Pagination `json:"pagination"`
}

func WriteSuccess(w http.ResponseWriter, r *http.Request, status int, message string, data any) error {
	if status >= 300 && status != http.StatusNotModified || status < 200 {
		return fmt.Errorf("status %d requires a protocol-specific response", status)
	}
	if status == http.StatusNoContent || status == http.StatusResetContent || status == http.StatusNotModified {
		w.WriteHeader(status)
		return nil
	}
	return writeJSON(w, r, status, SuccessResponse{Success: true, Message: message, Data: data})
}

func WritePage(w http.ResponseWriter, r *http.Request, status int, message string, items any, pagination Pagination) error {
	return WriteSuccess(w, r, status, message, PageData{Items: items, Pagination: pagination})
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) error {
	if err == nil {
		err = apperror.ErrInternal
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, apperror.ErrCanceled) {
		return nil
	}
	code, status := errorCode(err)
	body := ErrorResponse{
		Success:   false,
		Message:   code.Message(),
		ErrorCode: string(code),
	}
	if code == apperror.CodeInternal {
		body.Message = apperror.CodeInternal.Message()
	}
	return writeJSON(w, r, status, body)
}

func WriteValidationError(w http.ResponseWriter, r *http.Request, err error) error {
	var validationErrors validator.ValidationErrors
	if !errors.As(err, &validationErrors) {
		return WriteError(w, r, apperror.ErrInvalidRequest)
	}
	fields := make([]FieldError, 0, len(validationErrors))
	for _, field := range validationErrors {
		code, message := validationMessage(field)
		fields = append(fields, FieldError{Field: jsonFieldName(field.Field()), Code: code, Message: message})
	}
	body := ErrorResponse{
		Success:   false,
		Message:   apperror.CodeInvalidRequest.Message(),
		ErrorCode: string(apperror.CodeInvalidRequest),
		Errors:    fields,
	}
	return writeJSON(w, r, http.StatusBadRequest, body)
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, value any) error {
	payload, err := json.Marshal(value)
	var encodeErr error
	if err != nil {
		encodeErr = fmt.Errorf("encode response: %w", err)
		status = http.StatusInternalServerError
		payload, _ = json.Marshal(ErrorResponse{Success: false, Message: apperror.CodeInternal.Message(), ErrorCode: string(apperror.CodeInternal)})
	}
	payload = append(payload, '\n')
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return encodeErr
	}
	_, err = w.Write(payload)
	return errors.Join(encodeErr, err)
}

func errorCode(err error) (apperror.Code, int) {
	switch {
	case errors.Is(err, apperror.ErrInvalidRecovery):
		return apperror.CodeInvalidRecovery, http.StatusBadRequest
	case errors.Is(err, apperror.ErrInvalidVerification):
		return apperror.CodeInvalidVerification, http.StatusBadRequest
	case errors.Is(err, apperror.ErrInvalidRequest):
		return apperror.CodeInvalidRequest, http.StatusBadRequest
	case errors.Is(err, apperror.ErrUnauthenticated):
		return apperror.CodeUnauthenticated, http.StatusUnauthorized
	case errors.Is(err, apperror.ErrForbidden):
		return apperror.CodeForbidden, http.StatusForbidden
	case errors.Is(err, apperror.ErrNotFound):
		return apperror.CodeNotFound, http.StatusNotFound
	case errors.Is(err, apperror.ErrMethodNotAllowed):
		return apperror.CodeMethodNotAllowed, http.StatusMethodNotAllowed
	case errors.Is(err, apperror.ErrConflict):
		return apperror.CodeConflict, http.StatusConflict
	case errors.Is(err, apperror.ErrRateLimited):
		return apperror.CodeRateLimited, http.StatusTooManyRequests
	case errors.Is(err, apperror.ErrPayloadTooLarge):
		return apperror.CodePayloadTooLarge, http.StatusRequestEntityTooLarge
	case errors.Is(err, apperror.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return apperror.CodeTimeout, http.StatusGatewayTimeout
	case errors.Is(err, apperror.ErrDependencyUnavailable):
		return apperror.CodeDependencyUnavailable, http.StatusServiceUnavailable
	default:
		return apperror.CodeInternal, http.StatusInternalServerError
	}
}

func validationMessage(field validator.FieldError) (string, string) {
	switch field.Tag() {
	case "required":
		return "required", "This field is required."
	case "max":
		return "max", fmt.Sprintf("Must be at most %s characters.", field.Param())
	case "min":
		return "min", fmt.Sprintf("Must be at least %s characters.", field.Param())
	case "email":
		return "email", "Must be a valid email address."
	case "uuid":
		return "uuid", "Must be a valid identifier."
	default:
		return "invalid", "This field is invalid."
	}
}

func jsonFieldName(field string) string {
	var name strings.Builder
	for i, r := range field {
		if i > 0 && r >= 'A' && r <= 'Z' {
			name.WriteByte('_')
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		name.WriteRune(r)
	}
	return name.String()
}
