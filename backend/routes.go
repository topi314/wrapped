package backend

import (
	"net/http"

	"github.com/topi314/wrapped/backend/frontend"
)

func (s *Server) routes() (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/config", s.handleConfig)

	mux.HandleFunc("POST /api/projects", s.handleCreateProject)
	mux.HandleFunc("GET /api/projects/{project}", s.requireEditToken(s.handleGetProject))
	mux.HandleFunc("PUT /api/projects/{project}", s.requireEditToken(s.handleSaveProject))
	mux.HandleFunc("DELETE /api/projects/{project}", s.requireEditToken(s.handleDeleteProject))
	mux.HandleFunc("GET /api/projects/{project}/events", s.requireEditToken(s.handleEvents))
	mux.HandleFunc("PUT /api/projects/{project}/assets/{asset}", s.readWholeUpload(s.requireEditToken(s.handleUploadAsset)))
	mux.HandleFunc("POST /api/projects/{project}/publish", s.requireEditToken(s.handlePublish))
	mux.HandleFunc("DELETE /api/projects/{project}/publish", s.requireEditToken(s.handleUnpublish))

	// Upload links and MCP are for other programs, see withCORS.
	mux.Handle("PUT /api/uploads/{code}", withCORS(s.readWholeUpload(s.handleUploadLink)))
	mux.Handle("POST /api/uploads/{code}", withCORS(s.readWholeUpload(s.handleUploadLink)))
	mux.Handle("OPTIONS /api/uploads/{code}", withCORS(http.NotFoundHandler()))
	mux.Handle("/mcp", s.mcpHandler())

	mux.HandleFunc("GET /api/shares/{project}", s.handleShare)
	mux.HandleFunc("GET /api/shares/{project}/poster", s.handlePoster)
	mux.HandleFunc("GET /api/assets/{project}/{asset}", s.handleAsset)

	mux.HandleFunc("DELETE /api/admin/projects/{project}", s.requireAdmin(s.handleDeleteProject))

	// Unknown API paths are errors, not the website.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "Not found")
	})

	site, err := frontend.Handler()
	if err != nil {
		return nil, err
	}
	mux.HandleFunc("GET /s/{project}", s.sharePage(site, frontend.Index()))
	mux.Handle("/", site)

	return securityHeaders(s.sameOrigin(gzipJSON(mux))), nil
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": s.Version, "commit": s.Commit})
}

// handleConfig tells the website what it should refuse before uploading it. Sizes are in bytes.
func (s *Server) handleConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"image_size":    s.Config.Limits.ImageSize << 20,
		"audio_size":    s.Config.Limits.AudioSize << 20,
		"project_size":  s.Config.Limits.ProjectSize << 20,
		"draft_days":    s.Config.Limits.DraftDays,
		"contact_email": s.Config.Backend.ContactEmail,
	})
}
