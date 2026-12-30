//go:build !mawam_dev

package webui

import "embed"

// Production/default builds fail closed at compile time when apps/dist (including
// index.html) has not been synced by the production build pipeline. Dev builds
// must explicitly opt into -tags mawam_dev and never embed placeholder SPA files.
//
//go:embed all:dist
var embeddedFS embed.FS

//go:embed dist/index.html
var embeddedIndexHTML []byte

func init() {
	if len(embeddedIndexHTML) == 0 {
		panic("embedded production SPA index.html is empty")
	}
	embedded = embeddedFS
}
