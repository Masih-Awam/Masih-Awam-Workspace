//go:build mawam_dev

package webui

// Development builds intentionally embed no production SPA; Vite serves the UI
// on the loopback dev proxy. DistFS returns false, and production/release builds
// must never use this tag.
var developmentBuild = true
