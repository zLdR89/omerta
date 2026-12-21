package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/zLdR89/omerta/internal/banks"
	"github.com/zLdR89/omerta/internal/store"
)

// handleBankLogo serves a stored bank logo. Logos are public brand images, but they
// are only served to signed-in clients so the list of a user's banks is not exposed.
func (s *Server) handleBankLogo(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if key == "" || key != banks.LogoKey(key) {
		writeError(w, http.StatusNotFound, "logo not found")
		return
	}
	logo, err := s.store.GetBankLogo(r.Context(), key)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "logo not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load logo")
		return
	}
	h := w.Header()
	h.Set("Content-Type", logo.ContentType)
	h.Set("Content-Length", strconv.Itoa(len(logo.Data)))
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	// SVG logos must never run scripts or load anything, even when opened directly.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(logo.Data)
}
