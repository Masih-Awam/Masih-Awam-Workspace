// Command genmanifest regenerates gopls_manifest_gen.go from the checked-in provisioning module.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	base := "../../manifests/gopls/"
	mod, err := os.ReadFile(base + "go.mod")
	if err != nil {
		panic(err)
	}
	sum, err := os.ReadFile(base + "go.sum")
	if err != nil {
		panic(err)
	}
	if strings.Contains(string(mod), "`") || strings.Contains(string(sum), "`") {
		panic("manifest contains backtick")
	}
	out := fmt.Sprintf("// Code generated from manifests/gopls/go.mod and go.sum; DO NOT EDIT.\n// Run `go generate ./internal/sandboxd` to refresh after a reviewed manifest update.\n\npackage sandboxd\n\nconst goplsManifestGoMod = `%s`\n\nconst goplsManifestGoSum = `%s`\n", string(mod), string(sum))
	if err := os.WriteFile("gopls_manifest_gen.go", []byte(out), 0o644); err != nil {
		panic(err)
	}
}
