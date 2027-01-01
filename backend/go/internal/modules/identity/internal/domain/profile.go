package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var ErrInvalidDisplayName = errors.New("invalid display name")

type Profile struct {
	DisplayName *string
	Version     int64
}

func NormalizeDisplayName(value *string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	if !utf8.ValidString(*value) {
		return nil, ErrInvalidDisplayName
	}
	for _, r := range *value {
		if unicode.IsControl(r) || r == 0x2028 || r == 0x2029 || isUnsafeDirectionalControl(r) {
			return nil, ErrInvalidDisplayName
		}
	}
	normalized := strings.TrimFunc(norm.NFC.String(*value), unicode.IsSpace)
	if normalized == "" || utf8.RuneCountInString(normalized) > 100 || len(normalized) > 400 {
		return nil, ErrInvalidDisplayName
	}
	result := normalized
	return &result, nil
}

func isUnsafeDirectionalControl(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f ||
		(r >= 0x202a && r <= 0x202e) ||
		(r >= 0x2066 && r <= 0x206f)
}
