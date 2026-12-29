package apperror

import (
	"errors"
	"testing"
)

func TestWrappedErrorsKeepStableCodeAndCause(t *testing.T) {
	cause := errors.New("private database detail")
	err := Wrap(cause, CodeDependencyUnavailable)

	if !errors.Is(err, ErrDependencyUnavailable) || !errors.Is(err, cause) {
		t.Fatal("wrapped error must match its stable code and preserve its cause")
	}
	code, ok := CodeOf(err)
	if !ok || code != CodeDependencyUnavailable {
		t.Fatalf("CodeOf() = %q, %t", code, ok)
	}
	var typed *Error
	if !errors.As(err, &typed) || typed.Message() != CodeDependencyUnavailable.Message() {
		t.Fatal("errors.As must expose a safe typed application error")
	}
	if err.Error() == cause.Error() {
		t.Fatal("Error() must not expose the wrapped cause")
	}
}

func TestUnknownCodesBecomeInternalErrors(t *testing.T) {
	err := New("private_code")
	if err.Code() != CodeInternal {
		t.Fatalf("unknown code = %q", err.Code())
	}
}
