package sandboxd

import _ "embed"

// Reviewed provisioning manifests are embedded so installations never consult a floating remote index.
// Provenance and update notes live in docs/toolchain-provisioning.md.

//go:embed manifests/ts-lsp/package.json
var tsLSPPackageJSON []byte

//go:embed manifests/ts-lsp/package-lock.json
var tsLSPPackageLock []byte

//go:embed manifests/video/package.json
var videoPackageJSON []byte

//go:embed manifests/video/package-lock.json
var videoPackageLock []byte

// The gopls module manifests are checked in as a real nested Go module under manifests/gopls
// and mirrored into gopls_manifest_gen.go by `go generate ./internal/sandboxd` so the packaged
// binary carries the exact reviewed require/go.sum without resolving a floating module.
