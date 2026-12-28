//go:build darwin && cgo && !ios && !server

package main

/*
#cgo darwin LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
int mawamInstallPolicy(void *nsWindow, const char *originC);
int mawamPolicyReady(void);
int mawamPolicyReadyForOrigin(const char *originC);
void mawamInjectBridgeIfTrusted(void *nsWindow, const char *bridgeJsC);
*/
import "C"

import (
	"errors"
	"log/slog"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func installNativeSecurity(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	if window == nil || state == nil || app == nil {
		return errors.New("desktop window state unavailable")
	}
	var installErr error
	application.InvokeSync(func() {
		nativeWindow := window.NativeWindow()
		if nativeWindow == nil {
			installErr = errors.New("native macOS window is not ready")
			return
		}
		originC := C.CString(state.origin)
		defer C.free(unsafe.Pointer(originC))
		if C.mawamInstallPolicy(nativeWindow, originC) != 1 {
			installErr = errors.New("install WKWebView navigation and popup policy failed")
		}
	})
	return installErr
}

func registerNativeNavigationEvents(window *application.WebviewWindow, state *desktopState, app *application.App) {
	window.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(_ *application.WindowEvent) {
		onWindowNavigationFinished(window, state, app)
	})
}

func verifyNativeSecurity(window *application.WebviewWindow, state *desktopState) error {
	if window == nil || state == nil {
		return errors.New("desktop window state unavailable")
	}
	var verifyErr error
	application.InvokeSync(func() {
		originC := C.CString(state.origin)
		defer C.free(unsafe.Pointer(originC))
		if C.mawamPolicyReadyForOrigin(originC) != 1 {
			verifyErr = errors.New("macOS WebKit navigation and popup policy is not active for this origin")
		}
	})
	return verifyErr
}

func nativeVerifyAndInject(window *application.WebviewWindow, state *desktopState) error {
	if window == nil || state == nil {
		return errors.New("desktop window state unavailable")
	}
	var injectErr error
	application.InvokeSync(func() {
		if C.mawamPolicyReady() != 1 {
			injectErr = errors.New("macOS WebKit policy is not installed")
			return
		}
		originC := C.CString(state.origin)
		defer C.free(unsafe.Pointer(originC))
		if C.mawamPolicyReadyForOrigin(originC) != 1 {
			injectErr = errors.New("macOS WebKit policy does not cover this origin")
			return
		}
		nativeWindow := window.NativeWindow()
		if nativeWindow == nil {
			injectErr = errors.New("native macOS window is not ready")
			return
		}
		script := desktopBridgeScript(state.bridgeNonce, state.origin, "")
		scriptC := C.CString(script)
		defer C.free(unsafe.Pointer(scriptC))
		// The Objective-C completion verifies location.origin in the main frame
		// before evaluating the bridge script.
		C.mawamInjectBridgeIfTrusted(nativeWindow, scriptC)
		// Keep state reachable for the lifetime of the async completion.
		slog.Debug("scheduled native macOS origin verification before bridge injection")
	})
	return injectErr
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool {
	_ = window
	_ = state
	return C.mawamPolicyReady() == 1
}
