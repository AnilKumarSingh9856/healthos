package request

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
)

func TestDecodeObject(t *testing.T) {
	for _, tc := range []struct {
		name, body, contentType string
		want                    error
	}{
		{"object", `{"name":"A"}`, "application/json; charset=utf-8", nil},
		{"legacy", `{}`, "", nil},
		{"null", "null", "", apperror.ErrInvalidRequest},
		{"array", "[]", "", apperror.ErrInvalidRequest},
		{"unknown", `{"unknown":1}`, "", apperror.ErrInvalidRequest},
		{"trailing", "{}{}", "", apperror.ErrInvalidRequest},
		{"media", "{}", "text/plain", apperror.ErrInvalidRequest},
		{"oversized", "{}" + strings.Repeat(" ", 64), "", apperror.ErrPayloadTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.contentType)
			var out struct {
				Name string `json:"name"`
			}
			if err := DecodeObject(httptest.NewRecorder(), r, 32, &out); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
