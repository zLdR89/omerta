package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/zLdR89/omerta/internal/merchants"
	"github.com/zLdR89/omerta/internal/store"
)

// handleMerchantLogo serves a merchant logo: "<key>.svg" is the embedded brand mark,
// "<key>" the stored website icon. Signed-in clients only, like bank logos.
func (s *Server) handleMerchantLogo(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("key")
	key, svg := strings.CutSuffix(raw, ".svg")
	m := merchants.ByKey(key)
	if m == nil {
		writeError(w, http.StatusNotFound, "logo not found")
		return
	}
	var ct string
	var data []byte
	if svg {
		var ok bool
		if data, ok = merchants.SVG(m); !ok {
			writeError(w, http.StatusNotFound, "logo not found")
			return
		}
		ct = "image/svg+xml"
	} else {
		logo, err := s.store.GetMerchantLogo(r.Context(), key)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "logo not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load logo")
			return
		}
		ct, data = logo.ContentType, logo.Data
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
