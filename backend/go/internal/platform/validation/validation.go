package validation

import "github.com/go-playground/validator/v10"

var instance = validator.New(validator.WithRequiredStructEnabled())

// Struct validates boundary configuration and request structs. Domain
// invariants remain owned by the domain layer.
func Struct(value any) error {
	return instance.Struct(value)
}
