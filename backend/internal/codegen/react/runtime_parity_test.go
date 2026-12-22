package react

import (
	"strings"
	"testing"
)

func TestRuntimeIncludesAllShadcnPartsAndStates(t *testing.T) {
	files := runtimeFiles()
	byPath := make(map[string]string, len(files))
	for _, f := range files {
		byPath[f.Path] = f.Content
	}

	requiredFiles := []string{
		"src/shared/runtime/ui-utils.ts",
		"src/shared/runtime/ui-layout-parts.tsx",
		"src/shared/runtime/ui-form-parts.tsx",
		"src/shared/runtime/ui-forms.tsx",
		"src/shared/runtime/ui-display-parts.tsx",
		"src/shared/runtime/ui-display.tsx",
	}
	for _, path := range requiredFiles {
		if _, ok := byPath[path]; !ok {
			t.Fatalf("missing embedded runtime file %s", path)
		}
	}

	checks := []struct {
		file    string
		symbols []string
	}{
		{"src/shared/runtime/ui-utils.ts", []string{"toggleVariants", "toastVariants", "itemVariants", "cardVariants"}},
		{"src/shared/runtime/ui-layout-parts.tsx", []string{"SidebarRuntime", "EmptyRuntime", "ItemRuntime", "CardRuntime", "AspectRatioRuntime", "CodeBlockRuntime", "BubbleRuntime", "TraceRuntime", "AttachmentRuntime"}},
		{"src/shared/runtime/ui-display-parts.tsx", []string{"pagination-ellipsis", "toastVariants", "data-chart-type"}},
		{"src/shared/runtime/ui-display.tsx", []string{"data-indeterminate", "SidebarRuntime", "CodeBlockRuntime"}},
		{"src/shared/runtime/ui-forms.tsx", []string{"toggleVariants", "data-invalid", "aria-busy"}},
	}
	for _, chk := range checks {
		content := byPath[chk.file]
		for _, sym := range chk.symbols {
			if !strings.Contains(content, sym) {
				t.Errorf("%s missing expected symbol %q", chk.file, sym)
			}
		}
	}
}
