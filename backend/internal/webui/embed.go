// Package webui embeds the built Workspace frontend SPA (apps/dist) inside the Go binary.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embeddedFS embed.FS

var embedded fs.FS = embeddedFS

// DistFS returns the embedded apps/dist filesystem when a built index.html is present.
func DistFS() (fs.FS, bool) {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, false
	}
	f, err := sub.Open("index.html")
	if err != nil {
		return nil, false
	}
	_ = f.Close()
	return sub, true
}
