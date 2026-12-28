//go:build linux && cgo && gtk3

package main

/*
#cgo linux pkg-config: gtk+-3.0 webkit2gtk-4.1 gdk-3.0
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdint.h>
#include <stdlib.h>

extern gboolean mawamLinuxDecidePolicy(WebKitWebView*, WebKitPolicyDecision*, WebKitPolicyDecisionType, uintptr_t);
extern GtkWidget* mawamLinuxCreateWindow(WebKitWebView*, WebKitNavigationAction*, uintptr_t);
extern void mawamLinuxLoadChanged(WebKitWebView*, WebKitLoadEvent, uintptr_t);
extern void mawamLinuxBridgeMessage(WebKitUserContentManager*, WebKitJavascriptResult*, uintptr_t);

static void mawam_attach_policy(void* instance, uintptr_t data) {
    g_signal_connect(instance, "decide-policy", G_CALLBACK(mawamLinuxDecidePolicy), (gpointer)data);
    g_signal_connect(instance, "create", G_CALLBACK(mawamLinuxCreateWindow), (gpointer)data);
    g_signal_connect(instance, "load-changed", G_CALLBACK(mawamLinuxLoadChanged), (gpointer)data);
}

static void mawam_connect_message(void* instance, const char* signal, uintptr_t data) {
    g_signal_connect(instance, signal, G_CALLBACK(mawamLinuxBridgeMessage), (gpointer)data);
}

static char* mawam_signal_name(const char* name) {
    return g_strdup_printf("script-message-received::%s", name);
}

static gboolean mawam_register_message(WebKitUserContentManager* manager, const char* name) {
    return webkit_user_content_manager_register_script_message_handler(manager, name);
}

static void mawam_free_string(gchar* value) {
    g_free(value);
}

static WebKitWebView* mawam_find_webview(GtkWidget* widget) {
    if (widget == NULL) return NULL;
    if (WEBKIT_IS_WEB_VIEW(widget)) return WEBKIT_WEB_VIEW(widget);
    if (GTK_IS_CONTAINER(widget)) {
        GList* children = gtk_container_get_children(GTK_CONTAINER(widget));
        for (GList* item = children; item != NULL; item = item->next) {
            WebKitWebView* found = mawam_find_webview(GTK_WIDGET(item->data));
            if (found != NULL) {
                g_list_free(children);
                return found;
            }
        }
        g_list_free(children);
    }
    return NULL;
}

static void mawam_eval_done(GObject* source, GAsyncResult* result, gpointer data) {
    GError* err = NULL;
    JSCValue* value = webkit_web_view_evaluate_javascript_finish(WEBKIT_WEB_VIEW(source), result, &err);
    if (value != NULL) g_object_unref(value);
    if (err != NULL) g_error_free(err);
}

static void mawam_eval(WebKitWebView* wv, const char* script) {
    webkit_web_view_evaluate_javascript(wv, script, -1, NULL, NULL, NULL, mawam_eval_done, NULL);
}

static char* mawam_message_string(WebKitJavascriptResult* result) {
    if (result == NULL) return NULL;
    JSCValue* value = webkit_javascript_result_get_js_value(result);
    if (value == NULL) return NULL;
    return jsc_value_to_string(value);
}

static const char* mawam_uri_request_uri(WebKitURIRequest* request) {
    if (request == NULL) return NULL;
    return webkit_uri_request_get_uri(request);
}

static WebKitURIRequest* mawam_navigation_decision_request(WebKitNavigationPolicyDecision* decision) {
    if (decision == NULL) return NULL;
    WebKitNavigationAction* action = webkit_navigation_policy_decision_get_navigation_action(decision);
    if (action == NULL) return NULL;
    return webkit_navigation_action_get_request(action);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

type linuxSecurityContext struct {
	origin  string
	nonce   string
	channel string
	app     *application.App
	wv      *C.WebKitWebView
}

var (
	linuxSecurityMu sync.RWMutex
	linuxSecurity   *linuxSecurityContext
)

func currentLinuxSecurity() *linuxSecurityContext {
	linuxSecurityMu.RLock()
	defer linuxSecurityMu.RUnlock()
	return linuxSecurity
}

func installNativeSecurity(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	if window == nil || state == nil || app == nil {
		return errors.New("desktop window state unavailable")
	}
	var installErr error
	application.InvokeSync(func() {
		installErr = installLinuxSecurityOnMain(window, state, app)
	})
	return installErr
}

func installLinuxSecurityOnMain(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	if existing := currentLinuxSecurity(); existing != nil {
		if existing.origin == state.origin && existing.nonce == state.bridgeNonce {
			return nil
		}
		return errors.New("another Linux WebView security context is already installed")
	}
	nativeWindow := window.NativeWindow()
	if nativeWindow == nil {
		return errors.New("native GTK window is not ready")
	}
	wv := C.mawam_find_webview((*C.GtkWidget)(nativeWindow))
	if wv == nil {
		return errors.New("WebKitGTK view not found in native window")
	}
	channel := "mawamBridge" + state.bridgeNonce
	ctx := &linuxSecurityContext{
		origin:  state.origin,
		nonce:   state.bridgeNonce,
		channel: channel,
		app:     app,
		wv:      wv,
	}
	manager := C.webkit_web_view_get_user_content_manager(wv)
	if manager == nil {
		return errors.New("WebKit user content manager unavailable")
	}
	linuxSecurityMu.Lock()
	linuxSecurity = ctx
	linuxSecurityMu.Unlock()

	name := C.CString(channel)
	defer C.free(unsafe.Pointer(name))
	signal := C.mawam_signal_name(name)
	defer C.mawam_free_string(signal)
	C.mawam_connect_message(unsafe.Pointer(manager), signal, 0)
	if C.mawam_register_message(manager, name) == 0 {
		linuxSecurityMu.Lock()
		linuxSecurity = nil
		linuxSecurityMu.Unlock()
		return errors.New("register desktop bridge message handler failed")
	}
	C.mawam_attach_policy(unsafe.Pointer(wv), 0)
	if C.webkit_web_view_is_loading(wv) == 0 {
		if err := injectLinuxBridge(ctx); err != nil {
			slog.Debug("initial Linux bridge injection deferred", "err", err)
		}
	}
	return nil
}

func registerNativeNavigationEvents(window *application.WebviewWindow, state *desktopState, app *application.App) {
	// Initial load: install policy + inject after the first trusted page finishes.
	// Later navigations are additionally handled by the native WebKitGTK load-changed signal.
	window.OnWindowEvent(events.Linux.WindowLoadFinished, func(_ *application.WindowEvent) {
		onWindowNavigationFinished(window, state, app)
	})
}

func nativeVerifyAndInject(window *application.WebviewWindow, state *desktopState) error {
	_ = window
	_ = state
	var injectErr error
	application.InvokeSync(func() {
		ctx := currentLinuxSecurity()
		if ctx == nil {
			injectErr = errors.New("native WebKit security is not installed")
			return
		}
		injectErr = injectLinuxBridge(ctx)
	})
	return injectErr
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool {
	// Linux bridge traffic is dispatched exclusively through the dedicated
	// per-launch WebKit message handler, never Wails RawMessageHandler.
	_ = window
	_ = state
	return false
}

func injectLinuxBridge(ctx *linuxSecurityContext) error {
	if ctx == nil || ctx.wv == nil {
		return errors.New("native WebKit view unavailable")
	}
	uriPtr := C.webkit_web_view_get_uri(ctx.wv)
	if uriPtr == nil {
		return errors.New("current document URI unavailable")
	}
	uri := C.GoString(uriPtr)
	if !launch.IsTrustedMainFrameURL(ctx.origin, uri) {
		return fmt.Errorf("current document origin %q is not trusted", uri)
	}
	script := desktopBridgeScript(ctx.nonce, ctx.origin, ctx.channel)
	cscript := C.CString(script)
	defer C.free(unsafe.Pointer(cscript))
	C.mawam_eval(ctx.wv, cscript)
	return nil
}

func linuxNavigationAllowed(origin, raw string) bool {
	if launch.IsTrustedMainFrameURL(origin, raw) {
		return true
	}
	return raw == "about:blank" || raw == "about:srcdoc"
}

//export mawamLinuxDecidePolicy
func mawamLinuxDecidePolicy(wv *C.WebKitWebView, decision *C.WebKitPolicyDecision, decisionType C.WebKitPolicyDecisionType, data C.uintptr_t) C.gboolean {
	_ = wv
	_ = data
	ctx := currentLinuxSecurity()
	allow := false
	if ctx != nil {
		switch decisionType {
		case C.WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION:
			nav := (*C.WebKitNavigationPolicyDecision)(unsafe.Pointer(decision))
			req := C.mawam_navigation_decision_request(nav)
			uri := C.mawam_uri_request_uri(req)
			if uri != nil {
				allow = linuxNavigationAllowed(ctx.origin, C.GoString(uri))
			}
		case C.WEBKIT_POLICY_DECISION_TYPE_RESPONSE:
			resp := (*C.WebKitResponsePolicyDecision)(unsafe.Pointer(decision))
			if C.webkit_response_policy_decision_is_main_frame_main_resource(resp) == 0 {
				allow = true
			} else {
				req := C.webkit_response_policy_decision_get_request(resp)
				uri := C.mawam_uri_request_uri(req)
				if uri != nil {
					allow = linuxNavigationAllowed(ctx.origin, C.GoString(uri))
				}
			}
		case C.WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION:
			allow = false
		}
	}
	if !allow {
		if ctx != nil {
			slog.Warn("Linux native policy blocked untrusted navigation or popup")
		}
		C.webkit_policy_decision_ignore(decision)
		return 1
	}
	return 0
}

//export mawamLinuxCreateWindow
func mawamLinuxCreateWindow(wv *C.WebKitWebView, action *C.WebKitNavigationAction, data C.uintptr_t) *C.GtkWidget {
	_ = wv
	_ = action
	_ = data
	slog.Warn("Linux native policy blocked WebKit new-window request")
	return nil
}

//export mawamLinuxLoadChanged
func mawamLinuxLoadChanged(wv *C.WebKitWebView, event C.WebKitLoadEvent, data C.uintptr_t) {
	_ = data
	if event != C.WEBKIT_LOAD_FINISHED {
		return
	}
	ctx := currentLinuxSecurity()
	if ctx == nil || ctx.wv != wv {
		return
	}
	if err := injectLinuxBridge(ctx); err != nil {
		slog.Debug("Linux bridge not injected after navigation", "err", err)
	}
}

//export mawamLinuxBridgeMessage
func mawamLinuxBridgeMessage(manager *C.WebKitUserContentManager, result *C.WebKitJavascriptResult, data C.uintptr_t) {
	_ = manager
	_ = data
	ctx := currentLinuxSecurity()
	if ctx == nil || ctx.wv == nil {
		return
	}
	uriPtr := C.webkit_web_view_get_uri(ctx.wv)
	if uriPtr == nil || !launch.IsTrustedMainFrameURL(ctx.origin, C.GoString(uriPtr)) {
		slog.Warn("rejected Linux desktop bridge message from untrusted document")
		return
	}
	raw := C.mawam_message_string(result)
	if raw == nil {
		return
	}
	message := C.GoString(raw)
	C.g_free(C.gpointer(raw))
	target, ok := launch.ParseOpenExternalMessage(message, ctx.nonce)
	if !ok {
		return
	}
	if err := ctx.app.Browser.OpenURL(target); err != nil {
		slog.Warn("open external URL failed", "err", err)
	}
}
