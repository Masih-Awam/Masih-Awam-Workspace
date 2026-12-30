// Package webui embeds the production Workspace SPA and exposes the embedded
// filesystem. Production builds require the synced apps/dist output; dev builds
// use the mawam_dev tag and serve the UI from Vite instead.
package webui

import (
	"errors"
	"io/fs"
)

type emptyFS struct{}

func (emptyFS) Open(string) (fs.File, error) { return nil, errors.New("no embedded SPA") }

var embedded fs.FS = emptyFS{}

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
