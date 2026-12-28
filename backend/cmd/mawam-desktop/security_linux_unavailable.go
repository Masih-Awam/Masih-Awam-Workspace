//go:build linux && (!cgo || !gtk3)

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func installNativeSecurity(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	return errors.New("Linux desktop requires a cgo build with the gtk3 tag and WebKitGTK 4.1")
}

func registerNativeNavigationEvents(window *application.WebviewWindow, state *desktopState, app *application.App) {
}

func verifyNativeSecurity(window *application.WebviewWindow, state *desktopState) error {
	return errors.New("Linux native WebView security unavailable")
}

func nativeVerifyAndInject(window *application.WebviewWindow, state *desktopState) error {
	return errors.New("Linux native WebView security unavailable")
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool { return false }
