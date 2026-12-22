package codegen_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
)

func TestTopLevelWrappers(t *testing.T) {
	irNode, err := codegen.ParseProjectJSON("p1", `{"name":"Svc","kind":"backend","stackId":"nodejs","frameworkId":"express","elements":[]}`)
	if err != nil {
		t.Fatalf("ParseProjectJSON backend: %v", err)
	}
	files, err := codegen.GenerateNodeJS(irNode)
	if err != nil || len(files) == 0 {
		t.Fatalf("GenerateNodeJS failed: len=%d err=%v", len(files), err)
	}

	irReact, err := codegen.ParseProjectJSON("p2", `{"name":"Web","kind":"frontend","stackId":"react","frameworkId":"react","elements":[{"id":"s1","kind":"screen","name":"Home","route":"/"}]}`)
	if err != nil {
		t.Fatalf("ParseProjectJSON react: %v", err)
	}
	rFiles, err := codegen.GenerateReact(irReact)
	if err != nil || len(rFiles) == 0 {
		t.Fatalf("GenerateReact failed: len=%d err=%v", len(rFiles), err)
	}

	bundled := codegen.BundleReactFonts(context.Background(), "", &irReact, http.DefaultClient)
	if len(bundled) != 0 {
		t.Fatalf("expected no bundled fonts when empty, got %d", len(bundled))
	}
}
