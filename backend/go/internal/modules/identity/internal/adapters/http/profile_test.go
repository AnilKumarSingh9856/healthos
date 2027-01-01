package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/application"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/modules/identity/internal/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/platform/validation"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/actor"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type profileStoreStub struct {
	profile domain.Profile
	changed bool
	getErr  error
	putErr  error
	userID  uuid.UUID
	name    *string
	version int64
	gets    int
	puts    int
}

func (s *profileStoreStub) GetProfile(_ context.Context, id uuid.UUID) (domain.Profile, error) {
	s.gets++
	s.userID = id
	return s.profile, s.getErr
}

func (s *profileStoreStub) UpdateProfile(_ context.Context, id uuid.UUID, name *string, version int64) (domain.Profile, bool, error) {
	s.puts++
	s.userID, s.name, s.version = id, name, version
	return s.profile, s.changed, s.putErr
}

func newProfileHandler(store *profileStoreStub, output io.Writer) *ProfileHandler {
	return &ProfileHandler{
		Logger:   slog.New(slog.NewJSONHandler(output, nil)),
		Service:  application.ProfileService{Store: store},
		Validate: validation.New(),
	}
}

func profileRequest(id uuid.UUID, method, body string) *http.Request {
	req := httptest.NewRequest(method, profilePath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req.WithContext(actor.WithAuthenticated(req.Context(), actor.Actor{UserID: id}))
}

func TestProfileGetReturnsExplicitNullAndNoStore(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{profile: domain.Profile{Version: 1}}
	h := newProfileHandler(store, io.Discard)
	w := httptest.NewRecorder()
	h.get(w, profileRequest(id, http.MethodGet, ""))
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status=%d headers=%v", w.Code, w.Header())
	}
	var result struct {
		Data profileResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil ||
		result.Data.DisplayName != nil || result.Data.Version != 1 || store.userID != id || store.gets != 1 {
		t.Fatalf("response=%s err=%v", w.Body.String(), err)
	}
}

func TestProfilePatchNormalizesAndClears(t *testing.T) {
	id := uuid.New()
	name := "Cafe\u0301"
	store := &profileStoreStub{profile: domain.Profile{DisplayName: &name, Version: 2}, changed: true}
	var logs bytes.Buffer
	h := newProfileHandler(store, &logs)
	w := httptest.NewRecorder()
	h.patch(w, profileRequest(id, http.MethodPatch, `{"display_name":" Cafe\u0301 ","version":1}`))
	if w.Code != http.StatusOK || store.userID != id || store.version != 1 || store.name == nil || *store.name != "Café" {
		t.Fatalf("status=%d stored=%+v name=%v body=%s", w.Code, store, store.name, w.Body.String())
	}
	if strings.Contains(logs.String(), "Café") || strings.Contains(logs.String(), "Cafe") {
		t.Fatal("audit logged a display name")
	}
	store.profile = domain.Profile{Version: 3}
	store.changed = true
	w = httptest.NewRecorder()
	h.patch(w, profileRequest(id, http.MethodPatch, `{"display_name":null,"version":2}`))
	if w.Code != http.StatusOK || store.name != nil || store.version != 2 {
		t.Fatalf("clear failed: status=%d name=%v", w.Code, store.name)
	}
}

func TestProfilePatchStrictInput(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{profile: domain.Profile{Version: 2}}
	h := newProfileHandler(store, io.Discard)
	for _, body := range []string{
		`{}`,
		`{"version":1}`,
		`{"display_name":"Ada"}`,
		`{"display_name":"Ada","version":null}`,
		`{"display_name":"Ada","version":0}`,
		`{"display_name":"Ada","version":-1}`,
		`{"display_name":"Ada","version":1.5}`,
		`{"display_name":"Ada","version":1e0}`,
		`{"display_name":"Ada","version":"1"}`,
		`{"display_name":"Ada","version":true}`,
		`{"display_name":"Ada","version":9223372036854775808}`,
		`{"display_name":"Ada","version":1,"version":1}`,
		`{"display_name":"Ada","version":1,"Version":1}`,
		`{"display_name":"Ada","version":1,"user_id":"` + uuid.NewString() + `"}`,
		`{"Display_Name":"Ada","version":1}`,
		`{"display_name":"","version":1}`,
		`{"display_name":" \u00a0 ","version":1}`,
		`{"display_name":"A\nB","version":1}`,
		`{"display_name":"A\u202eB","version":1}`,
		`{"display_name":"\ud800","version":1}`,
		`{"display_name":"\udc00","version":1}`,
		`{"display_name":"Ada","version":1} {}`,
		`null`,
	} {
		t.Run(body, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.patch(w, profileRequest(id, http.MethodPatch, body))
			if w.Code != http.StatusBadRequest || store.puts != 0 {
				t.Fatalf("status=%d writes=%d body=%s", w.Code, store.puts, w.Body.String())
			}
		})
	}
}

func TestProfilePatchBodyAndContentTypeLimits(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{profile: domain.Profile{Version: 2}, changed: true}
	h := newProfileHandler(store, io.Discard)
	valid := `{"display_name":"A","version":1}`
	exact := valid + strings.Repeat(" ", 4096-len(valid))
	w := httptest.NewRecorder()
	h.patch(w, profileRequest(id, http.MethodPatch, exact))
	if w.Code != http.StatusOK {
		t.Fatalf("4096-byte body status=%d", w.Code)
	}
	w = httptest.NewRecorder()
	h.patch(w, profileRequest(id, http.MethodPatch, exact+" "))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status=%d", w.Code)
	}
	req := httptest.NewRequest(http.MethodPatch, profilePath, strings.NewReader(valid))
	req.Header.Set("Content-Type", "text/plain")
	req = req.WithContext(actor.WithAuthenticated(req.Context(), actor.Actor{UserID: id}))
	w = httptest.NewRecorder()
	h.patch(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("wrong content type status=%d", w.Code)
	}
}

func TestProfilePatchRejectsInvalidUTF8AndUsesActorOnly(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{profile: domain.Profile{Version: 2}, changed: true}
	h := newProfileHandler(store, io.Discard)
	req := profileRequest(id, http.MethodPatch, "")
	req.Body = io.NopCloser(bytes.NewReader([]byte{'{', '"', 'd', 'i', 's', 'p', 'l', 'a', 'y', '_', 'n', 'a', 'm', 'e', '"', ':', '"', 0xff, '"', ',', '"', 'v', 'e', 'r', 's', 'i', 'o', 'n', '"', ':', '1', '}'}))
	w := httptest.NewRecorder()
	h.patch(w, req)
	if w.Code != http.StatusBadRequest || store.puts != 0 {
		t.Fatalf("invalid UTF-8 accepted: %d", w.Code)
	}

	req = profileRequest(id, http.MethodPatch, `{"display_name":"Ada","version":1}`)
	req.URL.RawQuery = "user_id=" + uuid.NewString()
	req.Header.Set("X-User-ID", uuid.NewString())
	w = httptest.NewRecorder()
	h.patch(w, req)
	if w.Code != http.StatusOK || store.userID != id {
		t.Fatalf("request-controlled identity used: %d %v", w.Code, store.userID)
	}
}

func TestProfileHandlersRejectMissingOrMalformedActors(t *testing.T) {
	store := &profileStoreStub{}
	h := newProfileHandler(store, io.Discard)
	for _, ctx := range []context.Context{
		context.Background(),
		actor.WithAuthenticated(context.Background(), actor.Actor{UserID: uuid.MustParse("01930000-0000-1000-8000-000000000001")}),
	} {
		w := httptest.NewRecorder()
		h.get(w, httptest.NewRequest(http.MethodGet, profilePath, nil).WithContext(ctx))
		if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != "Bearer" || store.gets != 0 {
			t.Fatalf("status=%d headers=%v reads=%d", w.Code, w.Header(), store.gets)
		}
	}
}

func TestProfileConflictUsesSharedErrorEnvelope(t *testing.T) {
	id := uuid.New()
	store := &profileStoreStub{putErr: apperror.ErrConflict}
	h := newProfileHandler(store, io.Discard)
	w := httptest.NewRecorder()
	h.patch(w, profileRequest(id, http.MethodPatch, `{"display_name":"Ada","version":1}`))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"error_code":"conflict"`) ||
		!strings.Contains(w.Body.String(), "The request conflicts with the current resource state.") {
		t.Fatalf("wrong conflict contract: %d %s", w.Code, w.Body.String())
	}
}
