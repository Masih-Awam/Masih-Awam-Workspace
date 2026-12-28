//go:build !linux && !darwin && !windows

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func installNativeSecurity(window *application.WebviewWindow, state *desktopState, app *application.App) error {
	return errors.New("native desktop WebView security is unsupported on this platform")
}

func registerNativeNavigationEvents(window *application.WebviewWindow, state *desktopState, app *application.App) {
}

func verifyNativeSecurity(window *application.WebviewWindow, state *desktopState) error {
	return errors.New("native desktop WebView security is unsupported on this platform")
}

func nativeVerifyAndInject(window *application.WebviewWindow, state *desktopState) error {
	return errors.New("native desktop WebView security is unsupported on this platform")
}

func nativeBridgeMessageAllowed(window application.Window, state *desktopState) bool { return false }
