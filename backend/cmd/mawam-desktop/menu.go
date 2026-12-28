package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

func buildApplicationMenu(state *desktopState) *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)
	fileMenu := menu.AddSubmenu("File")
	fileMenu.AddRole(application.CloseWindow)
	fileMenu.AddRole(application.Quit)

	menu.AddRole(application.EditMenu)

	viewMenu := menu.AddSubmenu("View")
	viewMenu.AddRole(application.Reload)
	viewMenu.AddRole(application.ResetZoom)
	viewMenu.AddRole(application.ZoomIn)
	viewMenu.AddRole(application.ZoomOut)
	viewMenu.AddSeparator()
	viewMenu.AddRole(application.ToggleFullscreen)

	helpMenu := menu.AddSubmenu("Help")
	helpMenu.Add("Masih Awam Workspace Documentation").OnClick(func(*application.Context) {
		if app := currentApp(); app != nil && state != nil && state.origin != "" {
			_ = app.Browser.OpenURL("https://github.com/Masih-Awam/Masih-Awam-Workspace#readme")
		}
	})
	return menu
}
