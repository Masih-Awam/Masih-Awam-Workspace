package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

const (
	defaultEventHeartbeat  = 20 * time.Second
	defaultEventRevalidate = 5 * time.Second
)

type streamCredentials struct {
	session string
	sso     string
	browser string
	desktop string
}

type projectHeadSnapshot struct {
	version    int64
	revision   int64
	treeDigest string
	resources  map[string]string
}

func eventTimestamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func (s *server) eventHeartbeatInterval() time.Duration {
	if s.opt.EventHeartbeat > 0 {
		return s.opt.EventHeartbeat
	}
	return defaultEventHeartbeat
}

func (s *server) eventRevalidateInterval() time.Duration {
	if s.opt.EventRevalidate > 0 {
		return s.opt.EventRevalidate
	}
	return defaultEventRevalidate
}

func captureStreamCredentials(c *fiber.Ctx) streamCredentials {
	return streamCredentials{
		session: strings.Clone(c.Cookies(sessionCookie)),
		sso:     strings.Clone(c.Cookies(ssoSessionCookie)),
		browser: strings.Clone(c.Cookies(deviceBrowserCookie)),
		desktop: strings.Clone(c.Cookies(desktopInstanceCookie)),
	}
}

func (s *server) openStreamSSOSession(raw, browserRaw string) (oidcclient.AuthSession, bool) {
	if raw == "" || s.oidcRP == nil {
		return oidcclient.AuthSession{}, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return oidcclient.AuthSession{}, false
	}
	var sess oidcclient.AuthSession
	if err := json.Unmarshal(plain, &sess); err != nil {
		return oidcclient.AuthSession{}, false
	}
	if !s.validSSOSession(&sess) {
		return oidcclient.AuthSession{}, false
	}
	browserID, ok := s.decodeDeviceBrowserCredential(browserRaw)
	if !ok || browserID != sess.BrowserID {
		return oidcclient.AuthSession{}, false
	}
	return sess, true
}

func (s *server) openStreamDesktopCreds(raw string) (desktopInstanceCreds, bool) {
	if raw == "" || s.oidcRP == nil {
		return desktopInstanceCreds{}, false
	}
	plain, err := s.oidcRP.Open(raw)
	if err != nil {
		return desktopInstanceCreds{}, false
	}
	var payload desktopInstanceCreds
	if err := json.Unmarshal(plain, &payload); err != nil {
		return desktopInstanceCreds{}, false
	}
	if len(payload.InstanceID) < 32 || len(payload.Generation) < 32 {
		return desktopInstanceCreds{}, false
	}
	return payload, true
}

func (s *server) resolveStreamUser(ctx context.Context, creds streamCredentials) (*domain.User, error) {
	if sess, ok := s.openStreamSSOSession(creds.sso, creds.browser); ok {
		user := &domain.User{ID: sess.User.Sub, Email: sess.User.Email, Name: sess.User.Name}
		if binding := sess.Desktop; binding != nil {
			if binding.InstanceID == "" || binding.Generation == "" {
				return nil, domain.ErrNotFound
			}
			if creds.desktop != "" {
				dc, ok := s.openStreamDesktopCreds(creds.desktop)
				if !ok || dc.InstanceID != binding.InstanceID || dc.Generation != binding.Generation {
					return nil, domain.ErrNotFound
				}
			}
			if !s.desktopSessions.isActive(binding.InstanceID, binding.Generation, githubsvc.HashSessionToken(creds.sso), user.ID) {
				return nil, domain.ErrNotFound
			}
		}
		return user, nil
	}

	sess, err := s.svc.SessionFor(ctx, creds.session)
	if err != nil {
		return nil, err
	}
	user, err := s.svc.UserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	if creds.desktop != "" {
		if dc, ok := s.openStreamDesktopCreds(creds.desktop); ok {
			sessHash := githubsvc.HashSessionToken(creds.session)
			if !s.desktopSessions.isActive(dc.InstanceID, dc.Generation, sessHash, user.ID) {
				return nil, domain.ErrNotFound
			}
		}
	}
	return user, nil
}

type streamHeadEvent struct {
	Type         string            `json:"type"`
	ProjectID    string            `json:"projectId,omitempty"`
	Version      int64             `json:"version,omitempty"`
	Revision     int64             `json:"revision"`
	ChangedPaths []string          `json:"changedPaths,omitempty"`
	Source       string            `json:"source"`
	Timestamp    string            `json:"timestamp"`
	Cursor       string            `json:"cursor,omitempty"`
	Epoch        string            `json:"epoch,omitempty"`
	Resource     string            `json:"resource,omitempty"`
	Fingerprint  string            `json:"fingerprint,omitempty"`
	Resources    map[string]string `json:"resources,omitempty"`
	TreeDigest   string            `json:"treeDigest"`
	Generation   int64             `json:"generation,omitempty"`
	Reset        bool              `json:"reset,omitempty"`
	Reason       string            `json:"reason,omitempty"`
}

func writeSSEFrame(w *bufio.Writer, evt studio.ProjectEvent) error {
	var payload []byte
	var err error
	switch evt.Type {
	case "connected", "resync_required", "heads":
		payload, err = json.Marshal(streamHeadEvent{
			Type:         evt.Type,
			ProjectID:    evt.ProjectID,
			Version:      evt.Version,
			Revision:     evt.Revision,
			ChangedPaths: evt.ChangedPaths,
			Source:       evt.Source,
			Timestamp:    evt.Timestamp,
			Cursor:       evt.Cursor,
			Epoch:        evt.Epoch,
			Resource:     evt.Resource,
			Fingerprint:  evt.Fingerprint,
			Resources:    evt.Resources,
			TreeDigest:   evt.TreeDigest,
			Generation:   evt.Generation,
			Reset:        evt.Reset,
			Reason:       evt.Reason,
		})
	default:
		payload, err = json.Marshal(evt)
	}
	if err != nil {
		return err
	}
	if evt.Cursor != "" {
		if _, err := fmt.Fprintf(w, "id: %s\n", evt.Cursor); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt.Type, payload); err != nil {
		return err
	}
	return w.Flush()
}

func cursorSequence(cursor string) uint64 {
	_, seq, ok := studio.ParseCursor(cursor)
	if !ok {
		return 0
	}
	return seq
}

func evaluateLastEventID(lastEventID, epoch string, currentSeq uint64) (reset bool, reason string) {
	lastEventID = strings.TrimSpace(lastEventID)
	if lastEventID == "" {
		return false, ""
	}
	gotEpoch, seq, ok := studio.ParseCursor(lastEventID)
	if !ok {
		return true, "invalid_cursor"
	}
	if gotEpoch != epoch {
		return true, "epoch_mismatch"
	}
	if seq > currentSeq {
		return true, "cursor_out_of_range"
	}
	if seq < currentSeq {
		return true, "gap"
	}
	return false, ""
}

func setSSEHeaders(c *fiber.Ctx) {
	c.Set(fiber.HeaderContentType, "text/event-stream; charset=utf-8")
	c.Set(fiber.HeaderCacheControl, "no-cache, no-transform")
	c.Set("X-Accel-Buffering", "no")
}

func (s *server) readProjectHeadSnapshot(ctx context.Context, id string) (projectHeadSnapshot, error) {
	p, err := s.opt.Projects.ProjectByID(ctx, id)
	if err != nil {
		return projectHeadSnapshot{}, err
	}
	version := int64(1)
	if doc, pErr := studio.ParseDocument(p.Data); pErr == nil {
		version = studio.VersionOf(doc)
	}
	head := projectHeadSnapshot{
		version:   version,
		resources: syncstate.Snapshot(s.opt.ProjectsDir, id),
	}
	if s.sourceFiles != nil {
		sh, hErr := s.sourceFiles.Head(ctx, id)
		if hErr != nil {
			return projectHeadSnapshot{}, hErr
		}
		head.revision = sh.Revision
		head.treeDigest = sh.TreeDigest
	}
	return head, nil
}

func (s *server) catalogGeneration() int64 {
	if s.opt.ProjectsDir == "" {
		return 0
	}
	marker, ok, err := store.ReadCatalogMarker(s.opt.ProjectsDir)
	if err != nil || !ok {
		return 0
	}
	return marker.Generation
}

func (s *server) publishCatalogEvent(source string) {
	if s.events == nil {
		return
	}
	if gen := s.catalogGeneration(); gen > 0 {
		s.events.PublishCatalogWithGeneration(source, gen)
		return
	}
	s.events.PublishCatalog(source)
}

func (s *server) projectHead(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.Projects == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	id := c.Params("project")
	if !domain.ValidProjectID(id) {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid project identifier.")
	}
	p, err := s.opt.Projects.ProjectByID(c.UserContext(), id)
	if err != nil {
		return projectError(c, err)
	}
	if !canAccessProject(user, p) {
		return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
	}
	snap, err := s.readProjectHeadSnapshot(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return projectError(c, err)
		}
		return writeProblem(c, fiber.StatusInternalServerError, "head_unavailable", "Failed to read the current project head.")
	}
	return c.JSON(fiber.Map{
		"projectId":  id,
		"version":    snap.version,
		"revision":   snap.revision,
		"treeDigest": snap.treeDigest,
		"resources":  snap.resources,
		"cursor":     s.events.CurrentCursor(),
		"epoch":      s.events.CurrentEpoch(),
	})
}

func (s *server) catalogEvents(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	creds := captureStreamCredentials(c)
	lastEventID := strings.TrimSpace(c.Get("Last-Event-ID"))
	helloEpoch := s.events.CurrentEpoch()
	helloCursor := s.events.CurrentCursor()
	helloSeq := cursorSequence(helloCursor)
	reset, resyncReason := evaluateLastEventID(lastEventID, helloEpoch, helloSeq)

	ch, unsub := s.events.SubscribeCatalog()
	generation := s.catalogGeneration()
	setSSEHeaders(c)

	c.Context().SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		defer unsub()

		connected := studio.ProjectEvent{
			Type:       "connected",
			Cursor:     helloCursor,
			Epoch:      helloEpoch,
			Generation: generation,
			Reset:      reset,
			Source:     "http",
			Timestamp:  eventTimestamp(),
		}
		if writeSSEFrame(w, connected) != nil {
			return
		}
		if resyncReason != "" {
			resync := studio.ProjectEvent{
				Type:       "resync_required",
				Cursor:     helloCursor,
				Epoch:      helloEpoch,
				Generation: generation,
				Reset:      true,
				Reason:     resyncReason,
				Source:     "http",
				Timestamp:  eventTimestamp(),
			}
			if writeSSEFrame(w, resync) != nil {
				return
			}
		}

		heartbeat := time.NewTicker(s.eventHeartbeatInterval())
		defer heartbeat.Stop()
		revalidate := time.NewTicker(s.eventRevalidateInterval())
		defer revalidate.Stop()

		for {
			select {
			case evt, ok := <-ch:
				if !ok {
					return
				}
				if writeSSEFrame(w, evt) != nil {
					return
				}
			case <-heartbeat.C:
				heads := studio.ProjectEvent{
					Type:       "heads",
					Cursor:     s.events.CurrentCursor(),
					Epoch:      s.events.CurrentEpoch(),
					Generation: s.catalogGeneration(),
					Source:     "http",
					Timestamp:  eventTimestamp(),
				}
				if writeSSEFrame(w, heads) != nil {
					return
				}
			case <-revalidate.C:
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_, err := s.resolveStreamUser(ctx, creds)
				cancel()
				if err != nil {
					return
				}
			}
		}
	}))
	return nil
}

// projectEventsStream is the project-scoped SSE loop used by events_handlers.go.
func (s *server) projectEventsStream(
	id string,
	creds streamCredentials,
	ch <-chan studio.ProjectEvent,
	unsub func(),
	head projectHeadSnapshot,
	helloCursor, helloEpoch string,
	reset bool,
	resyncReason string,
) fasthttp.StreamWriter {
	return func(w *bufio.Writer) {
		defer unsub()

		connected := studio.ProjectEvent{
			Type:       "connected",
			ProjectID:  id,
			Version:    head.version,
			Revision:   head.revision,
			TreeDigest: head.treeDigest,
			Resources:  head.resources,
			Cursor:     helloCursor,
			Epoch:      helloEpoch,
			Reset:      reset,
			Source:     "http",
			Timestamp:  eventTimestamp(),
		}
		if writeSSEFrame(w, connected) != nil {
			return
		}
		if resyncReason != "" {
			resync := studio.ProjectEvent{
				Type:       "resync_required",
				ProjectID:  id,
				Version:    head.version,
				Revision:   head.revision,
				TreeDigest: head.treeDigest,
				Resources:  head.resources,
				Cursor:     helloCursor,
				Epoch:      helloEpoch,
				Reset:      true,
				Reason:     resyncReason,
				Source:     "http",
				Timestamp:  eventTimestamp(),
			}
			if writeSSEFrame(w, resync) != nil {
				return
			}
		}

		heartbeat := time.NewTicker(s.eventHeartbeatInterval())
		defer heartbeat.Stop()
		revalidate := time.NewTicker(s.eventRevalidateInterval())
		defer revalidate.Stop()
		last := head

		for {
			select {
			case evt, ok := <-ch:
				if !ok {
					return
				}
				if writeSSEFrame(w, evt) != nil {
					return
				}
			case <-heartbeat.C:
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				snap, err := s.readProjectHeadSnapshot(ctx, id)
				cancel()
				if err != nil {
					if errors.Is(err, domain.ErrNotFound) {
						return
					}
				} else {
					last = snap
				}
				heads := studio.ProjectEvent{
					Type:       "heads",
					ProjectID:  id,
					Version:    last.version,
					Revision:   last.revision,
					TreeDigest: last.treeDigest,
					Resources:  last.resources,
					Cursor:     s.events.CurrentCursor(),
					Epoch:      s.events.CurrentEpoch(),
					Source:     "http",
					Timestamp:  eventTimestamp(),
				}
				if writeSSEFrame(w, heads) != nil {
					return
				}
			case <-revalidate.C:
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				currentUser, err := s.resolveStreamUser(ctx, creds)
				if err != nil {
					cancel()
					return
				}
				p, pErr := s.opt.Projects.ProjectByID(ctx, id)
				cancel()
				if pErr != nil || !canAccessProject(currentUser, p) {
					return
				}
			}
		}
	}
}
