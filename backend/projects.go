package backend

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/topi314/tint"

	"github.com/topi314/wrapped/internal/db/dbsqlc"
)

const (
	// idLength is long enough that nobody finds a project by trying, there are more than 10^17 ids.
	idLength = 10
	// idAlphabet leaves out what looks alike.
	idAlphabet    = "23456789abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"
	maxTitle      = 120
	maxPosterSize = 1 << 20
	defaultTitle  = "Wrapped"
)

func newID() string {
	id := make([]byte, 0, idLength)
	buf := make([]byte, 1)
	for len(id) < idLength {
		_, _ = rand.Read(buf)
		// Skipping the rest keeps every letter equally likely.
		if int(buf[0]) < 256-256%len(idAlphabet) {
			id = append(id, idAlphabet[int(buf[0])%len(idAlphabet)])
		}
	}
	return string(id)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func bearerToken(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token
}

// internalError logs an error the user can do nothing about.
func internalError(w http.ResponseWriter, r *http.Request, message string, err error) {
	slog.ErrorContext(r.Context(), message, slog.String("project_id", r.PathValue("project")), tint.Err(err))
	writeError(w, http.StatusInternalServerError, "Something went wrong, please try again")
}

// requireEditToken answers 404 unless the request has the secret of the edit link. It is the same answer as for a
// project that doesn't exist.
func (s *Server) requireEditToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash, err := s.Database.GetEditTokenHash(r.Context(), r.PathValue("project"))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			internalError(w, r, "failed to check an edit token", err)
			return
		}
		if err != nil || subtle.ConstantTimeCompare(hash, hashToken(bearerToken(r))) != 1 {
			writeError(w, http.StatusNotFound, "This edit link doesn't work. The wrapped was deleted or the link is incomplete.")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		admin := s.Config.Backend.AdminToken
		if admin == "" || subtle.ConstantTimeCompare(hashToken(admin), hashToken(bearerToken(r))) != 1 {
			writeError(w, http.StatusNotFound, "Not found")
			return
		}
		next(w, r)
	}
}

// parseDraft reports whether a draft is a project and returns its title. What is on the slides is up to the website.
func parseDraft(draft json.RawMessage) (string, bool) {
	var project struct {
		Title  string            `json:"title"`
		Slides []json.RawMessage `json:"slides"`
	}
	if err := json.Unmarshal(draft, &project); err != nil || project.Slides == nil {
		return "", false
	}
	title := strings.TrimSpace(project.Title)
	if title == "" {
		title = defaultTitle
	}
	if utf8.RuneCountInString(title) > maxTitle {
		title = string([]rune(title)[:maxTitle])
	}
	return title, true
}

// isBadText reports whether Postgres refused a draft because of a character it can't store in JSON, like a zero byte.
func isBadText(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "22P05" || pgErr.Code == "22P02" || pgErr.Code == "22021")
}

const (
	notAWrapped = "This is not a wrapped"
	badText     = "A text has a character that can't be saved"
	outdated    = "This wrapped was changed somewhere else in the meantime"
)

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	if !s.creates.allow(s.clientAddr(r)) {
		writeError(w, http.StatusTooManyRequests, "You saved a lot of new wrappeds, please try again later")
		return
	}
	var body struct {
		Draft json.RawMessage `json:"draft"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	title, ok := parseDraft(body.Draft)
	if !ok {
		writeError(w, http.StatusBadRequest, notAWrapped)
		return
	}
	id, token, err := s.insertProject(r.Context(), title, body.Draft)
	if isBadText(err) {
		writeError(w, http.StatusBadRequest, badText)
		return
	}
	if err != nil {
		internalError(w, r, "failed to create a project", err)
		return
	}
	slog.InfoContext(r.Context(), "project created", slog.String("project_id", id))
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "token": token, "version": 1})
}

// insertProject stores a new project and returns its id and the secret of its edit link.
func (s *Server) insertProject(ctx context.Context, title string, draft json.RawMessage) (string, string, error) {
	id, token := newID(), rand.Text()
	err := s.Database.CreateProject(ctx, dbsqlc.CreateProjectParams{
		ID:            id,
		EditTokenHash: hashToken(token),
		Title:         title,
		Draft:         draft,
	})
	return id, token, err
}

// createProject stores a draft that was made here.
func (s *Server) createProject(ctx context.Context, d draft) (string, string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return "", "", err
	}
	if len(raw) > maxBodySize {
		return "", "", userError{errors.New("this wrapped has too much text")}
	}
	title, _ := parseDraft(raw)
	return s.insertProject(ctx, title, raw)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	project, err := s.Database.GetProject(r.Context(), r.PathValue("project"))
	if err != nil {
		internalError(w, r, "failed to get a project", err)
		return
	}
	var publishedAt *time.Time
	if project.PublishedAt.Valid {
		publishedAt = &project.PublishedAt.Time
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":           project.ID,
		"draft":        json.RawMessage(project.Draft),
		"version":      project.Version,
		"published_at": publishedAt,
		"updated_at":   project.UpdatedAt.Time,
	})
}

func (s *Server) handleSaveProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int64           `json:"version"`
		Draft   json.RawMessage `json:"draft"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	title, ok := parseDraft(body.Draft)
	if !ok {
		writeError(w, http.StatusBadRequest, notAWrapped)
		return
	}
	version, err := s.Database.UpdateDraft(r.Context(), dbsqlc.UpdateDraftParams{
		ID:      r.PathValue("project"),
		Version: body.Version,
		Title:   title,
		Draft:   body.Draft,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, outdated)
		return
	}
	if isBadText(err) {
		writeError(w, http.StatusBadRequest, badText)
		return
	}
	if err != nil {
		internalError(w, r, "failed to save a project", err)
		return
	}
	s.events.publish(r.PathValue("project"), projectEvent{Version: version})
	writeJSON(w, http.StatusOK, map[string]int64{"version": version})
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("project")
	deleted, err := s.Database.DeleteProject(r.Context(), id)
	if err != nil {
		internalError(w, r, "failed to delete a project", err)
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	if err = s.Storage.DeleteProject(id); err != nil {
		// Nothing points to the files anymore, so for the user it is gone.
		slog.ErrorContext(r.Context(), "failed to delete the files of a project", slog.String("project_id", id), tint.Err(err))
	}
	s.events.publish(id, projectEvent{Deleted: true})
	slog.InfoContext(r.Context(), "project deleted", slog.String("project_id", id))
	w.WriteHeader(http.StatusNoContent)
}

// handlePublish makes the saved draft what everybody with the link sees. poster is the picture for link previews, in
// base64.
func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int64  `json:"version"`
		Poster  []byte `json:"poster"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if len(body.Poster) > maxPosterSize || (len(body.Poster) > 0 && http.DetectContentType(body.Poster) != "image/jpeg") {
		writeError(w, http.StatusBadRequest, "The preview picture has to be a JPEG of at most 1 MB")
		return
	}
	if len(body.Poster) == 0 {
		body.Poster = nil
	}
	publishedAt, err := s.Database.PublishProject(r.Context(), dbsqlc.PublishProjectParams{
		ID:      r.PathValue("project"),
		Version: body.Version,
		Poster:  body.Poster,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusConflict, outdated)
		return
	}
	if err != nil {
		internalError(w, r, "failed to publish a project", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]time.Time{"published_at": publishedAt.Time})
}

func (s *Server) handleUnpublish(w http.ResponseWriter, r *http.Request) {
	if err := s.Database.UnpublishProject(r.Context(), r.PathValue("project")); err != nil {
		internalError(w, r, "failed to unpublish a project", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
