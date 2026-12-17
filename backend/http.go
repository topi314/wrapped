package backend

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// maxBodySize caps JSON bodies; the biggest is a project with a lot of text. Pictures and songs are sent on their own.
const maxBodySize = 2 << 20

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// writeError answers with {"error": message}, which the website shows to the user.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err := decoder.Decode(v); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "This wrapped has too much text")
			return false
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return false
	}
	return true
}

// sameOrigin guards the requests that change something against other sites. Browsers send Origin with them; requests
// without one don't come from a browser page.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	public, _ := url.Parse(s.Config.Backend.PublicURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		// They carry their own secret in the request, not in a cookie, so other sites can't use them for anybody.
		if r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/api/uploads/") {
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || (parsed.Host != r.Host && parsed.Host != public.Host) {
				writeError(w, http.StatusForbidden, "Cross-site requests are not allowed")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders sets the headers every response gets.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
