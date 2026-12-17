// Package httpapi binds the oidc service to Fiber: routes, the hosted login page, cookies, security headers,
// and the built Workspace SPA, so the whole product answers on one port and one origin.
package httpapi

import (
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

//go:embed templates/*.html
var templateFS embed.FS

const (
	sessionCookie = "mawam_session"
	csrfCookie    = "mawam_csrf"
)

// Options configures the HTTP layer.
type Options struct {
	SecureCookies bool
	// WebDir is the built SPA (apps/dist) on disk. When empty, WebFS is checked; if neither has index.html, serves API only.
	WebDir string
	// WebFS is an optional embedded filesystem containing the built SPA (index.html, assets/...).
	WebFS fs.FS
	// FrameAncestors optionally overrides the SPA CSP frame-ancestors directive (omits X-Frame-Options: DENY on SPA routes).
	FrameAncestors string
	// Requests per minute per client IP. Zero picks the default.
	LoginLimit  int
	TokenLimit  int
	DBTestLimit int
	// Reading and changing rows is what the Data tab does all day: it gets a roomier limit.
	DataLimit int
	// ProjectLimit caps requests to /api/projects* per minute per client IP. Zero picks the default.
	ProjectLimit int
	// Sandbox holds the database connectors. Nil is treated as "not configured".
	Sandbox Sandbox
	// Projects holds the persisted workspace projects. Nil is treated as "not configured".
	Projects ProjectStore
	// Migrations holds the persisted per-project migration journals. Nil is treated as "not configured".
	Migrations MigrationStore
	// QueryHistory holds the persisted per-project SQL console history. Nil is treated as "not configured".
	QueryHistory QueryHistoryStore
	// Candidates durably retains generated models that are not part of a saved project. Nil means not configured.
	Candidates CandidateStore
	// Documents keeps the research and plan documents the assistant wrote for each person, on this machine. Nil means not
	// configured.
	Documents DocumentStore
	// TraceEvents durably retains the Workspace-side stages of an assistant operation. Nil means not configured.
	TraceEvents TraceEventStore
	// ProjectsDir is the directory on disk where per-project files and published artifacts live.
	ProjectsDir string
	// Nexus is the Masih Awam assistant (Nexus chat over OIDC). Nil leaves the assistant off.
	Nexus *nexus.Client
	// NexusLinks stores each user's link to Nexus. Needed with Nexus.
	NexusLinks NexusLinkStore
	// NexusSecret is used to seal stored OAuth tokens at rest (auto-generated locally if no secret is configured).
	NexusSecret string
	// NexusConfigFile persists runtime-configured Nexus URL/client ID across restarts.
	NexusConfigFile   string
	NexusClientID     string
	NexusClientSecret string
	NexusRedirectURI  string
	// AdminBootstrapFile is deleted on the first successful sign-in so generated bootstrap
	// credentials remain single-use.
	AdminBootstrapFile string
}

type server struct {
	svc *oidc.Service
	opt Options
	tpl *template.Template
	// origin is scheme://host of the issuer, which is what a browser sends as Origin.
	origin string
	// ai is the Masih Awam assistant, or nil when it is not configured.
	aiMu sync.RWMutex
	ai   *assistant
	// publishLocks serializes concurrent 1-Click Publish / migration runs per project.
	publishMu    sync.Mutex
	publishLocks map[string]*sync.Mutex
	// uploadLocks serializes the pieces of one chunked asset upload (see assets_uploads.go), keyed by upload id.
	uploadLocks sync.Map
	// revisionMu serializes a project save with the staging of a candidate against that project, so a candidate is
	// bound to the revision it was checked against and a save cannot slip between the check and the write.
	revisionMu    sync.Mutex
	revisionLocks map[string]*sync.Mutex
}

func (s *server) currentAI() *assistant {
	s.aiMu.RLock()
	defer s.aiMu.RUnlock()
	return s.ai
}

func (s *server) setAI(ai *assistant) {
	s.aiMu.Lock()
	s.ai = ai
	s.aiMu.Unlock()
}

func (s *server) lockProjectRevision(projectID string) func() {
	s.revisionMu.Lock()
	if s.revisionLocks == nil {
		s.revisionLocks = make(map[string]*sync.Mutex)
	}
	l, ok := s.revisionLocks[projectID]
	if !ok {
		l = &sync.Mutex{}
		s.revisionLocks[projectID] = l
	}
	s.revisionMu.Unlock()
	l.Lock()
	return l.Unlock
}

func (s *server) lockProjectPublish(projectID string) func() {
	s.publishMu.Lock()
	if s.publishLocks == nil {
		s.publishLocks = make(map[string]*sync.Mutex)
	}
	mu := s.publishLocks[projectID]
	if mu == nil {
		mu = &sync.Mutex{}
		s.publishLocks[projectID] = mu
	}
	s.publishMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// New builds the Fiber app. There is deliberately no registration route.
func New(svc *oidc.Service, opt Options) *fiber.App {
	if opt.LoginLimit == 0 {
		opt.LoginLimit = 10
	}
	if opt.TokenLimit == 0 {
		opt.TokenLimit = 60
	}
	if opt.DBTestLimit == 0 {
		opt.DBTestLimit = 20
	}
	if opt.DataLimit == 0 {
		opt.DataLimit = 240
	}
	if opt.ProjectLimit == 0 {
		opt.ProjectLimit = 240
	}
	if opt.Sandbox == nil {
		opt.Sandbox = sandbox.New("", "", "")
	}
	s := &server{svc: svc, opt: opt, tpl: template.Must(template.ParseFS(templateFS, "templates/*.html"))}
	if u, err := url.Parse(svc.Issuer()); err == nil {
		s.origin = u.Scheme + "://" + u.Host
	}
	if opt.Nexus != nil && opt.NexusLinks != nil {
		ai, err := newAssistant(opt.Nexus, opt.NexusLinks, opt.NexusSecret)
		if err != nil {
			slog.Error("the Masih Awam assistant is off", "err", err)
		} else {
			s.ai = ai
		}
	}

	app := fiber.New(fiber.Config{
		AppName:               "masih-awam-workspace",
		DisableStartupMessage: true,
		ServerHeader:          "",
		Immutable:             true,
		// Room for one single upload (maxAssetUploadBytes) and its multipart envelope. A video travels in pieces of
		// uploadChunkBytes, so no request needs more; a larger body is refused before it is read.
		BodyLimit:         maxAssetUploadBytes + 1<<20,
		StreamRequestBody: true,
		// The upload handler reads the multipart body as a stream and writes the file itself. Left on, the server first
		// parses the whole form and spills what does not fit in memory to /tmp, which in the container is a 16 MB tmpfs:
		// a video over 16 MB failed there before the handler ran.
		DisablePreParseMultipartForm: true,
		ReadTimeout:                  10 * time.Second,
		WriteTimeout:                 10 * time.Minute,
		IdleTimeout:                  60 * time.Second,
		ErrorHandler:                 errorHandler,
	})

	app.Use(traceContext())
	app.Use(panicRecover())
	app.Use(securityHeaders(opt.SecureCookies, opt.FrameAncestors))
	app.Use(limitBody(defaultBodyLimit))

	byIP := func(max int) fiber.Handler {
		return limiter.New(limiter.Config{
			Max:          max,
			Expiration:   time.Minute,
			KeyGenerator: func(c *fiber.Ctx) string { return c.IP() },
			LimitReached: func(c *fiber.Ctx) error {
				c.Set("Retry-After", "60")
				return fiber.NewError(fiber.StatusTooManyRequests, "too many requests")
			},
		})
	}

	app.Get("/healthz", func(c *fiber.Ctx) error {
		c.Set("X-Source-Revision", buildinfo.Revision)
		return c.SendString("ok")
	})
	app.Get("/openapi.json", s.openapiSpec)
	app.Get("/docs", s.scalarDocs)
	app.Get("/.well-known/openid-configuration", s.discovery)
	app.Get("/oidc/jwks", s.jwks)
	app.Get("/oidc/authorize", s.authorize)
	app.Get("/oidc/logout", s.logout)
	app.Get("/oidc/login", s.loginPage)
	// One counter for both ways of submitting a password.
	loginLimit := byIP(opt.LoginLimit)
	app.Post("/oidc/login", loginLimit, s.loginSubmit)
	v1 := app.Group("/api/v1")
	// The origin check runs first so a forged cross-site request cannot burn the victim's attempt counter.
	v1.Get("/auth/status", s.apiAuthStatus)
	v1.Post("/auth/check-email", s.sameOriginJSON, loginLimit, s.apiCheckEmail)
	v1.Post("/auth/setup", s.sameOriginJSON, loginLimit, s.apiSetup)
	v1.Post("/login", s.sameOriginJSON, loginLimit, s.apiLogin)
	v1.Post("/logout", s.sameOriginJSON, s.apiLogout)
	v1.Get("/me", s.apiMe)
	v1.Post("/crypto", s.sameOriginJSON, byIP(opt.DataLimit), s.cryptoOp)
	v1.Get("/connectors", s.connectors)
	v1.Post("/connectors/:engine/install", s.sameOriginJSON, s.connectorInstall)
	v1.Post("/connectors/:engine/skip", s.sameOriginJSON, s.connectorSkip)
	v1.Get("/toolchains", s.listToolchains)
	v1.Post("/toolchains/:stack/install", s.sameOriginJSON, s.installToolchain)
	// A test makes the sandbox open a connection for the user, so it needs a session, the same-origin guard and a limit.
	v1.Post("/db/test", s.sameOriginJSON, byIP(opt.DBTestLimit), s.dbTest)
	projectLimit := byIP(opt.ProjectLimit)
	v1.Get("/preview/motion", s.motionPreview)
	v1.Get("/projects", s.listProjects)
	v1.Post("/projects", s.sameOriginJSON, projectLimit, s.createProject)
	v1.Get("/projects/:project", s.getProject)
	v1.Put("/projects/:project", s.sameOriginJSON, projectLimit, s.saveProject)
	v1.Delete("/projects/:project", s.sameOriginJSON, projectLimit, s.deleteProject)
	v1.Post("/projects/:project/assets", s.sameOriginMultipart, projectLimit, s.uploadProjectAsset)
	// Chunked, resumable upload for what does not fit in one short request (a video is up to 50 MiB).
	v1.Post("/projects/:project/assets/uploads", s.sameOriginJSON, projectLimit, s.createAssetUpload)
	v1.Head("/projects/:project/assets/uploads/:id", s.headAssetUpload)
	v1.Patch("/projects/:project/assets/uploads/:id", s.sameOriginMultipart, s.patchAssetUpload)
	v1.Delete("/projects/:project/assets/uploads/:id", s.sameOriginMultipart, s.deleteAssetUpload)
	v1.Get("/projects/:project/assets/:file", s.getProjectAsset)
	v1.Delete("/projects/:project/assets/:file", s.sameOriginMultipart, projectLimit, s.deleteProjectAsset)
	v1.Get("/projects/:project/migrations", s.listMigrations)
	v1.Post("/projects/:project/publish", s.sameOriginJSON, projectLimit, s.publishProject)
	v1.Post("/projects/:project/codegen", s.sameOriginJSON, projectLimit, s.runCodegen)
	v1.Get("/projects/:project/codegen/latest", s.getLatestCodegen)
	v1.Get("/projects/:project/codegen/download", s.downloadCodegen)
	v1.Post("/projects/:project/runtime/start", s.sameOriginJSON, projectLimit, s.startRuntime)
	v1.Post("/projects/:project/runtime/stop", s.sameOriginJSON, projectLimit, s.stopRuntime)
	v1.Get("/projects/:project/runtime/status", s.getRuntimeStatus)
	v1.Get("/runtimes", s.listRuntimeStatuses)
	v1.All("/runtime/:project", runtimeIsolationMiddleware, s.proxyRuntime)
	v1.All("/runtime/:project/*", runtimeIsolationMiddleware, s.proxyRuntime)
	v1.Post("/projects/:project/tests/run", s.sameOriginJSON, projectLimit, s.runGeneratedTests)
	v1.Post("/projects/:project/migrations/:migration/rollback", s.sameOriginJSON, projectLimit, s.rollbackMigration)
	v1.Put("/projects/:project/connection", s.sameOriginJSON, s.saveConnection)
	v1.Get("/projects/:project/connection", s.connection)
	v1.Delete("/projects/:project/connection", s.sameOriginJSON, s.deleteConnection)
	v1.Post("/projects/:project/data", s.sameOriginJSON, byIP(opt.DataLimit), s.data)
	v1.Post("/projects/:project/query", s.sameOriginJSON, byIP(opt.DataLimit), s.executeQuery)
	v1.Get("/projects/:project/query/history", s.listQueryHistory)
	v1.Delete("/projects/:project/query/history", s.sameOriginJSON, s.clearQueryHistory)
	v1.Put("/projects/:project/assistant-candidate", s.sameOriginJSON, s.putCandidate)
	v1.Get("/projects/:project/assistant-candidate", s.getCandidate)
	v1.Get("/projects/:project/revision", s.projectRevisionHandler)
	v1.Get("/documents", s.listDocuments)
	v1.Put("/documents", s.sameOriginJSON, s.putDocument)
	v1.Get("/documents/:id", s.getDocument)
	v1.Delete("/documents/:id", s.sameOriginJSON, s.deleteDocument)
	v1.Delete("/projects/:project/assistant-candidate/:id", s.sameOriginJSON, s.deleteCandidate)
	// The Masih Awam assistant: each user links their own Masih Awam account; chat goes through this server.
	v1.Post("/ai/trace-events", s.sameOriginJSON, s.postTraceEvents)
	v1.Get("/ai/trace-events/:trace", s.getTraceEvents)
	v1.Get("/ai/status", s.aiStatus)
	v1.Put("/ai/config", s.sameOriginJSON, s.aiConfigure)
	v1.Get("/ai/design-systems/:id/image", s.designSystemImage)
	v1.Get("/ai/connect", s.aiConnect)
	v1.Post("/ai/connect/device", s.sameOriginJSON, byIP(opt.DataLimit), s.aiDeviceStart)
	v1.Post("/ai/connect/device/poll", s.sameOriginJSON, byIP(opt.DataLimit), s.aiDevicePoll)
	v1.Get("/ai/callback", s.aiCallback)
	v1.Post("/ai/disconnect", s.sameOriginJSON, s.aiDisconnect)
	v1.Get("/ai/conversations", s.aiConversations)
	v1.Get("/ai/conversations/:id", s.aiConversation)
	v1.Get("/ai/conversations/:id/stream", s.aiConversationStream)
	v1.Post("/ai/conversations/:id/stop", s.sameOriginJSON, s.aiConversationStop)
	v1.Post("/ai/conversations/:id/verification", s.sameOriginJSON, s.aiSubmitVerification)
	v1.Delete("/ai/conversations/:id", s.sameOriginJSON, s.aiConversation)
	v1.Get("/ai/conversations/:id/spec", s.aiSpec)
	v1.Put("/ai/conversations/:id/spec", s.sameOriginJSON, s.aiSpec)
	v1.Post("/ai/conversations/:id/spec/approve", s.sameOriginJSON, s.aiSpec)
	v1.Get("/ai/traces/:traceId", s.aiTrace)
	v1.Post("/ai/messages", s.sameOriginJSON, byIP(opt.DataLimit), s.aiMessage)
	app.Post("/oidc/token", byIP(opt.TokenLimit), s.token)
	app.Get("/oidc/userinfo", s.userinfo)
	app.Post("/oidc/userinfo", s.userinfo)

	// Last, so the API above always wins over a file or a client-side route of the same name.
	mountSPA(app, opt.WebDir, opt.WebFS)
	return app
}

// apiPrefixes never fall back to the SPA: a wrong API path must be a JSON 404, not an HTML page.
var apiPrefixes = []string{"/oidc", "/api", "/.well-known", "/healthz", "/openapi.json", "/docs"}

func isAPIPath(p string) bool {
	p = strings.ToLower(p)
	for _, prefix := range apiPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

// mountSPA serves the built React app from disk (WebDir) or an embedded filesystem (WebFS): real files as-is,
// and every other extension-less GET as index.html so client-side routes (/projects/123) survive a reload.
// A missing file (/assets/gone.js) stays a 404 rather than becoming an HTML page that the browser would choke on.
func mountSPA(app *fiber.App, dir string, embedded fs.FS) {
	if dir == "" {
		if embedded != nil {
			mountSPAFS(app, embedded)
		}
		return
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		slog.Warn("WEB_DIR is not a valid path; serving the API only", "dir", dir, "err", err)
		return
	}
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); err != nil {
		slog.Warn("no index.html in WEB_DIR; serving the API only. Build the app first: cd apps && npm run build", "dir", root)
		return
	}

	app.Static("/", root, fiber.Static{
		Index: "index.html",
		// No Compress: fasthttp caches compressed copies beside files; compression is left to the reverse proxy.
		// Vite fingerprints everything under /assets, so it can be cached forever; the entry page must always be re-checked.
		ModifyResponse: func(c *fiber.Ctx) error {
			if strings.HasPrefix(c.Path(), "/assets/") {
				c.Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Set("Cache-Control", "no-cache")
			}
			return nil
		},
	})
	app.Use(func(c *fiber.Ctx) error {
		p := c.Path()
		if (c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead) || isAPIPath(p) || path.Ext(p) != "" {
			return c.Next()
		}
		c.Set("Cache-Control", "no-cache")
		return c.SendFile(index, false)
	})
}

func mountSPAFS(app *fiber.App, webFS fs.FS) {
	if f, err := webFS.Open("index.html"); err != nil {
		slog.Warn("embedded web UI has no index.html; serving the API only")
		return
	} else {
		_ = f.Close()
	}

	app.Use(func(c *fiber.Ctx) error {
		if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
			return c.Next()
		}
		p := c.Path()
		if isAPIPath(p) {
			return c.Next()
		}
		rel := strings.TrimPrefix(path.Clean("/"+p), "/")
		if rel == "" {
			rel = "index.html"
		}
		if info, err := fs.Stat(webFS, rel); err == nil && !info.IsDir() {
			data, readErr := fs.ReadFile(webFS, rel)
			if readErr == nil {
				ct := mime.TypeByExtension(path.Ext(rel))
				if ct == "" {
					ct = "application/octet-stream"
				}
				c.Set("Content-Type", ct)
				if strings.HasPrefix(p, "/assets/") {
					c.Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					c.Set("Cache-Control", "no-cache")
				}
				return c.Status(fiber.StatusOK).Send(data)
			}
		}
		if path.Ext(p) != "" {
			return c.Next()
		}
		indexData, err := fs.ReadFile(webFS, "index.html")
		if err != nil {
			return c.Next()
		}
		c.Set("Content-Type", "text/html; charset=utf-8")
		c.Set("Cache-Control", "no-cache")
		return c.Status(fiber.StatusOK).Send(indexData)
	})
}

const (
	// The hosted login and token pages run no script and load nothing.
	idpCSP = "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'"
	// The SPA: its own scripts only (no eval, no inline script), Google Fonts, and https/wss for the services a
	// user wires into a flow. Radix and Tailwind set inline styles, hence style-src 'unsafe-inline'.
	spaCSP = "default-src 'self'; script-src 'self'; " +
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; " +
		"img-src 'self' data: blob: https:; connect-src 'self' https: wss: http://localhost:* http://127.0.0.1:*; " +
		"frame-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"
	// Scalar API Reference loads its script and styles from jsDelivr.
	docsCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net; " +
		"style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net https://fonts.googleapis.com; " +
		"font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: https:; " +
		"connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"
	// /api/runtime/:project/* is scoped to backend API proxy traffic. Applying `sandbox allow-scripts`
	// (without `allow-same-origin` or `allow-forms`) and `form-action 'none'` forces any HTML or
	// active document returned by a generated backend into an opaque `null` origin so it cannot
	// execute with Workspace privileges, while JSON API fetch() calls from clients are unaffected.
	// Ref: https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/sandbox
	runtimeCSP = "sandbox allow-scripts; form-action 'none'; " +
		"default-src 'none'; " +
		"script-src 'unsafe-inline' https: data: blob:; " +
		"style-src 'unsafe-inline' https: data: blob:; " +
		"font-src data: blob: https:; " +
		"img-src data: blob: https:; " +
		"media-src data: blob: https:; " +
		"worker-src blob: data:; " +
		"connect-src 'none'; " +
		"frame-src data: blob: https:; frame-ancestors 'self'; object-src 'none'; base-uri 'none'"
)

func applyRuntimeIsolation(c *fiber.Ctx) {
	c.Set("X-Frame-Options", "SAMEORIGIN")
	c.Set("Content-Security-Policy", runtimeCSP)
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
}

func runtimeIsolationMiddleware(c *fiber.Ctx) error {
	applyRuntimeIsolation(c)
	return c.Next()
}

func securityHeaders(secure bool, frameAncestors string) fiber.Handler {
	customSpaCSP := ""
	if fa := strings.TrimSpace(frameAncestors); fa != "" && !strings.ContainsAny(fa, ";\r\n") {
		customSpaCSP = strings.Replace(spaCSP, "frame-ancestors 'none'", "frame-ancestors "+fa, 1)
	}
	return func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if secure {
			c.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		// Canonicalize path to lowercase to match Fiber's default case-insensitive router.
		path := strings.ToLower(c.Path())
		if path == "/docs" {
			c.Set("X-Frame-Options", "DENY")
			c.Set("Content-Security-Policy", docsCSP)
			c.Set("Cache-Control", "no-store")
			c.Set("Pragma", "no-cache")
		} else if strings.HasPrefix(path, "/api/v1/runtime/") {
			applyRuntimeIsolation(c)
		} else if isAPIPath(path) {
			c.Set("X-Frame-Options", "DENY")
			c.Set("Content-Security-Policy", idpCSP)
			c.Set("Cache-Control", "no-store")
			c.Set("Pragma", "no-cache")
		} else if customSpaCSP != "" {
			c.Set("Content-Security-Policy", customSpaCSP)
		} else {
			c.Set("X-Frame-Options", "DENY")
			c.Set("Content-Security-Policy", spaCSP)
		}
		return c.Next()
	}
}

func errorHandler(c *fiber.Ctx, err error) error {
	status, code, detail := classifyError(err)
	if status >= 500 {
		fields := append([]any{"path", c.Path(), "method", c.Method(), "status", status, "err", err}, traceLogFields(c)...)
		if stack, ok := c.Locals(localPanicStack).(string); ok && stack != "" {
			fields = append(fields, "stack", stack)
		}
		slog.Error("request failed", fields...)
	}
	return writeProblem(c, status, code, detail)
}

// originAllowed reports whether a browser Origin may call the API: the issuer's own origin, or, when the issuer is
// plain http (a development or private-network deployment), the same port on a loopback name. Loopback is reachable
// only from the machine itself, so it widens nothing for other hosts. An https issuer never allows it.
func (s *server) originAllowed(origin string) bool {
	if origin == s.origin {
		return true
	}
	issuer, err := url.Parse(s.origin)
	if err != nil || issuer.Scheme != "http" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.Port() != issuer.Port() {
		return false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
