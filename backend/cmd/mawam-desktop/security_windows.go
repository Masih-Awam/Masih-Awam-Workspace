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
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

const (
	windowsAddNewWindowRequestedVtableIndex = 44 // Wails v3.2.0 ICoreWebView2 vtable layout
	windowsPutHandledVtableIndex            = 6  // ICoreWebView2NewWindowRequestedEventArgs::put_Handled in Wails v3.2.0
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
	var chromium reflect.Value
	var evalMethod reflect.Value
	var callErr error
	application.InvokeSync(func() {
		var err error
		chromium, err = windowsChromium(window)
		if err != nil {
			callErr = err
			return
		}
		evalMethod = chromium.MethodByName("EvalWithResult")
		if !evalMethod.IsValid() {
			callErr = errors.New("pinned Wails WebView2 EvalWithResult method is unavailable")
		}
	})
	if callErr != nil {
		return callErr
	}
	done := make(chan error, 1)
	callback := func(result string, err error) {
		if err != nil {
			done <- fmt.Errorf("evaluate WebView2 origin: %w", err)
			return
		}
		origin := result
		if len(origin) >= 2 && origin[0] == '"' && origin[len(origin)-1] == '"' {
			origin = origin[1 : len(origin)-1]
		}
		if !launch.IsTrustedMainFrameURL(state.origin, origin) {
			done <- fmt.Errorf("current document origin %q is not trusted", origin)
			return
		}
		// The script itself also refuses the inert desktop bootstrap path.
		window.ExecJS(desktopBridgeScript(state.bridgeNonce, state.origin, ""))
		done <- nil
	}
	application.InvokeSync(func() {
		returns := evalMethod.Call([]reflect.Value{
			reflect.ValueOf("location.origin"),
			reflect.ValueOf(callback),
		})
		if len(returns) > 0 && !returns[0].IsNil() {
			if err, ok := returns[0].Interface().(error); ok {
				callErr = err
			}
		}
		runtime.KeepAlive(window)
	})
	if callErr != nil {
		return callErr
	}
	select {
	case err := <-done:
		return err
	case <-time.After(2500 * time.Millisecond):
		return errors.New("timed out verifying Windows WebView2 origin")
	}
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool {
	_ = window
	_ = state
	windowsSecurityMu.Lock()
	defer windowsSecurityMu.Unlock()
	return windowsPolicySet && windowsWebViewAddr != 0
}
