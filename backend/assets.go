package backend

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/topi314/tint"

	"github.com/topi314/wrapped/internal/db/dbsqlc"
	"github.com/topi314/wrapped/internal/storage"
)

// assetID is how the website names files. The browser picks the random part, so a project keeps the same names whether
// it is saved online or not.
var assetID = regexp.MustCompile(`^(photo|song)-[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// The types of files that are accepted. SVG isn't, because it can contain scripts.
var (
	imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true}
	audioTypes = map[string]bool{"audio/mpeg": true, "audio/wav": true, "audio/ogg": true, "audio/flac": true, "audio/mp4": true, "audio/aac": true, "audio/webm": true}
)

// detectType tells what a file is from its first bytes, whatever the browser says.
func detectType(head []byte, audio bool) string {
	found := http.DetectContentType(head)
	if !audio {
		return found
	}
	switch {
	case len(head) > 4 && string(head[:4]) == "fLaC":
		return "audio/flac"
	case len(head) > 12 && string(head[4:8]) == "ftyp":
		return "audio/mp4"
	// AAC and MP3 without tags start with a frame. The layer tells them apart, it is always zero for AAC.
	case len(head) > 2 && head[0] == 0xff && head[1]&0xf6 == 0xf0:
		return "audio/aac"
	case len(head) > 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0:
		return "audio/mpeg"
	}
	switch found {
	case "audio/wave":
		return "audio/wav"
	case "application/ogg":
		return "audio/ogg"
	case "video/webm":
		return "audio/webm"
	}
	return found
}

// readWholeUpload reads what is left of an upload after it was answered, for example because the file is there already.
// Otherwise the connection is closed while the browser is still sending, and it never shows the answer.
func (s *Server) readWholeUpload(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := r.Body
		next(w, r)
		// Browsers check the size themselves, so anything much larger isn't worth reading.
		_, _ = io.Copy(io.Discard, io.LimitReader(body, 2*max(s.Config.Limits.AudioSize, s.Config.Limits.ImageSize)<<20))
	}
}

func (s *Server) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	project, id := r.PathValue("project"), r.PathValue("asset")
	if !assetID.MatchString(id) {
		writeError(w, http.StatusBadRequest, "Invalid file name")
		return
	}
	if _, err := s.Database.GetAsset(ctx, dbsqlc.GetAssetParams{ProjectID: project, ID: id}); err == nil {
		// A file never changes, so it doesn't have to be uploaded twice.
		w.WriteHeader(http.StatusNoContent)
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		internalError(w, r, "failed to look for an asset", err)
		return
	}
	if !s.uploads.allow(s.clientAddr(r)) {
		writeError(w, http.StatusTooManyRequests, "You uploaded a lot of files, please try again later")
		return
	}
	body := bufio.NewReader(http.MaxBytesReader(w, r.Body, s.Config.Limits.AudioSize<<20+1))
	if _, err := s.storeAsset(ctx, project, id, body, r.ContentLength); err != nil {
		writeUploadError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// uploadProblem is a reason to refuse a file that the uploader can do something about.
type uploadProblem struct {
	status  int
	message string
}

func (p *uploadProblem) Error() string { return p.message }

func writeUploadError(w http.ResponseWriter, r *http.Request, err error) {
	var problem *uploadProblem
	if errors.As(err, &problem) {
		writeError(w, problem.status, problem.message)
		return
	}
	if r.Context().Err() == nil {
		internalError(w, r, "failed to store an asset", err)
	}
}

// fileKind returns what a file is from its first bytes: photo, song, or empty for anything else.
func fileKind(body *bufio.Reader) string {
	head, _ := body.Peek(512)
	if imageTypes[detectType(head, false)] {
		return "photo"
	}
	if audioTypes[detectType(head, true)] {
		return "song"
	}
	return ""
}

// newAssetID names a file like the website does.
func newAssetID(kind string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%s-%x-%x-%x-%x-%x", kind, b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// storeAsset saves a picture or song of a project, whose kind the start of its id tells. length is its size when it is
// known in advance, otherwise -1. Reasons to refuse it are an *uploadProblem.
func (s *Server) storeAsset(ctx context.Context, project string, id string, body *bufio.Reader, length int64) (string, error) {
	limit, types, name := s.Config.Limits.ImageSize<<20, imageTypes, "picture"
	audio := strings.HasPrefix(id, "song-")
	if audio {
		limit, types, name = s.Config.Limits.AudioSize<<20, audioTypes, "song"
	}
	tooLarge := &uploadProblem{http.StatusRequestEntityTooLarge, fmt.Sprintf("This %s is too large, it can have at most %d MB", name, limit>>20)}
	if length > limit {
		return "", tooLarge
	}
	head, _ := body.Peek(512)
	mime := detectType(head, audio)
	if !types[mime] {
		return "", &uploadProblem{http.StatusUnsupportedMediaType, "This type of " + name + " isn't supported"}
	}

	// Files only count once they are complete, so this is checked again below.
	if message, err := s.noRoom(ctx, project, max(length, 0)); err != nil {
		return "", fmt.Errorf("failed to check the size of a project: %w", err)
	} else if message != "" {
		return "", &uploadProblem{http.StatusInsufficientStorage, message}
	}
	size, err := s.Storage.Save(project, id, body, limit)
	var maxBytesErr *http.MaxBytesError
	if errors.Is(err, storage.ErrTooLarge) || errors.As(err, &maxBytesErr) {
		return "", tooLarge
	}
	if err != nil {
		return "", err
	}

	s.uploading.Lock()
	defer s.uploading.Unlock()
	message, err := s.noRoom(ctx, project, size)
	if err == nil && message == "" {
		if err = s.Database.AddAsset(ctx, dbsqlc.AddAssetParams{ProjectID: project, ID: id, Mime: mime, Size: size}); err == nil {
			return mime, nil
		}
	}
	if deleteErr := s.Storage.Delete(project, id); deleteErr != nil {
		slog.ErrorContext(ctx, "failed to delete a refused asset", slog.String("project_id", project), tint.Err(deleteErr))
	}
	if err != nil {
		return "", fmt.Errorf("failed to save an asset: %w", err)
	}
	return "", &uploadProblem{http.StatusInsufficientStorage, message}
}

// noRoom returns why a file of size bytes doesn't fit, or an empty string when it does.
func (s *Server) noRoom(ctx context.Context, project string, size int64) (string, error) {
	used, err := s.Database.ProjectSize(ctx, project)
	if err != nil {
		return "", err
	}
	if used+size > s.Config.Limits.ProjectSize<<20 {
		return "This wrapped has no room for more files, use fewer or smaller ones", nil
	}
	total, err := s.Database.TotalSize(ctx)
	if err != nil {
		return "", err
	}
	if total+size > s.Config.Limits.TotalSize<<20 {
		slog.WarnContext(ctx, "limits.total_size is reached, uploads are refused", slog.Int64("total", total))
		return "The server is full right now. Your wrapped is still in this browser, and you can export it as a file.", nil
	}
	return "", nil
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	project, id := r.PathValue("project"), r.PathValue("asset")
	asset, err := s.Database.GetAsset(r.Context(), dbsqlc.GetAssetParams{ProjectID: project, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	if err != nil {
		internalError(w, r, "failed to get an asset", err)
		return
	}
	file, err := s.Storage.Open(project, id)
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	if err != nil {
		internalError(w, r, "failed to open an asset", err)
		return
	}
	defer file.Close()

	h := w.Header()
	h.Set("Content-Type", asset.Mime)
	// Only for a day, so that a takedown reaches everybody.
	h.Set("Cache-Control", "public, max-age=86400, immutable")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	http.ServeContent(w, r, "", asset.CreatedAt.Time, file)
}
