package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/store"
)

// preferencesUser returns the user owning the preference document, or writes 403
// for principals without a user (API tokens).
func preferencesUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !p.IsUser() || p.UserID == "" {
		writeError(w, http.StatusForbidden, "preferences belong to a signed-in user")
		return "", false
	}
	return p.UserID, true
}

func (s *Server) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := preferencesUser(w, r)
	if !ok {
		return
	}
	data, err := s.store.GetUserPreferences(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load preferences")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, data)
}

func (s *Server) handlePutPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := preferencesUser(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, store.MaxPreferencesBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(body) > store.MaxPreferencesBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "preferences too large")
		return
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(body, &doc); err != nil || doc == nil {
		writeError(w, http.StatusBadRequest, "preferences must be a JSON object")
		return
	}
	clean, err := json.Marshal(doc)
	if err != nil {
		writeError(w, http.StatusBadRequest, "preferences must be a JSON object")
		return
	}
	if err := s.store.SetUserPreferences(r.Context(), userID, string(clean)); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save preferences")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(clean)
}
