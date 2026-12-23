package api

import (
	"crypto/sha256"
	"encoding/hex"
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

	// The app's web version is a second SPA under /m/ with its own index.html; its links are
	// relative, so the trailing slash matters. Builds without it answer 404.
	index, csp := "index.html", frontendCSP
	if cleanPath == "m" || strings.HasPrefix(cleanPath, "m/") {
		if !s.hasMobileWeb() {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/m" {
			http.Redirect(w, r, "/m/", http.StatusPermanentRedirect)
			return
		}
		index, csp = mobileWebIndex, mobileWebCSP
	}

	// Serve exact static file if present (and not a directory).
	if info, err := fs.Stat(s.frontendFS, cleanPath); err == nil && !info.IsDir() {
		setStaticCacheHeaders(w, cleanPath)
		if tag := s.mobileWebETag(cleanPath); tag != "" {
			w.Header().Set("ETag", tag)
		}
		w.Header().Set("Content-Security-Policy", csp)
		http.ServeFileFS(w, r, s.frontendFS, cleanPath) // #nosec G703 -- cleanPath normalized via path.Clean and validated via fs.ValidPath on embedded fs.FS
		return
	}

	// For asset-like missing paths (with an extension), return 404 rather than serving HTML.
	if strings.Contains(path.Base(cleanPath), ".") {
		http.NotFound(w, r)
		return
	}

	// SPA client-side route fallback -> serve index.html.
	if _, err := fs.Stat(s.frontendFS, index); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Security-Policy", csp)
	http.ServeFileFS(w, r, s.frontendFS, index)
}

// mobileWebIndex is the entry page of the app's web version (see mobile/tool/build_server_web.sh).
const mobileWebIndex = "m/index.html"

func (s *Server) hasMobileWeb() bool {
	if s.frontendFS == nil {
		return false
	}
	_, err := fs.Stat(s.frontendFS, mobileWebIndex)
	return err == nil
}

// mobileWebETag identifies the content of a file of the app's web version. Those files have
// no hash in their names and an embedded file no date, so without it every start would load
// all of them again. Empty for other paths.
func (s *Server) mobileWebETag(cleanPath string) string {
	if !strings.HasPrefix(cleanPath, "m/") {
		return ""
	}
	if tag, ok := s.mobileWebETags.Load(cleanPath); ok {
		return tag.(string)
	}
	data, err := fs.ReadFile(s.frontendFS, cleanPath)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	s.mobileWebETags.Store(cleanPath, tag)
	return tag
}

func setStaticCacheHeaders(w http.ResponseWriter, cleanPath string) {
	switch {
	case strings.HasPrefix(cleanPath, "assets/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case strings.HasPrefix(cleanPath, "m/"):
		// Flutter's files have no hash in their names: check for a new release every time.
		w.Header().Set("Cache-Control", "no-cache")
	case cleanPath == "index.html" || cleanPath == "sw.js" || cleanPath == "manifest.webmanifest":
		w.Header().Set("Cache-Control", "no-cache")
	default:
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
}

const (
	frontendCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'self'"

	// CanvasKit is WebAssembly: 'wasm-unsafe-eval' lets it compile, eval() stays forbidden.
	mobileWebCSP = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'self'"
)
