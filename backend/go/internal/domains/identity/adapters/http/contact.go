package http

import (
	"net/http"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/domains/identity/domain"
	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
	"github.com/google/uuid"
)

type contactResponse struct {
	ID         uuid.UUID          `json:"id"`
	Type       domain.ContactType `json:"type"`
	Value      string             `json:"value"`
	IsPrimary  bool               `json:"is_primary"`
	VerifiedAt *time.Time         `json:"verified_at"`
}

func (h *Handler) contacts(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Contacts(r.Context(), currentPrincipal(r).user.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	data := make([]contactResponse, 0, len(items))
	for _, item := range items {
		data = append(data, contactResponse{ID: item.ID, Type: item.Type, Value: item.Value, IsPrimary: item.IsPrimary, VerifiedAt: item.VerifiedAt})
	}
	h.writeSuccess(w, r, http.StatusOK, "Contacts loaded.", data)
}

func (h *Handler) contactSettings(w http.ResponseWriter, r *http.Request) {
	target := h.oidc.AccountSettingsURL()
	if target == "" {
		h.writeError(w, r, apperror.ErrDependencyUnavailable)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}
