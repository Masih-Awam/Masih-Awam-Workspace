package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

var (
	appRefMu       sync.RWMutex
	appRef         *application.App
	focusRequested atomic.Bool
)

func currentApp() *application.App {
	appRefMu.RLock()
	defer appRefMu.RUnlock()
	return appRef
}

func focusMainWindow() {
	app := currentApp()
	if app == nil {
		return
	}
	window, ok := app.Window.GetByName("main")
	if !ok || window == nil {
		// Second launch arrived during startup before the window was registered.
		// Focus once the native window has completed loading.
		focusRequested.Store(true)
		return
	}
	window.Show()
	window.UnMinimise()
	window.Focus()
}

func menuApplicationID(profileID string) string {
	clean := make([]rune, 0, len(profileID))
	for _, r := range profileID {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			clean = append(clean, r)
		} else if r >= 'A' && r <= 'Z' {
			clean = append(clean, r+('a'-'A'))
		}
	}
	if len(clean) == 0 {
		return "default"
	}
	return string(clean)
}

func newDesktopApplication(state *desktopState, paths config.XDGPaths, profileID string) *application.App {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	var app *application.App
	opts := application.Options{
		Name:        "Masih Awam Workspace",
		Description: "Masih Awam Workspace desktop application",
		Icon:        appIconPNG,
		Logger:      logger,
		LogLevel:    slog.LevelInfo,
		Assets: application.AssetOptions{
			Handler:        http.NotFoundHandler(),
			DisableLogging: true,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: paths.StateDir + string(os.PathSeparator) + "webview",
		},
		Linux: application.LinuxOptions{
			ProgramName:   "mawam-desktop",
			ApplicationID: "com.masihawam.workspace.p" + menuApplicationID(profileID),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.masihawam.workspace.desktop.p" + menuApplicationID(profileID),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				focusMainWindow()
			},
			ExitCode: 0,
		},
		RawMessageHandler: func(window application.Window, message string, originInfo *application.OriginInfo) {
			handleRawMessage(state, app, window, message, originInfo)
		},
		ShouldQuit: func() bool { return true },
		OnShutdown: func() {
			state.cleanup()
		},
	}
	app = application.New(opts)
	app.Menu.Set(buildApplicationMenu(state))
	appRefMu.Lock()
	appRef = app
	appRefMu.Unlock()
	return app
}

func handleRawMessage(state *desktopState, app *application.App, window application.Window, message string, originInfo *application.OriginInfo) {
	if app == nil || originInfo == nil || state == nil || state.origin == "" {
		return
	}
	// Linux uses a dedicated top-frame-only WebKit message channel with a
	// per-launch secret channel name; its Wails generic bridge is rejected.
	if runtime.GOOS == "linux" {
		return
	}
	if !state.nativeSecurityReady() || !nativeBridgeMessageAllowed(window, state) {
		slog.Warn("rejected desktop bridge message before native security was ready")
		return
	}
	if !bridgeOriginAllowed(state.origin, originInfo) {
		slog.Warn("rejected desktop bridge message from untrusted origin")
		return
	}
	target, ok := launch.ParseOpenExternalMessage(message, state.bridgeNonce)
	if !ok {
		return
	}
	if err := app.Browser.OpenURL(target); err != nil {
		slog.Warn("open external URL failed", "err", err)
	}
}

func bridgeOriginAllowed(expectedOrigin string, originInfo *application.OriginInfo) bool {
	if originInfo == nil {
		return false
	}
	return launch.BridgeMessageOriginAllowed(runtime.GOOS, expectedOrigin, originInfo.Origin, originInfo.TopOrigin, originInfo.IsMainFrame)
}

func desktopBridgeScript(nonce, origin, channel string) string {
	quotedNonce := jsString(nonce)
	quotedOrigin := jsString(origin)
	sendImpl := `try { if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.external) { window.webkit.messageHandlers.external.postMessage(msg); return; } } catch (e) {}
    try { if (window.chrome && window.chrome.webview && window.chrome.webview.postMessage) { window.chrome.webview.postMessage(msg); return; } } catch (e) {}`
	if channel != "" {
		quotedChannel := jsString(channel)
		sendImpl = `try { var handlers = window.webkit && window.webkit.messageHandlers; var h = handlers && handlers[` + quotedChannel + `]; if (h && typeof h.postMessage === "function") { h.postMessage(msg); } } catch (e) {}`
	}
	return `(function(){
  if (window.top !== window) return;
  var origin = ` + quotedOrigin + `;
  if (location.origin !== origin) return;
  if (location.pathname === ` + jsString(launch.DesktopBootstrapPath) + `) return;
  if (window.__mawamDesktop) return;
  try { window.name = "mawam-desktop"; } catch (e) {}
  var nonce = ` + quotedNonce + `;
  function send(msg) {
    ` + sendImpl + `
  }
  var api = Object.freeze({
    openExternal: function(url) {
      send("mawam-desktop:" + nonce + ":open-external:" + String(url));
    }
  });
  try {
    Object.defineProperty(window, "__mawamDesktop", { value: api, writable: false, configurable: false, enumerable: false });
  } catch (e) { window.__mawamDesktop = api; }
  function safeURL(raw) {
    try {
      var u = new URL(String(raw), location.href);
      if (u.origin === origin) return u;
      if (u.protocol === "http:" || u.protocol === "https:") return u;
    } catch (e) {}
    return null;
  }
  document.addEventListener("click", function(e) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    var el = e.target instanceof Element ? e.target : (e.target && e.target.parentElement);
    var anchor = el && el.closest ? el.closest("a[href]") : null;
    if (!anchor) return;
    var href = anchor.getAttribute("href");
    if (!href || href.charAt(0) === "#" || href.toLowerCase().indexOf("javascript:") === 0) return;
    if (anchor.hasAttribute("download") && (href.indexOf("blob:") === 0 || href.indexOf("data:") === 0)) return;
    var u = safeURL(href);
    if (!u) { e.preventDefault(); return; }
    if (u.origin === origin) {
      if (anchor.target && anchor.target.toLowerCase() === "_blank") {
        e.preventDefault();
        location.assign(u.href);
      }
      return;
    }
    e.preventDefault();
    api.openExternal(u.href);
  }, true);
  document.addEventListener("submit", function(e) {
    var form = e.target;
    if (!form || !form.getAttribute) return;
    var action = form.getAttribute("action");
    if (!action) return;
    var u = safeURL(action);
    if (!u || u.origin !== origin) e.preventDefault();
  }, true);
  window.open = function(raw) {
    if (!raw) return null;
    var u = safeURL(raw);
    if (!u) return null;
    if (u.origin === origin) { location.assign(u.href); return null; }
    api.openExternal(u.href);
    return null;
  };
})();`
}

func jsString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(s) + `"`
}

func onWindowNavigationFinished(window *application.WebviewWindow, state *desktopState, app *application.App) {
	if window == nil || state == nil || state.failure() != nil {
		return
	}
	if !state.nativeSecurityReady() {
		if !state.claimBootstrapInstallation() {
			return
		}
		// The initial document is the inert bootstrap page. Never inject the
		// privileged bridge there; install and verify the native policy first,
		// then transition to the real Studio URL.
		if err := installNativeSecurity(window, state, app); err != nil {
			failWindowSecurity(window, state, fmt.Errorf("install native WebView security: %w", err))
			return
		}
		if err := verifyNativeSecurity(window, state); err != nil {
			failWindowSecurity(window, state, fmt.Errorf("verify native WebView security: %w", err))
			return
		}
		if state.studioURL == "" || !launch.IsTrustedMainFrameURL(state.origin, state.studioURL) {
			failWindowSecurity(window, state, fmt.Errorf("refusing to load invalid Studio URL %q", state.studioURL))
			return
		}
		state.markNativeSecurityReady()
		window.SetURL(state.studioURL)
		if focusRequested.Swap(false) {
			focusMainWindow()
		}
		return
	}
	if err := nativeVerifyAndInject(window, state); err != nil {
		slog.Debug("desktop bridge injection skipped for untrusted or loading frame", "err", err)
	}
}

func failWindowSecurity(window *application.WebviewWindow, state *desktopState, err error) {
	slog.Error("desktop native security failed; closing window fail-closed", "err", err)
	state.fail(err)
	if window != nil {
		window.Close()
	}
}

func createMainWindow(app *application.App, state *desktopState, windowURL string, inst launch.Instance) *application.WebviewWindow {
	permissions := map[application.PermissionType]application.Permission{
		application.PermissionMicrophone:    application.PermissionDeny,
		application.PermissionCamera:        application.PermissionDeny,
		application.PermissionGeolocation:   application.PermissionDeny,
		application.PermissionNotifications: application.PermissionDeny,
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                   "main",
		Title:                  "Masih Awam Workspace",
		Width:                  1280,
		Height:                 860,
		MinWidth:               900,
		MinHeight:              600,
		URL:                    windowURL,
		InitialPosition:        application.WindowCentered,
		BackgroundColour:       application.NewRGB(11, 12, 14),
		DevToolsEnabled:        false,
		EnableFileDrop:         false,
		OpenInspectorOnStartup: false,
		AllowSimpleEventEmit:   false,
		UseApplicationMenu:     true,
		Permissions:            permissions,
		Mac: application.MacWindow{
			TitleBar: application.MacTitleBarDefault,
		},
		Windows: application.WindowsWindow{Theme: application.SystemDefault},
		Linux: application.LinuxWindow{
			Icon:             appIconPNG,
			WebviewGpuPolicy: application.WebviewGpuPolicyOnDemand,
		},
	})
	if window == nil {
		return nil
	}
	registerNativeNavigationEvents(window, state, app)
	return window
}
