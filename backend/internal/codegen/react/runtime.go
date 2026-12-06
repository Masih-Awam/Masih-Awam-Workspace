package react

import (
	"embed"
	"sort"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// The browser runtime every generated React app carries: it reads the model, keeps client variables in the browser,
// runs client actions and draws widgets. expression.ts is the same file Studio runs, so an expression means the same in both.
//
//go:embed runtime/*.ts runtime/*.tsx
var runtimeFS embed.FS

//go:embed runtime_tests/runtime.test.ts.txt
var runtimeTestSource string

// runtimeTestFile is the behavior test every generated app carries for its own runtime.
func runtimeTestFile() toolchain.File {
	return toolchain.File{Path: "tests/runtime.test.tsx", Content: ir.GeneratedHeader + runtimeTestSource}
}

func runtimeFiles() []toolchain.File {
	entries, err := runtimeFS.ReadDir("runtime")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	files := make([]toolchain.File, 0, len(names))
	for _, name := range names {
		raw, err := runtimeFS.ReadFile("runtime/" + name)
		if err != nil {
			continue
		}
		files = append(files, toolchain.File{Path: "src/shared/runtime/" + name, Content: ir.GeneratedHeader + string(raw)})
	}
	return files
}
