package backend

import (
	"bufio"
	"crypto/rand"
	"net/http"
	"strings"
	"sync"
	"time"
)

// uploadLinkLifetime is how long an upload link can be used.
const uploadLinkLifetime = 15 * time.Minute

// uploadLink lets whoever has it upload one file to a project, without the edit link. AIs that can run commands use
// them, and so does the file uploads extension of MCP.
type uploadLink struct {
	project string
	expires time.Time
	// size is the size the file has to have, 0 for any.
	size int64
	// asset is the id of the file once it arrived.
	asset string
	used  bool
}

type uploadLinks struct {
	mu    sync.Mutex
	links map[string]*uploadLink
}

func newUploadLinks() *uploadLinks {
	return &uploadLinks{links: make(map[string]*uploadLink)}
}

func (u *uploadLinks) create(project string, size int64, now time.Time) (string, time.Time) {
	code := rand.Text()
	expires := now.Add(uploadLinkLifetime)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.links[code] = &uploadLink{project: project, expires: expires, size: size}
	return code, expires
}

// take marks a link as used and returns it, or nil when it can't be used.
func (u *uploadLinks) take(code string, now time.Time) *uploadLink {
	u.mu.Lock()
	defer u.mu.Unlock()
	link := u.links[code]
	if link == nil || link.used || now.After(link.expires) {
		return nil
	}
	link.used = true
	return link
}

// release lets a link be used again, after an upload failed.
func (u *uploadLinks) release(code string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if link := u.links[code]; link != nil && link.asset == "" {
		link.used = false
	}
}

func (u *uploadLinks) finish(code string, asset string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if link := u.links[code]; link != nil {
		link.asset = asset
	}
}

// asset returns the file that arrived through a link, empty when none did.
func (u *uploadLinks) asset(code string, project string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if link := u.links[code]; link != nil && link.project == project {
		return link.asset
	}
	return ""
}

// forget drops the links that can't be used anymore. Used ones stay a little longer, for the retry of the extension.
func (u *uploadLinks) forget(now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for code, link := range u.links {
		if now.After(link.expires.Add(uploadLinkLifetime)) {
			delete(u.links, code)
		}
	}
}

// handleUploadLink takes the file of an upload link, as the body of a PUT or POST. It answers with its id, which goes
// into the slides.
func (s *Server) handleUploadLink(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	link := s.uploadLinks.take(code, time.Now())
	if link == nil {
		writeError(w, http.StatusNotFound, "This upload link doesn't work anymore. Upload links work once and for 15 minutes.")
		return
	}
	asset, err := s.uploadByLink(r, w, link)
	if err != nil {
		s.uploadLinks.release(code)
		writeUploadError(w, r, err)
		return
	}
	s.uploadLinks.finish(code, asset)
	kind := "picture"
	if strings.HasPrefix(asset, "song-") {
		kind = "song"
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": asset, "kind": kind})
}

func (s *Server) uploadByLink(r *http.Request, w http.ResponseWriter, link *uploadLink) (string, error) {
	if !s.uploads.allow(s.clientAddr(r)) {
		return "", &uploadProblem{http.StatusTooManyRequests, "There were a lot of uploads from here, please try again later"}
	}
	// The extension sends Content-Length, so the size is checked before anything is stored.
	if link.size > 0 && r.ContentLength != link.size {
		return "", &uploadProblem{http.StatusBadRequest, "The file doesn't have the size that was announced"}
	}
	body := bufio.NewReader(http.MaxBytesReader(w, r.Body, s.Config.Limits.AudioSize<<20+1))
	kind := fileKind(body)
	if kind == "" {
		return "", &uploadProblem{http.StatusUnsupportedMediaType, "This is neither a picture (JPEG, PNG, WebP or GIF) nor a song this website can play"}
	}
	id := newAssetID(kind)
	if _, err := s.storeAsset(r.Context(), link.project, id, body, r.ContentLength); err != nil {
		return "", err
	}
	return id, nil
}
