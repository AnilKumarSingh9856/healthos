package validation

import (
	"errors"
	"testing"

	"github.com/go-playground/validator/v10"
)

func TestStructValidationUsesJSONFieldNames(t *testing.T) {
	type request struct {
		DisplayName string `json:"display_name" validate:"required"`
	}
	err := New().Struct(request{})
	var failures validator.ValidationErrors
	if !errors.As(err, &failures) || len(failures) != 1 || failures[0].Field() != "display_name" {
		t.Fatalf("validation did not retain the JSON field name: %v", err)
	}
}
