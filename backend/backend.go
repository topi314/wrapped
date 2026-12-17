// Package backend serves the website and its API.
package backend

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/topi314/tint"

	"github.com/topi314/wrapped/internal/db"
	"github.com/topi314/wrapped/internal/otel"
	"github.com/topi314/wrapped/internal/storage"
)

type Server struct {
	Config   Config
	Version  string
	Commit   string
	Database *db.DB
	Storage  *storage.Storage

	server *http.Server
	ctx    context.Context
	cancel context.CancelFunc

	// creates and uploads limit how much one address can do.
	creates *limiter
	uploads *limiter
	// uploading makes uploads count their size one after another, so several at once can't exceed the limits together.
	uploading sync.Mutex

	catalog *Catalog
	events  *events
	// mcpCreates and mcpUploads are the limits for AIs. Hosted ones reach the server from a few addresses for everybody.
	mcpCreates  *limiter
	mcpUploads  *limiter
	uploadLinks *uploadLinks
	fetchClient *http.Client
	// fetchAnyPort lets the tests download from their own server.
	fetchAnyPort bool
	// stateKey encrypts the state of uploads through the MCP extension. A new one after a restart only makes those fail.
	stateKey [32]byte
}

func New(cfg Config, version string, commit string) (*Server, error) {
	publicURL, err := url.Parse(cfg.Backend.PublicURL)
	if err != nil || publicURL.Host == "" {
		return nil, fmt.Errorf("backend.public_url has to be a full address: %q", cfg.Backend.PublicURL)
	}
	cfg.Backend.PublicURL = strings.TrimSuffix(cfg.Backend.PublicURL, "/")

	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	files, err := storage.New(cfg.Backend.DataDir)
	if err != nil {
		return nil, err
	}
	database, err := db.New(cfg.Database)
	if err != nil {
		_ = files.Close()
		return nil, fmt.Errorf("failed to create database: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		Config:   cfg,
		Version:  version,
		Commit:   commit,
		Database: database,
		Storage:  files,
		ctx:      ctx,
		cancel:   cancel,
		creates:  newLimiter(cfg.Limits.ProjectsPerHour),
		uploads:  newLimiter(cfg.Limits.UploadsPerHour),

		catalog:     cat,
		events:      newEvents(),
		mcpCreates:  newLimiter(cfg.Limits.MCPProjectsPerHour),
		mcpUploads:  newLimiter(cfg.Limits.MCPUploadsPerHour),
		uploadLinks: newUploadLinks(),
		fetchClient: newFetchClient(false, nil),
	}
	_, _ = rand.Read(s.stateKey[:])
	return s, nil
}

// Start serves the website in the background. The channel gets an error when that stops by itself.
func (s *Server) Start() (<-chan error, error) {
	handler, err := s.routes()
	if err != nil {
		return nil, err
	}
	s.server = &http.Server{
		Addr:              s.Config.Backend.Address(),
		Handler:           otel.Handler(handler, "backend"),
		ReadHeaderTimeout: 10 * time.Second,
		// Songs may take a while on a slow connection.
		ReadTimeout: 5 * time.Minute,
		IdleTimeout: 2 * time.Minute,
	}
	// Listening here reports a port that is in use right away.
	listener, err := net.Listen("tcp", s.server.Addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen: %w", err)
	}
	slog.Info("backend listening", slog.String("addr", s.server.Addr), slog.String("public_url", s.Config.Backend.PublicURL))

	stopped := make(chan error, 1)
	go func() {
		if err := s.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			stopped <- err
		}
	}()
	go s.cleanupLoop()
	return stopped, nil
}

func (s *Server) cleanupLoop() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.cleanup(s.ctx, time.Now()); err != nil && s.ctx.Err() == nil {
			slog.Error("failed to clean up", tint.Err(err))
		}
		select {
		case <-ticker.C:
		case <-s.ctx.Done():
			return
		}
	}
}

// unusedAssetAge is how long an upload no project mentions is kept. Undo can bring one back while somebody is editing.
const unusedAssetAge = 48 * time.Hour

// cleanup deletes old drafts and the uploads nothing uses anymore.
func (s *Server) cleanup(ctx context.Context, now time.Time) error {
	s.creates.forget()
	s.uploads.forget()
	s.mcpCreates.forget()
	s.mcpUploads.forget()
	s.uploadLinks.forget(now)

	before := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
	var errs []error
	if days := s.Config.Limits.DraftDays; days > 0 {
		ids, err := s.Database.DeleteOldDrafts(ctx, before(now.AddDate(0, 0, -days)))
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to delete old drafts: %w", err))
		}
		for _, id := range ids {
			slog.InfoContext(ctx, "deleted an old draft", slog.String("project_id", id))
			errs = append(errs, s.Storage.DeleteProject(id))
		}
	}
	assets, err := s.Database.DeleteUnusedAssets(ctx, before(now.Add(-unusedAssetAge)))
	if err != nil {
		errs = append(errs, fmt.Errorf("failed to delete unused assets: %w", err))
	}
	for _, asset := range assets {
		errs = append(errs, s.Storage.Delete(asset.ProjectID, asset.ID))
	}
	return errors.Join(errs...)
}

func (s *Server) Close() {
	s.cancel()
	if s.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.server.Shutdown(ctx)
	}
	_ = s.Database.Close()
	_ = s.Storage.Close()
}
