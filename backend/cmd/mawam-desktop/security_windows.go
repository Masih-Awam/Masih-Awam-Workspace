//go:build windows

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

const (
	windowsAddNewWindowRequestedVtableIndex = 44 // Wails v3.2.0 ICoreWebView2 vtable layout
	windowsPutHandledVtableIndex            = 6  // ICoreWebView2NewWindowRequestedEventArgs::put_Handled in Wails v3.2.0
	windowsGetResourceContextVtableIndex    = 7  // ICoreWebView2WebResourceRequestedEventArgs::get_ResourceContext in Wails v3.2.0
	windowsWebResourceContextDocument       = 1  // COREWEBVIEW2_WEB_RESOURCE_CONTEXT_DOCUMENT
)

type windowsPopupVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	invoke         uintptr
}

type windowsPopupHandler struct {
	vtbl *windowsPopupVtbl
}

var (
	windowsPopupOnce   sync.Once
	windowsPopupRef    *windowsPopupHandler
	windowsSecurityMu  sync.Mutex
	windowsWebViewAddr uintptr
	windowsPolicySet   bool
)

func pointerAt(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func windowsQueryInterface(this, _ uintptr, ppv uintptr) uintptr {
	if ppv == 0 {
		return 0x80004003 // E_POINTER
	}
	*(*uintptr)(pointerAt(ppv)) = this
	return 0
}

func windowsAddRef(_ uintptr) uintptr  { return 1 }
func windowsRelease(_ uintptr) uintptr { return 1 }

func windowsInvoke(_ uintptr, _ uintptr, args uintptr) uintptr {
	if args != 0 {
		argsObject := pointerAt(args)
		vtable := *(*unsafe.Pointer)(argsObject)
		table := *(*[16]uintptr)(vtable)
		putHandled := table[windowsPutHandledVtableIndex]
		if putHandled != 0 {
			_, _, _ = syscall.SyscallN(putHandled, args, 1)
		}
	}
	return 0
}

func windowsPopupHandlerPointer() uintptr {
	windowsPopupOnce.Do(func() {
		windowsPopupRef = &windowsPopupHandler{vtbl: &windowsPopupVtbl{
			queryInterface: syscall.NewCallback(windowsQueryInterface),
			addRef:         syscall.NewCallback(windowsAddRef),
			release:        syscall.NewCallback(windowsRelease),
			invoke:         syscall.NewCallback(windowsInvoke),
		}}
	})
	return uintptr(unsafe.Pointer(windowsPopupRef))
}

func windowsChromium(window *application.WebviewWindow) (reflect.Value, error) {
	if window == nil {
		return reflect.Value{}, errors.New("desktop window unavailable")
	}
	defer runtime.KeepAlive(window)
	outer := reflect.ValueOf(window)
	if outer.Kind() != reflect.Pointer || outer.IsNil() {
		return reflect.Value{}, errors.New("desktop window is nil")
	}
	implField := outer.Elem().FieldByName("impl")
	if !implField.IsValid() || implField.IsNil() {
		return reflect.Value{}, errors.New("Wails window implementation is not ready")
	}
	impl := implField.Elem()
	if impl.Kind() != reflect.Pointer || impl.IsNil() {
		return reflect.Value{}, errors.New("Wails window implementation is unavailable")
	}
	implType := impl.Type().Elem()
	if implType.PkgPath() != "github.com/wailsapp/wails/v3/pkg/application" || !strings.HasSuffix(implType.Name(), "windowsWebviewWindow") {
		return reflect.Value{}, fmt.Errorf("unsupported Wails window implementation %s.%s (pinned v3.2.0 required)", implType.PkgPath(), implType.Name())
	}
	chromiumField := impl.Elem().FieldByName("chromium")
	if !chromiumField.IsValid() || chromiumField.IsNil() {
		return reflect.Value{}, errors.New("Wails WebView2 controller is not ready")
	}
	// Preserve the exact pinned Wails type while clearing reflect's read-only flag.
	chromium := reflect.NewAt(chromiumField.Type(), unsafe.Pointer(chromiumField.UnsafeAddr())).Elem()
	if chromium.IsNil() {
		return reflect.Value{}, errors.New("Wails WebView2 controller is unavailable")
	}
	chromiumType := chromium.Type().Elem()
	if chromiumType.PkgPath() != "github.com/wailsapp/wails/v3/internal/webview2/pkg/edge" || chromiumType.Name() != "Chromium" {
		return reflect.Value{}, fmt.Errorf("unsupported Wails WebView2 controller %s.%s (pinned v3.2.0 required)", chromiumType.PkgPath(), chromiumType.Name())
	}
	return chromium, nil
}

func windowsRegisterPopupBlock(chromium reflect.Value) error {
	webviewField := chromium.Elem().FieldByName("webview")
	if !webviewField.IsValid() || webviewField.Kind() != reflect.Pointer || webviewField.IsNil() {
		return errors.New("Wails WebView2 core is not ready")
	}
	if webviewField.Type().Elem().Name() != "ICoreWebView2" || webviewField.Type().Elem().PkgPath() != "github.com/wailsapp/wails/v3/internal/webview2/pkg/edge" {
		return errors.New("unsupported Wails WebView2 core interface (pinned v3.2.0 required)")
	}
	webview := reflect.NewAt(webviewField.Type(), unsafe.Pointer(webviewField.UnsafeAddr())).Elem().Pointer()
	if webview == 0 {
		return errors.New("Wails WebView2 core pointer is unavailable")
	}
	windowsSecurityMu.Lock()
	defer windowsSecurityMu.Unlock()
	if windowsWebViewAddr == webview && windowsPolicySet {
		return nil
	}
	vtable := *(*unsafe.Pointer)(pointerAt(webview))
	if vtable == nil {
		return errors.New("Wails WebView2 vtable is unavailable")
	}
	addHandler := *(*uintptr)(unsafe.Add(vtable, uintptr(windowsAddNewWindowRequestedVtableIndex)*unsafe.Sizeof(uintptr(0))))
	if addHandler == 0 {
		return errors.New("Wails WebView2 AddNewWindowRequested is unavailable")
	}
	handler := windowsPopupHandlerPointer()
	var token int64
	hr, _, _ := syscall.SyscallN(addHandler, webview, handler, uintptr(unsafe.Pointer(&token)))
	if int32(hr) < 0 {
		return fmt.Errorf("register WebView2 popup policy failed: HRESULT 0x%08x", uint32(hr))
	}
	windowsWebViewAddr = webview
	windowsPolicySet = true
	return nil
}

func windowsRegisterDocumentBlock(chromium reflect.Value, state *desktopState) error {
	webviewField := chromium.Elem().FieldByName("webview")
	if !webviewField.IsValid() || webviewField.Kind() != reflect.Pointer || webviewField.IsNil() {
		return errors.New("Wails WebView2 core is not ready for document request filter")
	}
	envField := chromium.Elem().FieldByName("environment")
	if !envField.IsValid() || envField.Kind() != reflect.Pointer || envField.IsNil() {
		return errors.New("Wails WebView2 environment is not ready for document request filter")
	}
	cbField := chromium.Elem().FieldByName("WebResourceRequestedCallback")
	if !cbField.IsValid() || cbField.Kind() != reflect.Func {
		return errors.New("pinned Wails WebView2 WebResourceRequestedCallback hook is unavailable")
	}
	webview := reflect.NewAt(webviewField.Type(), unsafe.Pointer(webviewField.UnsafeAddr())).Elem()
	env := reflect.NewAt(envField.Type(), unsafe.Pointer(envField.UnsafeAddr())).Elem()
	addFilter := webview.MethodByName("AddWebResourceRequestedFilter")
	if !addFilter.IsValid() || addFilter.Type().NumIn() != 2 {
		return errors.New("pinned Wails WebView2 AddWebResourceRequestedFilter method is unavailable")
	}
	createResp := env.MethodByName("CreateWebResourceResponse")
	if !createResp.IsValid() {
		return errors.New("pinned Wails WebView2 CreateWebResourceResponse method is unavailable")
	}
	writableCB := reflect.NewAt(cbField.Type(), unsafe.Pointer(cbField.UnsafeAddr())).Elem()
	var prev reflect.Value
	if !writableCB.IsNil() {
		prev = reflect.ValueOf(writableCB.Interface())
	}
	wrapper := reflect.MakeFunc(cbField.Type(), func(in []reflect.Value) []reflect.Value {
		if len(in) == 2 && !in[0].IsNil() && !in[1].IsNil() {
			// Wails v3.2.0 registers a wildcard ALL filter. Check every
			// resource context fail-closed: an untrusted request must not
			// escape even if a navigation race changes its context.
			argsPtr := in[1].Pointer()
			resourceContext := uint32(windowsWebResourceContextDocument)
			if argsPtr != 0 {
				vtable := *(*unsafe.Pointer)(pointerAt(argsPtr))
				if vtable != nil {
					table := *(*[8]uintptr)(vtable)
					if table[windowsGetResourceContextVtableIndex] != 0 {
						var ctx uint32
						hr, _, _ := syscall.SyscallN(table[windowsGetResourceContextVtableIndex], argsPtr, uintptr(unsafe.Pointer(&ctx)))
						if int32(hr) >= 0 {
							resourceContext = ctx
						}
					}
				}
			}
			getURI := in[0].MethodByName("GetUri")
			putResp := in[1].MethodByName("PutResponse")
			if getURI.IsValid() && putResp.IsValid() {
				res := getURI.Call(nil)
				uri := ""
				uriErr := false
				if len(res) == 2 {
					uri = res[0].String()
					uriErr = !res[1].IsNil()
				}
				if uriErr || uri == "" || !launch.IsTrustedSubframeURL(state.origin, uri) {
					slog.Warn("Windows native policy blocked untrusted request", "url", uri, "resourceContext", resourceContext)
					// HTTP 204 keeps the current document view intact per RFC 9110 §15.3.5
					// while preventing the untrusted HTTP request from leaving WebView2.
					respRes := createResp.Call([]reflect.Value{
						reflect.ValueOf([]byte(nil)),
						reflect.ValueOf(204),
						reflect.ValueOf("No Content"),
						reflect.ValueOf(""),
					})
					if len(respRes) == 2 && respRes[1].IsNil() && !respRes[0].IsNil() {
						putRes := putResp.Call([]reflect.Value{respRes[0]})
						if len(putRes) > 0 && !putRes[0].IsNil() {
							slog.Warn("Windows PutResponse failed for blocked request", "url", uri, "err", putRes[0].Interface())
						}
						if rel := respRes[0].MethodByName("Release"); rel.IsValid() {
							rel.Call(nil)
						}
					} else if len(respRes) == 2 && !respRes[1].IsNil() {
						slog.Warn("Windows CreateWebResourceResponse failed for blocked request", "url", uri, "err", respRes[1].Interface())
					}
					return nil
				}
			}
		}
		if prev.IsValid() && !prev.IsNil() {
			prev.Call(in)
		}
		return nil
	})
	writableCB.Set(wrapper)
	filterRes := addFilter.Call([]reflect.Value{
		reflect.ValueOf("*"),
		reflect.ValueOf(uint32(windowsWebResourceContextDocument)).Convert(addFilter.Type().In(1)),
	})
	if len(filterRes) > 0 && !filterRes[0].IsNil() {
		if err, ok := filterRes[0].Interface().(error); ok {
			return fmt.Errorf("register WebView2 document request filter failed: %w", err)
		}
	}
	return nil
}

func installNativeSecurity(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	if window == nil || state == nil || app == nil {
		return errors.New("desktop window state unavailable")
	}
	var installErr error
	application.InvokeSync(func() {
		chromium, err := windowsChromium(window)
		if err != nil {
			installErr = err
			return
		}
		policyField := chromium.Elem().FieldByName("NavigationPolicy")
		if !policyField.IsValid() || policyField.Type() != reflect.TypeOf((func(string) bool)(nil)) {
			installErr = errors.New("pinned Wails WebView2 navigation policy hook is unavailable")
			return
		}
		writablePolicy := reflect.NewAt(policyField.Type(), unsafe.Pointer(policyField.UnsafeAddr())).Elem()
		writablePolicy.Set(reflect.ValueOf(func(raw string) bool {
			allowed := launch.IsTrustedMainFrameURL(state.origin, raw) || raw == "about:blank"
			if !allowed {
				slog.Warn("Windows native policy blocked untrusted navigation", "url", raw)
			}
			return allowed
		}))
		if err := windowsRegisterDocumentBlock(chromium, state); err != nil {
			installErr = err
			return
		}
		if err := windowsRegisterPopupBlock(chromium); err != nil {
			installErr = err
			return
		}
		runtime.KeepAlive(window)
	})
	return installErr
}

func registerNativeNavigationEvents(window *application.WebviewWindow, state *desktopState, app *application.App) {
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(_ *application.WindowEvent) {
		onWindowNavigationFinished(window, state, app)
	})
}

func verifyNativeSecurity(window *application.WebviewWindow, state *desktopState) error {
	if window == nil || state == nil {
		return errors.New("desktop window state unavailable")
	}
	var verifyErr error
	application.InvokeSync(func() {
		chromium, err := windowsChromium(window)
		if err != nil {
			verifyErr = err
			return
		}
		policyField := chromium.Elem().FieldByName("NavigationPolicy")
		if !policyField.IsValid() || policyField.Type() != reflect.TypeOf((func(string) bool)(nil)) || policyField.IsNil() {
			verifyErr = errors.New("pinned Wails WebView2 navigation policy hook is not active")
			return
		}
		cbField := chromium.Elem().FieldByName("WebResourceRequestedCallback")
		if !cbField.IsValid() || cbField.Kind() != reflect.Func || cbField.IsNil() {
			verifyErr = errors.New("pinned Wails WebView2 document request filter is not active")
			return
		}
		webviewField := chromium.Elem().FieldByName("webview")
		if !webviewField.IsValid() || webviewField.Kind() != reflect.Pointer || webviewField.IsNil() {
			verifyErr = errors.New("Wails WebView2 core is not ready for policy verification")
			return
		}
		webview := reflect.NewAt(webviewField.Type(), unsafe.Pointer(webviewField.UnsafeAddr())).Elem().Pointer()
		windowsSecurityMu.Lock()
		active := windowsPolicySet && windowsWebViewAddr != 0 && windowsWebViewAddr == webview
		windowsSecurityMu.Unlock()
		if !active {
			verifyErr = errors.New("WebView2 navigation and popup policy is not active")
			return
		}
		runtime.KeepAlive(window)
	})
	return verifyErr
}

func nativeVerifyAndInject(window *application.WebviewWindow, state *desktopState) error {
	if window == nil || state == nil {
		return errors.New("desktop window state unavailable")
	}
	var callErr error
	application.InvokeSync(func() {
		chromium, err := windowsChromium(window)
		if err != nil {
			callErr = err
			return
		}
		evalMethod := chromium.MethodByName("Eval")
		if !evalMethod.IsValid() {
			callErr = errors.New("pinned Wails WebView2 Eval method is unavailable")
			return
		}
		webviewField := chromium.Elem().FieldByName("webview")
		if !webviewField.IsValid() || webviewField.Kind() != reflect.Pointer || webviewField.IsNil() {
			callErr = errors.New("Wails WebView2 core is not ready for source verification")
			return
		}
		webview := reflect.NewAt(webviewField.Type(), unsafe.Pointer(webviewField.UnsafeAddr())).Elem()
		getSource := webview.MethodByName("GetSource")
		if !getSource.IsValid() {
			callErr = errors.New("pinned Wails WebView2 GetSource method is unavailable")
			return
		}
		res := getSource.Call(nil)
		if len(res) != 2 {
			callErr = errors.New("pinned Wails WebView2 GetSource returned unexpected values")
			return
		}
		if !res[1].IsNil() {
			slog.Warn("read WebView2 source URL failed", "err", res[1].Interface())
			if err, ok := res[1].Interface().(error); ok {
				callErr = err
			} else {
				callErr = errors.New("read WebView2 source URL failed")
			}
			return
		}
		sourceURL := res[0].String()
		if !launch.IsTrustedMainFrameURL(state.origin, sourceURL) {
			slog.Warn("desktop bridge injection skipped for untrusted source", "source", sourceURL, "expected", state.origin)
			return
		}
		// Call Chromium.Eval directly because WebviewWindow.ExecJS buffers
		// indefinitely when the page does not load the Wails JS runtime.
		// The script itself also refuses the inert desktop bootstrap path.
		evalMethod.Call([]reflect.Value{reflect.ValueOf(desktopBridgeScript(state.bridgeNonce, state.origin, ""))})
		runtime.KeepAlive(window)
	})
	return callErr
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool {
	_ = window
	_ = state
	windowsSecurityMu.Lock()
	defer windowsSecurityMu.Unlock()
	return windowsPolicySet && windowsWebViewAddr != 0
}
