package http

import (
	"mime"
	"net/http"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/apperror"
)

// Back-channel logout has no cookie authentication or CSRF dependency. The
// signed provider logout token is the sole proof, verified before mutation.
func (h *Handler) backchannelLogout(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" {
		h.writeError(w, r, apperror.ErrInvalidRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		h.writeError(w, r, apperror.ErrInvalidRequest)
		return
	}
	raw, ok := exactlyOne(r.PostForm["logout_token"])
	if !ok {
		h.writeError(w, r, apperror.ErrInvalidRequest)
		return
	}
	digest, err := h.oidc.VerifyLogoutToken(r.Context(), raw)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	if err := h.service.RevokeProviderSession(r.Context(), digest); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
