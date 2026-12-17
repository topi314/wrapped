package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/topi314/tint"

	"github.com/topi314/wrapped/internal/db/dbsqlc"
)

// projectEvent tells open editors that a project changed. Deleted is set when it is gone.
type projectEvent struct {
	Version int64 `json:"version"`
	Deleted bool  `json:"deleted,omitempty"`
}

// events passes changes of projects to the editors that have them open. There is one server, so it lives in memory.
type events struct {
	mu       sync.Mutex
	watchers map[string]map[chan projectEvent]struct{}
}

func newEvents() *events {
	return &events{watchers: make(map[string]map[chan projectEvent]struct{})}
}

func (e *events) watch(project string) (chan projectEvent, func()) {
	// One is enough: an editor only needs the newest version.
	ch := make(chan projectEvent, 1)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.watchers[project] == nil {
		e.watchers[project] = make(map[chan projectEvent]struct{})
	}
	e.watchers[project][ch] = struct{}{}
	return ch, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.watchers[project], ch)
		if len(e.watchers[project]) == 0 {
			delete(e.watchers, project)
		}
	}
}

func (e *events) publish(project string, event projectEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for ch := range e.watchers[project] {
		// An older event that wasn't sent yet is replaced.
		select {
		case <-ch:
		default:
		}
		ch <- event
	}
}

// errProjectGone means that a project was deleted while it was being changed.
var errProjectGone = errors.New("this wrapped doesn't exist anymore")

// changeProject changes the draft of a project. The row stays locked meanwhile, so that changes from the editor and
// from AIs happen one after another and none is lost. It returns the new version.
func (s *Server) changeProject(ctx context.Context, project string, change func(d draft, c *checker) error) (int64, error) {
	var version int64
	err := s.Database.InTx(ctx, func(q *dbsqlc.Queries) error {
		row, err := q.GetDraftForUpdate(ctx, project)
		if errors.Is(err, pgx.ErrNoRows) {
			return errProjectGone
		}
		if err != nil {
			return fmt.Errorf("failed to load the draft: %w", err)
		}
		d, err := parseStoredDraft(row.Draft)
		if err != nil {
			return fmt.Errorf("failed to read the draft: %w", err)
		}
		ids, err := q.ListAssets(ctx, project)
		if err != nil {
			return fmt.Errorf("failed to list the assets: %w", err)
		}
		c := &checker{cat: s.catalog, assets: make(map[string]bool, len(ids))}
		for _, id := range ids {
			c.assets[id] = true
		}
		if err = change(d, c); err != nil {
			return err
		}
		if len(d.slides()) > s.catalog.MaxSlides {
			return fmt.Errorf("a wrapped can have at most %d slides", s.catalog.MaxSlides)
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return err
		}
		if len(raw) > maxBodySize {
			return errors.New("this wrapped has too much text")
		}
		title, _ := parseDraft(raw)
		version, err = q.ReplaceDraft(ctx, dbsqlc.ReplaceDraftParams{ID: project, Title: title, Draft: raw})
		return err
	})
	if err != nil {
		return 0, err
	}
	s.events.publish(project, projectEvent{Version: version})
	return version, nil
}

// handleEvents sends the version of a project whenever it changes, as server-sent events. The first one is sent right
// away, so an editor notices what it missed while it wasn't connected.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	ch, stop := s.events.watch(project)
	defer stop()
	version, err := s.Database.GetVersion(r.Context(), project)
	if err != nil {
		internalError(w, r, "failed to get the version of a project", err)
		return
	}

	rc := http.NewResponseController(w)
	// The read timeout of the server would end the stream after a few minutes.
	if err = rc.SetReadDeadline(time.Time{}); err != nil {
		slog.DebugContext(r.Context(), "events can't turn off the read deadline", tint.Err(err))
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(event projectEvent) bool {
		data, _ := json.Marshal(event)
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !send(projectEvent{Version: version}) {
		return
	}
	// Proxies close connections that are quiet for too long.
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case event := <-ch:
			if !send(event) || event.Deleted {
				return
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		}
	}
}
