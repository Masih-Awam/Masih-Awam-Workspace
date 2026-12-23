package httpapi

import (
	"reflect"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

func TestPublishPreviewRoutesIncludesNextRootFallback(t *testing.T) {
	if got := publishPreviewRoutes(codegen.IRProject{}, false); len(got) != 0 {
		t.Fatalf("React project with no screens should not invent a route, got %v", got)
	}
	if got := publishPreviewRoutes(codegen.IRProject{}, true); !reflect.DeepEqual(got, []string{"/"}) {
		t.Fatalf("Next.js project should smoke-test its generated root route, got %v", got)
	}
	proj := codegen.IRProject{Screens: []ir.IRScreen{{ID: "home", Route: "/"}, {ID: "items", Route: "/items/:id"}}}
	if got := publishPreviewRoutes(proj, true); !reflect.DeepEqual(got, []string{"/", "/items/:id"}) {
		t.Fatalf("declared routes should be preserved, got %v", got)
	}
}
