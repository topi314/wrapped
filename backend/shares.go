package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// handleShare returns the published version of a project.
func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	share, err := s.Database.GetShare(r.Context(), r.PathValue("project"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "There is no wrapped here. It may have been taken offline.")
		return
	}
	if err != nil {
		internalError(w, r, "failed to get a share", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project":      json.RawMessage(share.Published),
		"published_at": share.PublishedAt.Time,
	})
}

func (s *Server) handlePoster(w http.ResponseWriter, r *http.Request) {
	poster, err := s.Database.GetPoster(r.Context(), r.PathValue("project"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	if err != nil {
		internalError(w, r, "failed to get a poster", err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(poster)
}

// sharePage serves the website with a preview of the wrapped in its head, for chats and social media. They don't run
// scripts, so they would only see the general one. index is nil in builds without the website.
func (s *Server) sharePage(site http.Handler, index []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if index == nil {
			site.ServeHTTP(w, r)
			return
		}
		id := r.PathValue("project")
		share, err := s.Database.GetShareInfo(r.Context(), id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			internalError(w, r, "failed to get a share", err)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		// Only those who get the link should find it.
		h.Set("X-Robots-Tag", "noindex")
		if err != nil {
			// The page itself says that there is nothing here.
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(index)
			return
		}
		image := ""
		if share.HasPoster {
			// Chats keep pictures for long, so a new version needs a new address.
			image = s.Config.Backend.PublicURL + "/api/shares/" + id + "/poster?v=" + strconv.FormatInt(share.PublishedAt.Time.Unix(), 10)
		}
		_, _ = w.Write([]byte(withPreview(string(index), preview{
			Title:       share.PublishedTitle.String,
			Description: describe(int(share.Slides), int(share.Seconds), share.HasMusic),
			URL:         s.Config.Backend.PublicURL + "/s/" + id,
			Image:       image,
			Color:       share.Color,
		})))
	}
}

// previewTags finds the title and the general preview of the website, see nuxt.config.ts.
var previewTags = regexp.MustCompile(`<title>[^<]*</title>|<meta (?:name="(?:description|twitter:[^"]*)"|property="og:[^"]*")[^>]*>`)

// colorTags finds the colors of the website, which are replaced when a wrapped has its own.
var colorTags = regexp.MustCompile(`<meta name="theme-color"[^>]*>`)

// preview is what chats and social media show for a link.
type preview struct {
	Title       string
	Description string
	URL         string
	// Image is the address of a 1200 × 630 picture, empty without one.
	Image string
	// Color is the highlight of the design, which Discord shows as the stripe of the preview.
	Color string
}

// describe says what to expect, like "12 slides, about 1 minute, with music. Tap to watch."
func describe(slides int, seconds int, music bool) string {
	parts := make([]string, 0, 3)
	switch slides {
	case 0:
	case 1:
		parts = append(parts, "1 slide")
	default:
		parts = append(parts, strconv.Itoa(slides)+" slides")
	}
	if seconds > 0 {
		if minutes := (seconds + 30) / 60; minutes <= 1 && seconds < 75 {
			if seconds < 50 {
				parts = append(parts, strconv.Itoa(seconds)+" seconds")
			} else {
				parts = append(parts, "about 1 minute")
			}
		} else {
			parts = append(parts, "about "+strconv.Itoa(minutes)+" minutes")
		}
	}
	if music {
		parts = append(parts, "with music")
	}
	if len(parts) == 0 {
		return "Tap to watch this wrapped."
	}
	return strings.Join(parts, ", ") + ". Tap to watch."
}

// withPreview replaces the general preview of a page. Without an image it has none.
func withPreview(page string, p preview) string {
	var tags strings.Builder
	_, _ = fmt.Fprintf(&tags, "<title>%s</title>", html.EscapeString(p.Title))
	tag := func(kind string, name string, content string) {
		_, _ = fmt.Fprintf(&tags, `<meta %s="%s" content="%s">`, kind, name, html.EscapeString(content))
	}
	tag("name", "description", p.Description)
	tag("property", "og:type", "website")
	tag("property", "og:site_name", "Wrapped")
	tag("property", "og:title", p.Title)
	tag("property", "og:description", p.Description)
	tag("property", "og:url", p.URL)
	if p.Image != "" {
		tag("property", "og:image", p.Image)
		tag("property", "og:image:type", "image/jpeg")
		tag("property", "og:image:width", "1200")
		tag("property", "og:image:height", "630")
		tag("property", "og:image:alt", "The first slides of "+p.Title)
		tag("name", "twitter:card", "summary_large_image")
	}
	if hexColor.MatchString(p.Color) {
		tag("name", "theme-color", p.Color)
	}
	head, rest, found := strings.Cut(page, "</head>")
	if !found {
		return page
	}
	head = previewTags.ReplaceAllString(head, "")
	if hexColor.MatchString(p.Color) {
		head = colorTags.ReplaceAllString(head, "")
	}
	return head + tags.String() + "</head>" + rest
}
