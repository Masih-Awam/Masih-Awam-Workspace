//go:build darwin && !cgo

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func installNativeSecurity(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	return errors.New("macOS desktop requires a cgo WebKit build")
}

func registerNativeNavigationEvents(window *application.WebviewWindow, state *desktopState, app *application.App) {
}

func verifyNativeSecurity(window *application.WebviewWindow, state *desktopState) error {
	return errors.New("macOS native WebView security unavailable")
}

func nativeVerifyAndInject(window *application.WebviewWindow, state *desktopState) error {
	return errors.New("macOS native WebView security unavailable")
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool { return false }
