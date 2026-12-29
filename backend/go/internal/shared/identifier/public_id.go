package identifier

import (
	"crypto/rand"
	"errors"
	"io"
	"strings"
)

var ErrInvalidPublicID = errors.New("invalid public identifier")

// NewPublicID generates an 80-bit Crockford Base32 suffix without modulo bias.
func NewPublicID(prefix Prefix) (string, error) { return NewPublicIDFrom(prefix, rand.Reader) }

// NewPublicIDFrom exposes the random reader for deterministic failure tests.
func NewPublicIDFrom(prefix Prefix, source io.Reader) (string, error) {
	if err := requirePrefix(prefix); err != nil {
		return "", err
	}
	if source == nil {
		return "", ErrInvalidPublicID
	}
	var entropy [10]byte
	if _, err := io.ReadFull(source, entropy[:]); err != nil {
		return "", err
	}
	var suffix [suffixLength]byte
	for i := 0; i < suffixLength; i++ {
		var value byte
		for bit := 0; bit < 5; bit++ {
			position := i*5 + bit
			value = (value << 1) | ((entropy[position/8] >> (7 - position%8)) & 1)
		}
		suffix[i] = alphabet[value]
	}
	return string(prefix) + "-" + string(suffix[:]), nil
}

// ValidatePublicID accepts only the canonical lowercase wire representation.
func ValidatePublicID(value string, expected Prefix) error {
	if err := requirePrefix(expected); err != nil {
		return err
	}
	if len(value) != len(expected)+1+suffixLength || value[:len(expected)+1] != string(expected)+"-" {
		return ErrInvalidPublicID
	}
	for _, c := range value[len(expected)+1:] {
		if !strings.ContainsRune(alphabet, c) {
			return ErrInvalidPublicID
		}
	}
	return nil
}

// NormalizeSearchInput accepts canonical identifiers and the documented grouped
// search presentation (for example USR-7K9M-4X2P-8R6T-3W5N). It does not relax API parsing.
func NormalizeSearchInput(value string, expected Prefix) (string, error) {
	if err := requirePrefix(expected); err != nil {
		return "", err
	}
	value = strings.TrimSpace(value)
	if len(value) > 64 || value == "" {
		return "", ErrInvalidPublicID
	}
	value = strings.ToLower(value)
	if strings.HasPrefix(value, string(expected)+"-") {
		if len(value) == len(expected)+1+suffixLength {
			if err := ValidatePublicID(value, expected); err == nil {
				return value, nil
			}
			return "", ErrInvalidPublicID
		}
	}
	parts := strings.Split(value, "-")
	if len(parts) != 5 || parts[0] != string(expected) {
		return "", ErrInvalidPublicID
	}
	var suffix strings.Builder
	for _, group := range parts[1:] {
		if len(group) != 4 {
			return "", ErrInvalidPublicID
		}
		for _, c := range group {
			if !strings.ContainsRune(alphabet, c) {
				return "", ErrInvalidPublicID
			}
		}
		suffix.WriteString(group)
	}
	if suffix.Len() != suffixLength {
		return "", ErrInvalidPublicID
	}
	canonical := string(expected) + "-" + suffix.String()
	if err := ValidatePublicID(canonical, expected); err != nil {
		return "", err
	}
	return canonical, nil
}
