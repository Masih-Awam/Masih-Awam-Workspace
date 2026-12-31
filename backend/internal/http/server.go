// Package httpapi binds the oidc service to Fiber: routes, the hosted login page, cookies, security headers,
// and the built Workspace SPA, so the whole product answers on one port and one origin.
package httpapi

import (
	"context"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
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
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidcclient"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdeps"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

//go:embed templates/*.html
var templateFS embed.FS

const (
	sessionCookie = "mawam_session"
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
	// MCPLimit caps /mcp requests per minute per client IP. Zero picks the default.
	MCPLimit int
	// TrustedProxies lists reverse-proxy IPs/CIDRs whose X-Forwarded-* headers are trusted.
	TrustedProxies []string
	// InstanceAdmins lists user IDs or emails allowed to mutate instance-global resources.
	InstanceAdmins []string
	// Sandbox holds the database connectors. Nil is treated as "not configured".
	Sandbox Sandbox
	// Projects holds the persisted workspace projects. Nil is treated as "not configured".
	Projects ProjectStore
	// Events broadcasts project changes to SSE subscribers. Nil creates an in-memory bus.
	Events *studio.EventBus
	// Migrations holds the persisted per-project migration journals. Nil is treated as "not configured".
	Migrations MigrationStore
	// QueryHistory holds the persisted per-project SQL console history. Nil is treated as "not configured".
	QueryHistory QueryHistoryStore
	// ProjectsDir is the directory on disk where per-project files and published artifacts live.
	ProjectsDir string
	// AdminBootstrapFile is deleted on the first successful sign-in so generated bootstrap
	// credentials remain single-use.
	AdminBootstrapFile string
	// OIDCRP is the Masih Awam Nexus OIDC Relying Party BFF client. When nil, it is initialized from env.
	OIDCRP *oidcclient.Client
	// GitHub is the optional GitHub App OAuth & source control service.
	GitHub *githubsvc.Service
	// Governance optionally overrides the default live-research governance service (used in tests).
	Governance *governance.Service
	// ProjectDeps optionally overrides the shared dependency graph service (used in tests/fixtures).
	ProjectDeps *projectdeps.Service
	// RuntimeIdentity, when set with RuntimeToken, enables the challenge-response
	// local identity probe used by desktop/runtime launch verification.
	RuntimeIdentity *launch.IdentityPayload
	RuntimeToken    string
	// RuntimeShutdown is invoked by the authenticated local shutdown endpoint.
	RuntimeShutdown func()
	// EventHeartbeat overrides the SSE visible heads heartbeat interval (default 20s).
	EventHeartbeat time.Duration
	// EventRevalidate overrides the SSE session/access revalidation interval (default 5s).
	EventRevalidate time.Duration
	// RuntimeProxyRequestLimitBytes and RuntimeProxyResponseLimitBytes bound the
	// generated-runtime proxy. Zero picks the production defaults.
	RuntimeProxyRequestLimitBytes  int64
	RuntimeProxyResponseLimitBytes int64
	// RuntimeProxyUpstreamTimeout bounds a single generated-runtime upstream request
	// (including stalled headers/body). Zero picks the 2 minute production default.
	RuntimeProxyUpstreamTimeout time.Duration
}

type server struct {
	svc    *oidc.Service
	oidcRP *oidcclient.Client
	opt    Options
	tpl    *template.Template
	// origin is scheme://host of the issuer, which is what a browser sends as Origin.
	origin string
	// publishLocks serializes concurrent 1-Click Publish / migration runs per project.
	publishMu    sync.Mutex
	publishLocks map[string]*sync.Mutex
	// uploadLocks serializes the pieces of one chunked asset upload (see assets_uploads.go), keyed by upload id.
	uploadLocks  sync.Map
	events       *studio.EventBus
	sourceFiles  *sourcefiles.Service
	projectDeps  *projectdeps.Service
	execBroker   *execbroker.Broker
	lspManager   *execbroker.LSPManager
	grants       *execbroker.GrantStore
	previewMgr   *execbroker.PreviewManager
	annotations  *execbroker.AnnotationStore
	mediaMgr     *execbroker.MediaManager
	artifacts    *execbroker.ArtifactRegistry
	verifySvc    *execbroker.VerifyService
	github       *githubsvc.Service
	githubGrants *execbroker.GitHubGrantStore
	governance   *governance.Service
	mcpHTTP      http.Handler
	deviceAuth   *oidcclient.DeviceManager
	// desktopProvisional maps an established browser credential to its stable
	// provisional desktop instance/generation before the companion cookie exists.
	desktopProvisional          map[string]provisionalDesktopBinding
	desktopGitHub               *desktopGitHubManager
	desktopSessions             *desktopSessionRegistry
	trustedProxies              []*net.IPNet
	runtimeProxyRequestLimit    int64
	runtimeProxyResponseLimit   int64
	runtimeProxyUpstreamTimeout time.Duration
	// deviceSessionMu is a short finalization/cancellation lock only; it is
	// never held across provider network I/O.
	deviceSessionMu sync.Mutex
	// desktopAuthTxMu serializes the final desktop GitHub handoff generation /
	// cancellation check + credential persistence and desktop session revocation.
	desktopAuthTxMu          sync.Mutex
	testDesktopAfterConsumed func()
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
	if opt.MCPLimit == 0 {
		opt.MCPLimit = 240
	}
	if len(opt.InstanceAdmins) == 0 {
		opt.InstanceAdmins = []string{config.DefaultAdminEmail}
	}
	if opt.RuntimeProxyRequestLimitBytes <= 0 {
		opt.RuntimeProxyRequestLimitBytes = maxRuntimeProxyRequestBodyBytes
	}
	if opt.RuntimeProxyResponseLimitBytes <= 0 {
		opt.RuntimeProxyResponseLimitBytes = maxRuntimeProxyResponseBodyBytes
	}
	if opt.RuntimeProxyUpstreamTimeout <= 0 {
		opt.RuntimeProxyUpstreamTimeout = 2 * time.Minute
	}
	if opt.Sandbox == nil {
		opt.Sandbox = sandbox.New("", "", "")
	}
	events := opt.Events
	if events == nil {
		events = studio.NewEventBus()
	}
	oidcRP := opt.OIDCRP
	if oidcRP == nil {
		oidcRP, _ = oidcclient.NewClient(oidcclient.LoadConfigFromEnv(svc.Issuer()), nil)
	}
	for _, warning := range oidcclient.LegacyEnvWarnings() {
		slog.Warn(warning)
	}
	var srcSvc *sourcefiles.Service
	var execBroker *execbroker.Broker
	var lspManager *execbroker.LSPManager
	var grants *execbroker.GrantStore
	var previewMgr *execbroker.PreviewManager
	var annotations *execbroker.AnnotationStore
	var mediaMgr *execbroker.MediaManager
	var artifactReg *execbroker.ArtifactRegistry
	var verifySvc *execbroker.VerifyService
	var githubGrants *execbroker.GitHubGrantStore
	projectDeps := opt.ProjectDeps
	if strings.TrimSpace(opt.ProjectsDir) != "" {
		srcSvc = sourcefiles.NewService(opt.ProjectsDir, events)
		if projectDeps == nil {
			projectDeps = projectdeps.NewService(srcSvc, opt.ProjectsDir)
		}
		execRoot := filepath.Join(opt.ProjectsDir, ".execbroker")
		execBroker = execbroker.NewBroker(srcSvc, execRoot)
		lspManager = execbroker.NewLSPManager(srcSvc, execRoot, execBroker.CacheCoordinator())
		previewMgr = execbroker.NewPreviewManager(srcSvc, execRoot, execBroker.CacheCoordinator())
		annotations = execbroker.NewAnnotationStore(execRoot)
		mediaMgr = execbroker.NewMediaManager(srcSvc, execRoot, execBroker.CacheCoordinator())
		artifactReg = execbroker.NewArtifactRegistry(srcSvc, execRoot, execbroker.DefaultArtifactPolicy())
		execBroker.SetArtifacts(artifactReg)
		verifySvc = execbroker.NewVerifyService(srcSvc, opt.ProjectsDir, execRoot, execBroker.CacheCoordinator())
		githubGrants = execbroker.NewGitHubGrantStore(execRoot)
		if opt.GitHub != nil {
			opt.GitHub.SetOnAuthRevoked(func(userID string) {
				githubGrants.RevokeByUser(userID, "github_auth_changed")
			})
		}
		grants = execbroker.NewGrantStore(execRoot, func(grantID string) {
			execBroker.CancelByGrant(grantID)
			lspManager.CloseByGrant(grantID)
			previewMgr.CloseByGrant(grantID)
			mediaMgr.CloseByGrant(grantID)
			verifySvc.CancelByGrant(grantID)
		})
		execBroker.SetGrants(grants)
		lspManager.SetGrants(grants)
		previewMgr.SetGrants(grants)
		mediaMgr.SetGrants(grants)
		verifySvc.SetGrants(grants)
	}
	if projectDeps != nil {
		if binder, ok := any(projectDeps).(interface{ SetEventBus(*studio.EventBus) }); ok {
			binder.SetEventBus(events)
		}
	}
	govSvc := opt.Governance
	if govSvc == nil {
		govSvc = governance.NewService(nil)
	}
	s := &server{
		svc:                         svc,
		oidcRP:                      oidcRP,
		opt:                         opt,
		tpl:                         template.Must(template.ParseFS(templateFS, "templates/*.html")),
		events:                      events,
		sourceFiles:                 srcSvc,
		projectDeps:                 projectDeps,
		execBroker:                  execBroker,
		lspManager:                  lspManager,
		grants:                      grants,
		previewMgr:                  previewMgr,
		annotations:                 annotations,
		mediaMgr:                    mediaMgr,
		artifacts:                   artifactReg,
		verifySvc:                   verifySvc,
		github:                      opt.GitHub,
		githubGrants:                githubGrants,
		governance:                  govSvc,
		deviceAuth:                  oidcclient.NewDeviceManager(oidcRP),
		desktopProvisional:          make(map[string]provisionalDesktopBinding),
		desktopGitHub:               newDesktopGitHubManager(),
		desktopSessions:             newDesktopSessionRegistry(),
		trustedProxies:              parseTrustedProxyNets(opt.TrustedProxies),
		runtimeProxyRequestLimit:    opt.RuntimeProxyRequestLimitBytes,
		runtimeProxyResponseLimit:   opt.RuntimeProxyResponseLimitBytes,
		runtimeProxyUpstreamTimeout: opt.RuntimeProxyUpstreamTimeout,
	}
	if opt.Projects != nil {
		s.mcpHTTP = mcpserver.NewStreamableHTTPHandler(mcpserver.Dependencies{
			Projects:            opt.Projects,
			Events:              events,
			ProjectsDir:         opt.ProjectsDir,
			SourceFiles:         srcSvc,
			ExecBroker:          execBroker,
			LSPManager:          lspManager,
			Grants:              grants,
			PreviewManager:      previewMgr,
			Annotations:         annotations,
			MediaManager:        mediaMgr,
			ArtifactRegistry:    artifactReg,
			VerifyService:       verifySvc,
			GitHub:              opt.GitHub,
			GitHubGrants:        githubGrants,
			Governance:          govSvc,
			EnforceGovernance:   true,
			Version:             buildinfo.Revision,
			Screenshot:          s.captureProjectScreenshot,
			ReferenceScreenshot: s.captureReferenceScreenshot,
			ReferenceInspect:    s.inspectReferenceURL,
			Publish:             s.runMCPPublish,
			AuditDependencies:   s.auditProjectDependencies,
			ProjectDeps:         projectDeps,
		})
	}
	if u, err := url.Parse(svc.Issuer()); err == nil {
		s.origin = u.Scheme + "://" + u.Host
	}

	app := fiber.New(fiber.Config{
		AppName:               "masih-awam-workspace",
		DisableStartupMessage: true,
		ServerHeader:          "",
		Immutable:             true,
		// Room for one single upload (maxAssetUploadBytes) and its multipart envelope. A video travels in pieces of
		// uploadChunkBytes, so no request needs more; a larger body is refused before it is read.
		BodyLimit: maxAssetUploadBytes + 1<<20,
		// Cookies are host-scoped and shared across ports: Workspace, Nexus, and Scores sealed
		// OIDC sessions + theme cookies commonly exceed fasthttp's 4 KiB default header buffer.
		ReadBufferSize:    64 << 10,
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
			KeyGenerator: func(c *fiber.Ctx) string { return s.clientIP(c) },
			LimitReached: func(c *fiber.Ctx) error {
				c.Set("Retry-After", "60")
				return fiber.NewError(fiber.StatusTooManyRequests, "too many requests")
			},
		})
	}

	s.registerRoutes(app, opt, byIP)

	// Last, so the API above always wins over a file or a client-side route of the same name.
	mountSPA(app, opt.WebDir, opt.WebFS)
	app.Hooks().OnShutdown(func() error {
		if closer, ok := opt.Sandbox.(interface{ Close(context.Context) error }); ok {
			closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if closeErr := closer.Close(closeCtx); closeErr != nil {
				slog.Warn("close sandbox dependency operations failed", "err", closeErr)
			}
		}
		if execBroker != nil {
			execBroker.Shutdown()
		}
		if lspManager != nil {
			lspManager.Shutdown()
		}
		if previewMgr != nil {
			previewMgr.Shutdown()
		}
		s.deviceAuth.Shutdown()
		events.Close()
		return nil
	})
	return app
}

// apiPrefixes never fall back to the SPA: a wrong API path must be a JSON 404, not an HTML page.
var apiPrefixes = []string{"/oidc", "/oauth", "/api", "/.well-known", "/healthz", "/openapi.json", "/docs", "/mcp"}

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
	// Scalar API Reference is version-pinned with SRI and loads its script/styles from jsDelivr.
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
func isLoopbackHTTPHost(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func parseStrictOrigin(raw string) (*url.URL, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 || strings.ContainsAny(trimmed, "\r\n\x00 \t") {
		return nil, false
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, false
	}
	if strings.ContainsAny(u.Host, "@?#") {
		return nil, false
	}
	return u, true
}

// canonicalOrigin is the single configured public issuer origin used for public links
// and injected browser bridge origins. It never reflects untrusted Host/forwarded headers.
func (s *server) canonicalOrigin(c *fiber.Ctx) string {
	if u, ok := parseStrictOrigin(s.origin); ok {
		return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	}
	if c == nil {
		return ""
	}
	return s.requestOrigin(c)
}

func (s *server) originAllowed(origin string) bool {
	u, ok := parseStrictOrigin(origin)
	if !ok {
		return false
	}
	issuer, okIssuer := parseStrictOrigin(s.origin)
	if !okIssuer {
		return false
	}
	if strings.EqualFold(u.Scheme, issuer.Scheme) && strings.EqualFold(u.Host, issuer.Host) {
		return true
	}
	// HTTP loopback aliases on the same port are allowed only for plain-HTTP
	// local/dev issuers. Production non-loopback origins are HTTPS (config validation
	// rejects non-loopback plain HTTP), so this cannot widen an HTTPS deployment.
	if strings.EqualFold(issuer.Scheme, "http") && u.Scheme == "http" &&
		u.Port() == issuer.Port() && isLoopbackHTTPHost(u.Hostname()) {
		return true
	}
	return false
}
