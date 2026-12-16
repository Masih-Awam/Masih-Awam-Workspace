package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

// NexusLinkStore persists each Workspace user's link to their Masih Awam (Nexus) account.
type NexusLinkStore interface {
	NexusLinkByUser(ctx context.Context, userID string) (*domain.NexusLink, error)
	SaveNexusLink(ctx context.Context, l *domain.NexusLink) error
	SaveNexusLinkIfGeneration(ctx context.Context, expectedGen int64, l *domain.NexusLink) error
	AdvanceNexusLinkGeneration(ctx context.Context, userID string) (int64, error)
	CompareAndSwapNexusLink(ctx context.Context, expectedVersion int64, l *domain.NexusLink) error
	DeleteNexusLink(ctx context.Context, userID string) error
}

const (
	aiTxCookie = "mawam_ai_tx"
	aiTxPath   = "/api/v1/ai"
	aiTxTTL    = 10 * time.Minute
	// chatApp is the Workspace's context in the Nexus chatbot.
	chatApp = "workspace"
	// refreshMargin refreshes an access token a little before it expires.
	refreshMargin = 30 * time.Second
	maxChatBody   = 20 * 1024 * 1024
)

var (
	errNotConnected = errors.New("assistant not connected")
	errNoAssistant  = errors.New("assistant not configured")
)

// assistant is the Workspace side of the Nexus chatbot. Each user links their own Masih Awam account; the tokens
// stay on this server, sealed, and the browser only ever talks to the Workspace.
type assistant struct {
	client *nexus.Client
	links  NexusLinkStore
	sealer *nexus.Sealer
	now    func() time.Time
	// One refresh at a time per user: Nexus rotates refresh tokens and treats a reused one as stolen.
	locks sync.Map
}

func newAssistant(client *nexus.Client, links NexusLinkStore, secret string) (*assistant, error) {
	sealer, err := nexus.NewSealer(secret)
	if err != nil {
		return nil, err
	}
	return &assistant{client: client, links: links, sealer: sealer, now: time.Now}, nil
}

func (a *assistant) lock(userID string) func() {
	m, _ := a.locks.LoadOrStore(userID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (a *assistant) sealLink(userID string, who nexus.Identity, t nexus.Tokens) (*domain.NexusLink, error) {
	access, err := a.sealer.Seal(t.Access)
	if err != nil {
		return nil, err
	}
	refresh, err := a.sealer.Seal(t.Refresh)
	if err != nil {
		return nil, err
	}
	return &domain.NexusLink{
		UserID: userID, Subject: who.Subject, Email: who.Email,
		AccessSealed: access, RefreshSealed: refresh, AccessExpiresAt: t.Expiry,
	}, nil
}

func (a *assistant) saveIfGeneration(ctx context.Context, expectedGen int64, userID string, who nexus.Identity, t nexus.Tokens) error {
	link, err := a.sealLink(userID, who, t)
	if err != nil {
		return err
	}
	return a.links.SaveNexusLinkIfGeneration(ctx, expectedGen, link)
}

// access returns a usable access token for the user, refreshing it when it is (about to be) expired or when force
// is set. A link Nexus no longer accepts is forgotten, so the person is asked to connect again.
func (a *assistant) access(ctx context.Context, userID string, force bool) (string, error) {
	unlock := a.lock(userID)
	defer unlock()
	link, err := a.links.NexusLinkByUser(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", errNotConnected
	}
	if err != nil {
		return "", err
	}
	if !force && link.AccessExpiresAt.After(a.now().Add(refreshMargin)) {
		if token, err := a.sealer.Open(link.AccessSealed); err == nil {
			return token, nil
		}
	}
	refresh, err := a.sealer.Open(link.RefreshSealed)
	if err != nil {
		_ = a.links.DeleteNexusLink(ctx, userID)
		return "", errNotConnected
	}
	t, err := a.client.Refresh(ctx, refresh)
	if errors.Is(err, nexus.ErrUnauthorized) {
		_ = a.links.DeleteNexusLink(ctx, userID)
		return "", errNotConnected
	}
	if err != nil {
		return "", err
	}
	updated, err := a.sealLink(userID, nexus.Identity{Subject: link.Subject, Email: link.Email}, t)
	if err != nil {
		return "", err
	}
	if err := a.links.CompareAndSwapNexusLink(ctx, link.Version, updated); err != nil {
		// If a concurrent callback/disconnect mutated or removed the link, do not clobber it.
		if errors.Is(err, store.ErrNexusLinkConflict) {
			return "", errNotConnected
		}
		return "", err
	}
	return t.Access, nil
}

// call makes a Nexus API request as the user, retrying once with a fresh token if Nexus says the token is no good.
func (a *assistant) call(ctx context.Context, userID, method, path string, body []byte) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		token, err := a.access(ctx, userID, attempt > 0)
		if err != nil {
			return nil, err
		}
		resp, err := a.client.Call(ctx, method, path, token, body)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusUnauthorized || attempt > 0 {
			return resp, nil
		}
		_ = resp.Body.Close()
	}
}

// aiTx is the pending link, sealed into a short-lived cookie so the server keeps no state for it.
type aiTx struct {
	State      string    `json:"state"`
	Nonce      string    `json:"nonce"`
	Verifier   string    `json:"verifier"`
	ReturnTo   string    `json:"returnTo"`
	Generation int64     `json:"gen"`
	Expires    time.Time `json:"exp"`
}

// safeReturnPath only allows a path on this server, so the callback can never redirect elsewhere.
func safeReturnPath(raw string) string {
	if len(raw) > 512 || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n") {
		return "/projects"
	}
	if u, err := url.Parse(raw); err != nil || u.Host != "" || u.Scheme != "" {
		return "/projects"
	}
	return raw
}

func (s *server) requireAssistant(c *fiber.Ctx) (*domain.User, *assistant, bool, error) {
	user, ok, err := s.requireUser(c)
	if !ok {
		return nil, nil, false, err
	}
	ai := s.currentAI()
	if ai == nil {
		return nil, nil, false, assistantProblem(c, errNoAssistant)
	}
	return user, ai, true, nil
}

func assistantProblem(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errNoAssistant):
		return writeProblem(c, fiber.StatusServiceUnavailable, "assistant_not_configured", "The Masih Awam assistant is not set up on this Workspace.")
	case errors.Is(err, errNotConnected):
		return writeProblem(c, fiber.StatusConflict, "assistant_not_connected", "Connect your Masih Awam account to use the assistant.")
	case errors.Is(err, nexus.ErrUnavailable), errors.Is(err, nexus.ErrUnauthorized):
		slog.Warn("nexus request failed", "err", err)
		return writeProblem(c, fiber.StatusBadGateway, "assistant_unavailable", "Masih Awam is not reachable right now. Try again later.")
	default:
		return err
	}
}

func (s *server) aiStatusPayload(ctx context.Context, user *domain.User, ai *assistant) (fiber.Map, error) {
	if ai == nil {
		return fiber.Map{"configured": false, "connected": false}, nil
	}
	mode := ai.client.ConnectMode()
	base := fiber.Map{
		"configured":   true,
		"connected":    false,
		"connect_mode": mode,
		"nexus_url":    ai.client.PublicURL(),
		"client_id":    ai.client.ClientID(),
	}
	link, err := ai.links.NexusLinkByUser(ctx, user.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return base, nil
	}
	if err != nil {
		return nil, err
	}
	base["connected"] = true
	base["email"] = link.Email
	return base, nil
}

// aiStatus tells the app whether the assistant is set up and whether this user has connected their account.
func (s *server) aiStatus(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	payload, err := s.aiStatusPayload(c.UserContext(), user, s.currentAI())
	if err != nil {
		return err
	}
	return c.JSON(payload)
}

// aiConfigure updates and persists the Masih Awam Nexus server URL so SSO can be configured from the UI.
func (s *server) aiConfigure(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.NexusLinks == nil || s.opt.NexusSecret == "" {
		return writeProblem(c, fiber.StatusServiceUnavailable, "assistant_not_configured", "The Masih Awam assistant storage is not enabled on this server.")
	}
	var body struct {
		NexusURL string `json:"nexusUrl"`
		ClientID string `json:"clientId"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	cleanURL, err := nexus.ValidateURL(body.NexusURL)
	if err != nil {
		return writeValidationProblem(c, "validation_error", err.Error(), []ValidationError{
			{Pointer: "/nexusUrl", Detail: err.Error(), Code: "invalid_nexus_url"},
		})
	}
	clientID := strings.TrimSpace(body.ClientID)
	if clientID == "" {
		clientID = s.opt.NexusClientID
	}
	if clientID == "" {
		clientID = "workspace"
	}
	if len(clientID) > 120 || strings.ContainsAny(clientID, " \t\r\n") {
		return writeValidationProblem(c, "validation_error", "Client ID must be a single token under 120 characters.", []ValidationError{
			{Pointer: "/clientId", Detail: "Client ID must be a single token under 120 characters.", Code: "invalid_client_id"},
		})
	}
	redirectURI := s.opt.NexusRedirectURI
	if redirectURI == "" && s.origin != "" {
		redirectURI = s.origin + "/api/v1/ai/callback"
	}
	client := nexus.New(nexus.Config{
		PublicURL:    cleanURL,
		ClientID:     clientID,
		ClientSecret: s.opt.NexusClientSecret,
		RedirectURI:  redirectURI,
	})
	nextAI, err := newAssistant(client, s.opt.NexusLinks, s.opt.NexusSecret)
	if err != nil {
		return err
	}
	if prev := s.currentAI(); prev == nil || prev.client.PublicURL() != cleanURL || prev.client.ClientID() != clientID {
		_ = s.opt.NexusLinks.DeleteNexusLink(c.UserContext(), user.ID)
	}
	if err := nexus.SaveConfig(s.opt.NexusConfigFile, nexus.SavedConfig{URL: cleanURL, ClientID: clientID}); err != nil {
		return err
	}
	s.setAI(nextAI)
	payload, err := s.aiStatusPayload(c.UserContext(), user, nextAI)
	if err != nil {
		return err
	}
	return c.JSON(payload)
}

// aiConnect starts linking: it sends the browser to the Masih Awam sign-in (code + PKCE, state, nonce).
func (s *server) aiConnect(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	unlock := ai.lock(user.ID)
	gen, err := ai.links.AdvanceNexusLinkGeneration(c.UserContext(), user.ID)
	unlock()
	if err != nil {
		return err
	}
	state, err := security.RandomToken(24)
	if err != nil {
		return err
	}
	nonce, err := security.RandomToken(24)
	if err != nil {
		return err
	}
	verifier, err := security.RandomToken(32)
	if err != nil {
		return err
	}
	tx := aiTx{State: state, Nonce: nonce, Verifier: verifier, ReturnTo: safeReturnPath(c.Query("return_to")), Generation: gen, Expires: ai.now().Add(aiTxTTL)}
	raw, _ := json.Marshal(tx)
	sealed, err := ai.sealer.Seal(string(raw))
	if err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name: aiTxCookie, Value: sealed, Path: aiTxPath, Expires: tx.Expires,
		HTTPOnly: true, Secure: s.opt.SecureCookies, SameSite: "Lax",
	})
	sum := sha256.Sum256([]byte(verifier))
	return c.Redirect(ai.client.AuthorizeURL(state, nonce, base64.RawURLEncoding.EncodeToString(sum[:])), fiber.StatusSeeOther)
}

// aiCallback finishes linking: it checks the state, redeems the code server-side and stores the sealed tokens.
func (s *server) aiCallback(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	raw, openErr := ai.sealer.Open(c.Cookies(aiTxCookie))
	s.clearCookie(c, aiTxCookie, aiTxPath)
	var tx aiTx
	if openErr != nil || json.Unmarshal([]byte(raw), &tx) != nil || ai.now().After(tx.Expires) ||
		!security.EqualHashes(security.HashToken(tx.State), security.HashToken(c.Query("state"))) {
		return writeProblem(c, fiber.StatusBadRequest, "link_expired", "This connection attempt has expired. Start again from the Workspace.")
	}
	code := c.Query("code")
	if code == "" {
		// The person cancelled at Masih Awam: go back without a link.
		return c.Redirect(tx.ReturnTo, fiber.StatusSeeOther)
	}
	ctx := c.UserContext()
	tokens, who, err := ai.client.Exchange(ctx, code, tx.Verifier, tx.Nonce)
	if err != nil {
		if errors.Is(err, nexus.ErrIDToken) || errors.Is(err, nexus.ErrUnauthorized) {
			slog.Warn("nexus link refused", "err", err)
			return writeProblem(c, fiber.StatusBadGateway, "link_failed", "The connection could not be completed. Start again from the Workspace.")
		}
		return assistantProblem(c, err)
	}
	unlock := ai.lock(user.ID)
	err = ai.saveIfGeneration(ctx, tx.Generation, user.ID, who, tokens)
	unlock()
	if errors.Is(err, store.ErrNexusLinkConflict) {
		if revokeErr := ai.client.Revoke(ctx, tokens.Refresh); revokeErr != nil {
			slog.Warn("revoking stale nexus callback token failed", "err", revokeErr)
		}
		return writeProblem(c, fiber.StatusConflict, "link_stale", "This connection attempt was superseded by a newer sign-in or disconnect. Start again from the Workspace.")
	}
	if err != nil {
		return err
	}
	return c.Redirect(tx.ReturnTo, fiber.StatusSeeOther)
}

// aiDisconnect revokes the link at Nexus (best effort) and forgets it here.
func (s *server) aiDisconnect(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	ctx := c.UserContext()
	unlock := ai.lock(user.ID)
	defer unlock()
	if link, err := ai.links.NexusLinkByUser(ctx, user.ID); err == nil {
		if refresh, err := ai.sealer.Open(link.RefreshSealed); err == nil {
			if err := ai.client.Revoke(ctx, refresh); err != nil {
				slog.Warn("revoking the nexus link failed", "err", err)
			}
		}
	}
	if err := ai.links.DeleteNexusLink(ctx, user.ID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// relay copies a Nexus JSON answer (or its RFC 9457 problem) back to the browser.
func relay(c *fiber.Ctx, resp *http.Response) error {
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return assistantProblem(c, nexus.ErrUnavailable)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		c.Set("Content-Type", ct)
	}
	if resp.StatusCode >= 400 {
		body = withLocalTrace(c, body)
	}
	return c.Status(resp.StatusCode).Send(body)
}

// withLocalTrace keeps an upstream problem body verbatim (its code and detail are the causal error) and only adds
// the trace and request ids this Workspace knows when the upstream did not provide them. A body that is not a JSON
// object is returned untouched.
func withLocalTrace(c *fiber.Ctx, body []byte) []byte {
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil || obj == nil {
		return body
	}
	changed := false
	if traceID, _ := c.Locals(localTraceID).(string); traceID != "" {
		if v, _ := obj["traceId"].(string); v == "" {
			obj["traceId"] = traceID
			changed = true
		}
	}
	if reqID, _ := c.Locals(localRequestID).(string); reqID != "" {
		if v, _ := obj["requestId"].(string); v == "" {
			obj["requestId"] = reqID
			changed = true
		}
	}
	if !changed {
		return body
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}

func (s *server) aiConversations(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	resp, err := ai.call(c.UserContext(), user.ID, http.MethodGet, "/api/v1/chat/conversations?app="+chatApp, nil)
	if err != nil {
		return assistantProblem(c, err)
	}
	return relay(c, resp)
}

func validConversationID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil && len(id) == 36
}

var (
	traceparentRE = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$`)
	traceIDRE     = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)
)

func ensureTraceContext(c *fiber.Ctx, base context.Context) (context.Context, string, string) {
	rawTP := strings.ToLower(strings.TrimSpace(c.Get("traceparent")))
	traceID := ""
	flags := "01"
	if m := traceparentRE.FindStringSubmatch(rawTP); len(m) == 4 && strings.Trim(m[1], "0") != "" && strings.Trim(m[2], "0") != "" {
		traceID = m[1]
		flags = m[3]
	} else {
		traceID = randomHex(16)
	}
	tp := "00-" + traceID + "-" + randomHex(8) + "-" + flags
	reqID := strings.TrimSpace(c.Get("X-Request-Id"))
	if reqID == "" || len(reqID) > 128 || strings.ContainsAny(reqID, "\r\n\t") {
		reqID = uuid.NewString()
	}
	c.Set("traceparent", tp)
	c.Set("X-Request-Id", reqID)
	return nexus.WithTraceContext(base, tp, reqID), traceID, reqID
}

func (s *server) aiConversation(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	id := c.Params("id")
	if !validConversationID(id) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Conversation not found.")
	}
	method := http.MethodGet
	if c.Method() == fiber.MethodDelete {
		method = http.MethodDelete
	}
	resp, err := ai.call(c.UserContext(), user.ID, method, "/api/v1/chat/conversations/"+id, nil)
	if err != nil {
		return assistantProblem(c, err)
	}
	if resp.StatusCode == http.StatusNoContent {
		_ = resp.Body.Close()
		return c.SendStatus(fiber.StatusNoContent)
	}
	return relay(c, resp)
}

// aiSpec relays a planner conversation's spec (GET) or approves its current phase (POST .../approve).
func (s *server) aiSpec(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	id := c.Params("id")
	if !validConversationID(id) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Conversation not found.")
	}
	method, path, body := http.MethodGet, "/api/v1/chat/conversations/"+id+"/spec", []byte(nil)
	switch c.Method() {
	case fiber.MethodPut:
		if len(c.Body()) > 200*1024 {
			return writeProblem(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", "The spec is too long.")
		}
		method = http.MethodPut
		body = append([]byte(nil), c.Body()...)
	case fiber.MethodPost:
		method, path, body = http.MethodPost, path+"/approve", []byte("{}")
	}
	ctx, traceID, reqID := ensureTraceContext(c, c.UserContext())
	resp, err := ai.call(ctx, user.ID, method, path, body)
	if err != nil {
		slog.Warn("ai_spec_relay_failed", "trace_id", traceID, "request_id", reqID, "conversation_id", id, "method", method, "err", err)
		return assistantProblem(c, err)
	}
	slog.Info("ai_spec_relay", "trace_id", traceID, "request_id", reqID, "conversation_id", id, "method", method, "status_code", resp.StatusCode)
	return relay(c, resp)
}

func (s *server) aiTrace(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	traceParam := strings.TrimSpace(c.Params("traceId"))
	if !traceIDRE.MatchString(traceParam) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Trace not found.")
	}
	ctx, traceID, reqID := ensureTraceContext(c, c.UserContext())
	resp, err := ai.call(ctx, user.ID, http.MethodGet, "/api/v1/chat/traces/"+traceParam, nil)
	if err != nil {
		slog.Warn("ai_trace_lookup_failed", "trace_id", traceID, "request_id", reqID, "lookup_trace_id", traceParam, "err", err)
		return assistantProblem(c, err)
	}
	return relay(c, resp)
}

// validBuildRequest reports whether a build request has the shape of one screen of a plan: a plan object and a screen
// number within the most screens a plan has. Nexus checks the plan itself; this only keeps what is not a build request
// from being forwarded as one.
func validBuildRequest(raw json.RawMessage) bool {
	var b struct {
		Plan   map[string]json.RawMessage `json:"plan"`
		Screen *int                       `json:"screen"`
	}
	if err := json.Unmarshal(raw, &b); err != nil || b.Plan == nil || b.Screen == nil {
		return false
	}
	return *b.Screen >= 0 && *b.Screen < 14
}

// aiMessage sends the person's message to Nexus as the Workspace app and streams the reply (server-sent events)
// straight through to the browser.
func (s *server) aiMessage(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	if len(c.Body()) > maxChatBody {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", "The message is too long.")
	}
	var in struct {
		ConversationID string `json:"conversation_id"`
		Content        string `json:"content"`
		// Mode and project are what the chat is about (chosen on the assistant's start screen).
		Mode                string   `json:"mode"`
		ProjectID           string   `json:"project_id"`
		ReferenceProjectIDs []string `json:"reference_project_ids"`
		Action              string   `json:"action"`
		ValidationIssues    []string `json:"validation_issues"`
		// Build asks for one screen of an approved plan (the plan comes from the person's library, never from Nexus).
		Build json.RawMessage `json:"build"`
		// ContinuationCheckpoint is the dependency group the Workspace acknowledged; forwarded untouched.
		ContinuationCheckpoint *struct {
			PlanID            string   `json:"plan_id"`
			CompletedRouteIDs []string `json:"completed_route_ids"`
		} `json:"continuation_checkpoint"`
		Attachments []struct {
			Name     string `json:"name"`
			MimeType string `json:"mimeType"`
			Data     string `json:"data"`
		} `json:"attachments"`
	}
	if err := json.Unmarshal(c.Body(), &in); err != nil ||
		(strings.TrimSpace(in.Content) == "" && in.Action == "" && len(in.Build) == 0 && len(in.Attachments) == 0) ||
		(in.ConversationID != "" && !validConversationID(in.ConversationID)) {
		return writeProblem(c, fiber.StatusUnprocessableEntity, "validation_error", "Write a message first.")
	}
	out := map[string]any{"app": chatApp}
	if strings.TrimSpace(in.Content) != "" {
		out["content"] = in.Content
	}
	if len(in.Attachments) > 0 {
		out["attachments"] = in.Attachments
	}
	if in.Action != "" {
		if in.Action != "approve_handoff" && in.Action != "fix_validation" && in.Action != "continue_without_molab" {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "validation_error", "Unknown assistant action.")
		}
		out["action"] = in.Action
	}
	if len(in.ValidationIssues) > 0 {
		out["validation_issues"] = in.ValidationIssues
	}
	if len(in.Build) > 0 {
		if !validBuildRequest(in.Build) {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "validation_error", "That is not a screen of a plan.")
		}
		out["build"] = in.Build
	}
	if in.ContinuationCheckpoint != nil {
		out["continuation_checkpoint"] = in.ContinuationCheckpoint
	}
	if in.ConversationID != "" {
		out["conversation_id"] = in.ConversationID
	}
	if in.Mode != "" {
		if _, ok := projectKindForMode[in.Mode]; !ok {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "validation_error", "Choose what to do first.")
		}
	}
	if in.ProjectID != "" {
		if !domain.ValidProjectID(in.ProjectID) {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "validation_error", "Choose a valid project first.")
		}
		if ok, err := s.requireProjects(c); !ok {
			return err
		}
		project, err := s.opt.Projects.ProjectByID(c.UserContext(), in.ProjectID)
		if errors.Is(err, domain.ErrNotFound) {
			return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
		}
		if err != nil {
			return err
		}
		snapshot, err := snapshotFor(project, in.Mode)
		if errors.Is(err, errWrongProjectKind) {
			return writeProblem(c, fiber.StatusUnprocessableEntity, "wrong_project", "That project is not one this mode works on.")
		}
		if err != nil {
			return err
		}
		s.attachRetainedSymbols(c.UserContext(), user.ID, project, snapshot, in.ValidationIssues)
		// The screens go with every message (always current); project binds new conversations,
		// and planner/chat mode can be toggled per-turn (except internal build/fix actions).
		out["snapshot"] = snapshot
		if in.ConversationID == "" {
			out["project"] = map[string]string{"id": project.ID, "name": project.Name}
		}
		if in.Action != "fix_validation" && in.Action != "approve_handoff" && len(in.Build) == 0 {
			if in.ConversationID == "" && in.Mode != "" {
				out["mode"] = in.Mode
			} else if in.Mode == modePlanner || in.Mode == modeChat {
				out["mode"] = in.Mode
			}
		}
	} else if in.Action != "fix_validation" && in.Action != "approve_handoff" && len(in.Build) == 0 && (in.Mode == modePlanner || in.Mode == modeChat || (in.Mode != "" && in.ConversationID == "")) {
		out["mode"] = in.Mode
	}
	if len(in.ReferenceProjectIDs) > 0 {
		if ok, err := s.requireProjects(c); !ok {
			return err
		}
		seen := map[string]bool{in.ProjectID: true}
		var validRefIDs []string
		var refSnapshots []*referenceSnapshot
		for _, refID := range in.ReferenceProjectIDs {
			if len(validRefIDs) >= 5 {
				break
			}
			if !domain.ValidProjectID(refID) {
				return writeProblem(c, fiber.StatusUnprocessableEntity, "validation_error", "Invalid reference project ID.")
			}
			if seen[refID] {
				continue
			}
			seen[refID] = true
			refProj, err := s.opt.Projects.ProjectByID(c.UserContext(), refID)
			if errors.Is(err, domain.ErrNotFound) {
				return writeProblem(c, fiber.StatusNotFound, "not_found", "Referenced project not found.")
			}
			if err != nil {
				return err
			}
			refSnap, err := referenceSnapshotFor(refProj)
			if err != nil {
				return err
			}
			validRefIDs = append(validRefIDs, refID)
			refSnapshots = append(refSnapshots, refSnap)
		}
		if len(validRefIDs) > 0 {
			out["reference_project_ids"] = validRefIDs
			out["reference_snapshots"] = refSnapshots
		}
	}
	payload, _ := json.Marshal(out)

	// The stream outlives this handler (fasthttp writes it afterwards), so it gets its own deadline.
	startedAt := time.Now()
	tracedBase, traceID, reqID := ensureTraceContext(c, context.Background())
	ctx, cancel := context.WithTimeout(tracedBase, 10*time.Minute)
	resp, err := ai.call(ctx, user.ID, http.MethodPost, "/api/v2/chat/messages", payload)
	if err != nil {
		cancel()
		slog.Warn("ai_message_relay_failed", "trace_id", traceID, "request_id", reqID, "conversation_id", in.ConversationID, "project_id", in.ProjectID, "action", in.Action, "err", err)
		return assistantProblem(c, err)
	}
	slog.Info("ai_message_relay", "trace_id", traceID, "request_id", reqID, "conversation_id", in.ConversationID, "project_id", in.ProjectID, "action", in.Action, "status_code", resp.StatusCode, "duration_ms", time.Since(startedAt).Milliseconds())
	if resp.StatusCode != http.StatusOK {
		cancel()
		return relay(c, resp)
	}
	return relaySSE(c, resp, cancel)
}

func (s *server) aiConversationStream(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	id := c.Params("id")
	if !validConversationID(id) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Conversation not found.")
	}
	tracedBase, traceID, reqID := ensureTraceContext(c, context.Background())
	ctx, cancel := context.WithTimeout(tracedBase, 10*time.Minute)
	resp, err := ai.call(ctx, user.ID, http.MethodGet, "/api/v2/chat/conversations/"+id+"/stream", nil)
	if err != nil {
		cancel()
		slog.Warn("ai_stream_attach_failed", "trace_id", traceID, "request_id", reqID, "conversation_id", id, "err", err)
		return assistantProblem(c, err)
	}
	slog.Info("ai_stream_attach", "trace_id", traceID, "request_id", reqID, "conversation_id", id, "status_code", resp.StatusCode)
	if resp.StatusCode != http.StatusOK {
		cancel()
		return relay(c, resp)
	}
	return relaySSE(c, resp, cancel)
}

func (s *server) aiConversationStop(c *fiber.Ctx) error {
	user, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	id := c.Params("id")
	if !validConversationID(id) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Conversation not found.")
	}
	resp, err := ai.call(c.UserContext(), user.ID, http.MethodPost, "/api/v2/chat/conversations/"+id+"/stop", []byte("{}"))
	if err != nil {
		return assistantProblem(c, err)
	}
	return relay(c, resp)
}

func relaySSE(c *fiber.Ctx, resp *http.Response, cancel context.CancelFunc) error {
	c.Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Set("Cache-Control", "no-store")
	c.Set("X-Accel-Buffering", "no")
	traceID, _ := c.Locals(localTraceID).(string)
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer cancel()
		defer func() { _ = resp.Body.Close() }()
		buf := make([]byte, 4096)
		terminal := false
		var tail []byte // the end of the previous chunk, so a marker split across reads is still seen
		for {
			n, readErr := resp.Body.Read(buf)
			if n > 0 {
				window := append(tail, buf[:n]...)
				if hasTerminalEvent(window) {
					terminal = true
				}
				tail = append(tail[:0], window[max(0, len(window)-32):]...)
				if _, err := w.Write(buf[:n]); err != nil {
					return
				}
				if err := w.Flush(); err != nil {
					return
				}
			}
			if readErr != nil {
				// EOF without a terminal event is NOT a success: tell the client explicitly, with the trace id.
				if !terminal {
					slog.Warn("assistant stream ended without a terminal event", "event", "sse.interrupted", "trace_id", traceID)
					_, _ = w.WriteString(interruptedEvent(traceID))
					_ = w.Flush()
				}
				return
			}
		}
	})
	return nil
}

// hasTerminalEvent reports whether the bytes contain a terminal SSE event (`done` or `error`).
func hasTerminalEvent(b []byte) bool {
	return bytes.Contains(b, []byte(`"type":"done"`)) || bytes.Contains(b, []byte(`"type":"error"`))
}

// interruptedEvent is the typed terminal error sent when the upstream stream ends without one. HTTP headers were
// already sent, so the status cannot change; the event carries the same safe diagnostic semantics instead.
func interruptedEvent(traceID string) string {
	payload, _ := json.Marshal(map[string]any{
		"type":    "error",
		"code":    "upstream_stream_interrupted",
		"detail":  "The connection to Masih Awam ended before the build reported a result. Nothing was lost: reload to see the saved state, then resume explicitly.",
		"traceId": traceID,
	})
	return "data: " + string(payload) + "\n\n"
}
