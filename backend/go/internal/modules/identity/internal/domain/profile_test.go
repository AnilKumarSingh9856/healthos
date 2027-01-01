package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeDisplayName(t *testing.T) {
	for _, test := range []struct {
		name string
		in   string
		want string
	}{
		{"trim and normalize", "  Cafe\u0301  ", "Café"},
		{"Hindi", "अनिल कुमार सिंह", "अनिल कुमार सिंह"},
		{"Arabic", "محمد علي", "محمد علي"},
		{"Chinese", "李明", "李明"},
		{"apostrophe", "O'Connor", "O'Connor"},
		{"hyphen", "Jean-Pierre", "Jean-Pierre"},
		{"internal whitespace", "Anil  Kumar", "Anil  Kumar"},
		{"script joiners", "क्\u200dष", "क्\u200dष"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := NormalizeDisplayName(&test.in)
			if err != nil || got == nil || *got != test.want {
				t.Fatalf("got %v, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestNormalizeDisplayNameBoundaries(t *testing.T) {
	one := "A"
	got, err := NormalizeDisplayName(&one)
	if err != nil || got == nil || *got != one {
		t.Fatalf("one-codepoint name rejected: %v", err)
	}
	hundred := strings.Repeat("a", 100)
	if _, err := NormalizeDisplayName(&hundred); err != nil {
		t.Fatal("100 code points rejected", err)
	}
	fourHundredBytes := strings.Repeat("😀", 100)
	if _, err := NormalizeDisplayName(&fourHundredBytes); err != nil {
		t.Fatal("400 UTF-8 bytes rejected", err)
	}
	hundredOne := strings.Repeat("😀", 101)
	if _, err := NormalizeDisplayName(&hundredOne); !errors.Is(err, ErrInvalidDisplayName) {
		t.Fatal("more than 100 code points accepted")
	}
}

func TestNormalizeDisplayNameRejectsUnsafeValues(t *testing.T) {
	for _, value := range []string{
		"",
		" \u00a0 ",
		strings.Repeat("a", 101),
		strings.Repeat("界", 101),
		string([]byte{0xff}),
		"First\nLast",
		"First\tLast",
		"First\x00Last",
		"First\u2028Last",
		"safe\u202eunsafe",
		"\u2066hidden\u2069",
		"\u200eMarked",
	} {
		if _, err := NormalizeDisplayName(&value); !errors.Is(err, ErrInvalidDisplayName) {
			t.Errorf("accepted %q: %v", value, err)
		}
	}
}

func TestNormalizeDisplayNameAllowsNull(t *testing.T) {
	got, err := NormalizeDisplayName(nil)
	if err != nil || got != nil {
		t.Fatalf("null display name: %v, %v", got, err)
	}
}
