package main

import (
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

var (
	appRefMu sync.RWMutex
	appRef   *application.App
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
	app.Show()
	if window, ok := app.Window.GetByName("main"); ok {
		if window.IsMinimised() {
			window.UnMinimise()
		}
		window.Show()
		window.Focus()
	}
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
			handleRawMessage(state, app, message, originInfo)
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

func handleRawMessage(state *desktopState, app *application.App, message string, originInfo *application.OriginInfo) {
	if app == nil || originInfo == nil || state.origin == "" {
		return
	}
	requireMain := runtime.GOOS == "darwin"
	if runtime.GOOS == "windows" && originInfo.TopOrigin == "" {
		return
	}
	if !launch.IsAllowedBridgeOrigin(state.origin, originInfo.Origin, originInfo.TopOrigin, originInfo.IsMainFrame, requireMain) {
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

func desktopBridgeScript(nonce, origin string) string {
	quotedNonce := jsString(nonce)
	quotedOrigin := jsString(origin)
	return `(function(){
  if (window.top !== window) return;
  if (window.__mawamDesktop) return;
  try { window.name = "mawam-desktop"; } catch (e) {}
  var nonce = ` + quotedNonce + `;
  var origin = ` + quotedOrigin + `;
  function send(msg) {
    try { if (window._wails && typeof window._wails.invoke === "function") { window._wails.invoke(msg); return; } } catch (e) {}
    try { if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.external) { window.webkit.messageHandlers.external.postMessage(msg); return; } } catch (e) {}
    try { if (window.chrome && window.chrome.webview && window.chrome.webview.postMessage) { window.chrome.webview.postMessage(msg); return; } } catch (e) {}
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
  var nativeOpen = window.open;
  window.open = function(raw) {
    if (!raw) return null;
    var u = safeURL(raw);
    if (!u) return null;
    if (u.origin === origin) { location.assign(u.href); return null; }
    api.openExternal(u.href);
    return null;
  };
  void nativeOpen;
})();`
}

func jsString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(s) + `"`
}

func injectBridge(window *application.WebviewWindow, state *desktopState) {
	if window == nil || state == nil {
		return
	}
	window.ExecJS(desktopBridgeScript(state.bridgeNonce, state.origin))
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
	inject := func(_ *application.WindowEvent) { injectBridge(window, state) }
	window.OnWindowEvent(events.Linux.WindowLoadFinished, inject)
	window.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, inject)
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, inject)
	return window
}
