package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// SetFrontendFS attaches an embedded or disk filesystem containing the built Web UI (index.html + assets).
// API (/api/*), MCP (/mcp), and health probes (/healthz, /readyz) always take precedence and never fall back to HTML.
func (s *Server) SetFrontendFS(webFS fs.FS) {
	s.frontendFS = webFS
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	// Never intercept API, MCP, or probe paths.
	if strings.HasPrefix(r.URL.Path, "/api/") ||
		r.URL.Path == "/api" ||
		strings.HasPrefix(r.URL.Path, "/mcp") ||
		r.URL.Path == "/healthz" ||
		r.URL.Path == "/readyz" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	if s.frontendFS == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleanPath == "" || cleanPath == "." {
		cleanPath = "index.html"
	}
	if !fs.ValidPath(cleanPath) {
		http.NotFound(w, r)
		return
	}

	// Serve exact static file if present (and not a directory).
	if info, err := fs.Stat(s.frontendFS, cleanPath); err == nil && !info.IsDir() {
		setStaticCacheHeaders(w, cleanPath)
		setFrontendCSP(w)
		http.ServeFileFS(w, r, s.frontendFS, cleanPath) // #nosec G703 -- cleanPath normalized via path.Clean and validated via fs.ValidPath on embedded fs.FS
		return
	}

	// For asset-like missing paths (with an extension), return 404 rather than serving HTML.
	if strings.Contains(path.Base(cleanPath), ".") {
		http.NotFound(w, r)
		return
	}

	// SPA client-side route fallback -> serve index.html.
	if _, err := fs.Stat(s.frontendFS, "index.html"); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	setFrontendCSP(w)
	http.ServeFileFS(w, r, s.frontendFS, "index.html")
}

func setStaticCacheHeaders(w http.ResponseWriter, cleanPath string) {
	switch {
	case strings.HasPrefix(cleanPath, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case cleanPath == "index.html" || cleanPath == "sw.js" || cleanPath == "manifest.webmanifest":
		w.Header().Set("Cache-Control", "no-cache")
	default:
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
}

func setFrontendCSP(w http.ResponseWriter) {
	w.Header().Set(
		"Content-Security-Policy",
		"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'self'",
	)
}
