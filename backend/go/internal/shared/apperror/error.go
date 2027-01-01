package apperror

import (
	"errors"
)

type Code string

const (
	CodeInvalidRequest        Code = "invalid_request"
	CodeInvalidVerification   Code = "invalid_verification"
	CodeInvalidRecovery       Code = "invalid_recovery"
	CodeUnauthenticated       Code = "unauthenticated"
	CodeForbidden             Code = "forbidden"
	CodeNotFound              Code = "not_found"
	CodeMethodNotAllowed      Code = "method_not_allowed"
	CodeConflict              Code = "conflict"
	CodePayloadTooLarge       Code = "payload_too_large"
	CodeRateLimited           Code = "rate_limited"
	CodeDependencyUnavailable Code = "dependency_unavailable"
	CodeTimeout               Code = "request_timeout"
	CodeCanceled              Code = "request_canceled"
	CodeInternal              Code = "internal_error"
)

type Error struct {
	code  Code
	cause error
}

func New(code Code) *Error {
	if !knownCode(code) {
		code = CodeInternal
	}
	return &Error{code: code}
}

func Wrap(cause error, code Code) error {
	if cause == nil {
		return nil
	}
	if !knownCode(code) {
		code = CodeInternal
	}
	return &Error{code: code, cause: cause}
}

func (e *Error) Error() string {
	if e == nil {
		return CodeInternal.Message()
	}
	return e.Message()
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && other != nil && e != nil && e.code == other.code
}

func (e *Error) Code() Code {
	if e == nil {
		return CodeInternal
	}
	return e.code
}

func (e *Error) Message() string {
	if e == nil {
		return CodeInternal.Message()
	}
	return e.code.Message()
}

func (c Code) Message() string {
	switch c {
	case CodeInvalidVerification:
		return "The verification request is invalid or expired."
	case CodeInvalidRecovery:
		return "The recovery request is invalid or unavailable."
	case CodeInvalidRequest:
		return "The request is invalid."
	case CodeUnauthenticated:
		return "Authentication is required."
	case CodeForbidden:
		return "The request is not permitted."
	case CodeNotFound:
		return "The requested resource was not found."
	case CodeMethodNotAllowed:
		return "This HTTP method is not allowed for this resource."
	case CodeConflict:
		return "The request conflicts with the current resource state."
	case CodeRateLimited:
		return "Too many requests. Please try again later."
	case CodePayloadTooLarge:
		return "The request body is too large."
	case CodeDependencyUnavailable:
		return "A required service is temporarily unavailable."
	case CodeTimeout:
		return "The request timed out."
	case CodeCanceled:
		return "The request was canceled."
	default:
		return "An unexpected error occurred."
	}
}

func CodeOf(err error) (Code, bool) {
	var appErr *Error
	if !errors.As(err, &appErr) || appErr == nil {
		return "", false
	}
	return appErr.Code(), true
}

func knownCode(code Code) bool {
	switch code {
	case CodeInvalidRequest, CodeInvalidVerification, CodeInvalidRecovery, CodeUnauthenticated, CodeForbidden, CodeNotFound,
		CodeMethodNotAllowed, CodeConflict, CodePayloadTooLarge, CodeRateLimited, CodeDependencyUnavailable, CodeTimeout,
		CodeCanceled, CodeInternal:
		return true
	default:
		return false
	}
}

var (
	ErrInvalidRequest        = New(CodeInvalidRequest)
	ErrInvalidVerification   = New(CodeInvalidVerification)
	ErrInvalidRecovery       = New(CodeInvalidRecovery)
	ErrUnauthenticated       = New(CodeUnauthenticated)
	ErrForbidden             = New(CodeForbidden)
	ErrNotFound              = New(CodeNotFound)
	ErrMethodNotAllowed      = New(CodeMethodNotAllowed)
	ErrConflict              = New(CodeConflict)
	ErrPayloadTooLarge       = New(CodePayloadTooLarge)
	ErrRateLimited           = New(CodeRateLimited)
	ErrDependencyUnavailable = New(CodeDependencyUnavailable)
	ErrTimeout               = New(CodeTimeout)
	ErrCanceled              = New(CodeCanceled)
	ErrInternal              = New(CodeInternal)
)
