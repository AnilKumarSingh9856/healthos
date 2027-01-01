package response

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/go-playground/validator/v10"
)

func TestWriteSuccessUsesEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	err := WriteSuccess(w, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "Loaded.", map[string]string{"id": "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	var body SuccessResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || body.Message != "Loaded." || body.Data.(map[string]any)["id"] != "synthetic" {
		t.Fatalf("unexpected envelope: %#v", body)
	}
}

func TestWritePageIncludesPagination(t *testing.T) {
	w := httptest.NewRecorder()
	err := WritePage(w, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "Loaded.", []string{"synthetic"}, Pagination{Page: 2, PageSize: 10, TotalItems: 11, TotalPages: 2})
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data struct {
			Items      []string   `json:"items"`
			Pagination Pagination `json:"pagination"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Pagination.TotalItems != 11 || body.Data.Pagination.Page != 2 || len(body.Data.Items) != 1 {
		t.Fatalf("pagination missing from envelope: %#v", body.Data)
	}
}

func TestWriteSuccessHonorsHeadNoContentAndRedirectSemantics(t *testing.T) {
	get := httptest.NewRecorder()
	if err := WriteSuccess(get, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "Loaded.", "data"); err != nil {
		t.Fatal(err)
	}
	head := httptest.NewRecorder()
	if err := WriteSuccess(head, httptest.NewRequest(http.MethodHead, "/", nil), http.StatusOK, "Loaded.", "data"); err != nil {
		t.Fatal(err)
	}
	if head.Body.Len() != 0 || head.Header().Get("Content-Length") != get.Header().Get("Content-Length") {
		t.Fatal("HEAD must preserve representation headers without a body")
	}
	noContent := httptest.NewRecorder()
	if err := WriteSuccess(noContent, httptest.NewRequest(http.MethodPost, "/", nil), http.StatusNoContent, "", nil); err != nil {
		t.Fatal(err)
	}
	if noContent.Body.Len() != 0 || noContent.Header().Get("Content-Type") != "" {
		t.Fatal("204 must not contain a JSON body")
	}
	notModified := httptest.NewRecorder()
	if err := WriteSuccess(notModified, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusNotModified, "", nil); err != nil {
		t.Fatal(err)
	}
	if notModified.Body.Len() != 0 || notModified.Header().Get("Content-Type") != "" {
		t.Fatal("304 must not contain a JSON body")
	}
	redirect := httptest.NewRecorder()
	if err := WriteSuccess(redirect, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusSeeOther, "", nil); err == nil {
		t.Fatal("redirect must use a protocol-specific helper")
	}
}

func TestWriteErrorHonorsHead(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteError(w, httptest.NewRequest(http.MethodHead, "/", nil), apperror.ErrNotFound); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusNotFound || w.Body.Len() != 0 || w.Header().Get("Content-Length") == "" {
		t.Fatalf("HEAD error response has incorrect protocol behavior: status=%d headers=%v body=%q", w.Code, w.Header(), w.Body.String())
	}
}

func TestWriteErrorMapsCodeAndDoesNotExposeCause(t *testing.T) {
	w := httptest.NewRecorder()
	err := apperror.Wrap(errors.New("postgres password and query"), apperror.CodeDependencyUnavailable)
	if writeErr := WriteError(w, httptest.NewRequest(http.MethodGet, "/", nil), err); writeErr != nil {
		t.Fatal(writeErr)
	}
	var body ErrorResponse
	if decodeErr := json.Unmarshal(w.Body.Bytes(), &body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if w.Code != http.StatusServiceUnavailable || body.Success || body.ErrorCode != string(apperror.CodeDependencyUnavailable) || body.Message != apperror.CodeDependencyUnavailable.Message() {
		t.Fatalf("unexpected error envelope: status=%d body=%#v", w.Code, body)
	}
	if strings.Contains(w.Body.String(), "postgres") || strings.Contains(w.Body.String(), "password") {
		t.Fatal("response exposed an internal cause")
	}
}

func TestInvalidRecoveryUsesStableSafeCode(t *testing.T) {
	w := httptest.NewRecorder()
	if err := WriteError(w, httptest.NewRequest(http.MethodPost, "/", nil), apperror.ErrInvalidRecovery); err != nil {
		t.Fatal(err)
	}
	var body ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusBadRequest || body.ErrorCode != "invalid_recovery" ||
		body.Message != apperror.CodeInvalidRecovery.Message() || body.Success {
		t.Fatalf("unexpected recovery error envelope: status=%d body=%+v", w.Code, body)
	}
}

func TestWriteValidationErrorUsesSafeFieldDetails(t *testing.T) {
	type request struct {
		DisplayName string `json:"display_name" validate:"max=4"`
	}
	err := validator.New().Struct(request{DisplayName: "synthetic-name"})
	w := httptest.NewRecorder()
	if writeErr := WriteValidationError(w, httptest.NewRequest(http.MethodPatch, "/", nil), err); writeErr != nil {
		t.Fatal(writeErr)
	}
	var body ErrorResponse
	if decodeErr := json.Unmarshal(w.Body.Bytes(), &body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if w.Code != http.StatusBadRequest || len(body.Errors) != 1 || body.Errors[0].Field != "display_name" || body.Errors[0].Code != "max" {
		t.Fatalf("unexpected validation response: %#v", body)
	}
	if strings.Contains(w.Body.String(), "synthetic-name") {
		t.Fatal("response exposed the submitted value")
	}
}

func TestWriteErrorDoesNotWriteAfterCancellation(t *testing.T) {
	w := httptest.NewRecorder()
	err := WriteError(w, httptest.NewRequest(http.MethodGet, "/", nil), context.Canceled)
	if err != nil || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" {
		t.Fatal("canceled request should not receive a response")
	}
}

func TestUnencodableSuccessReturnsSafeError(t *testing.T) {
	w := httptest.NewRecorder()
	err := WriteSuccess(w, httptest.NewRequest(http.MethodGet, "/", nil), http.StatusOK, "loaded", make(chan int))
	if err == nil || w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "internal_error") || strings.Contains(w.Body.String(), "chan int") {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
}
