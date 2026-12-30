package execbroker

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func applyFiles(t *testing.T, src *sourcefiles.Service, projectID string, expectedRev int64, ops ...sourcefiles.ChangeOp) int64 {
	t.Helper()
	ctx := context.Background()
	_, err := src.ApplyChangeset(ctx, projectID, sourcefiles.ChangesetRequest{
		ExpectedRevision: expectedRev,
		Author:           "u",
		Message:          "test fixture",
		Ops:              ops,
	})
	if err != nil {
		t.Fatalf("ApplyChangeset %s r%d: %v", projectID, expectedRev, err)
	}
	return expectedRev + 1
}

func TestDiscoverProjectMakefileComponentAndRevisionAware(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)

	// Root Makefile preferred as orchestration; explicit nested component selects nested Makefile.
	if _, err := src.InitBlank(ctx, "mk-root", "Make Root", "u"); err != nil {
		t.Fatal(err)
	}
	applyFiles(t, src, "mk-root", 1,
		sourcefiles.ChangeOp{Op: "upsert", Path: "Makefile", Content: ".PHONY: root-test\nroot-test: ## Root tests\n\t@echo root\n"},
		sourcefiles.ChangeOp{Op: "upsert", Path: "apps/api/go.mod", Content: "module example.com/api\n\ngo 1.27\n"},
		sourcefiles.ChangeOp{Op: "upsert", Path: "apps/api/Makefile", Content: ".PHONY: api-test\napi-test: ## API tests\n\t@echo api\n"},
	)
	root, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-root", "", 0)
	if err != nil || root.File != "Makefile" || len(root.Targets) != 1 || root.Targets[0].Name != "root-test" || root.SelectionRequired {
		t.Fatalf("root Makefile must be preferred default, got %+v err=%v", root, err)
	}
	if len(root.Available) != 2 {
		t.Fatalf("expected root + nested availability metadata, got %+v", root.Available)
	}
	nested, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-root", "apps/api", 0)
	if err != nil || nested.File != "apps/api/Makefile" || nested.Component != "apps/api" || len(nested.Targets) != 1 || nested.Targets[0].Name != "api-test" {
		t.Fatalf("explicit component must select nested Makefile, got %+v err=%v", nested, err)
	}

	// Nested-only multiple Makefiles require explicit component selection.
	if _, err := src.InitBlank(ctx, "mk-multi", "Make Multi", "u"); err != nil {
		t.Fatal(err)
	}
	applyFiles(t, src, "mk-multi", 1,
		sourcefiles.ChangeOp{Op: "upsert", Path: "apps/api/go.mod", Content: "module example.com/api\n\ngo 1.27\n"},
		sourcefiles.ChangeOp{Op: "upsert", Path: "apps/api/Makefile", Content: ".PHONY: api-test\napi-test: ## API\n\t@echo api\n"},
		sourcefiles.ChangeOp{Op: "upsert", Path: "apps/web/package.json", Content: `{"name":"web","private":true,"type":"module"}`},
		sourcefiles.ChangeOp{Op: "upsert", Path: "apps/web/Makefile", Content: ".PHONY: web-test\nweb-test: ## Web\n\t@echo web\n"},
	)
	multi, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-multi", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !multi.SelectionRequired || len(multi.Targets) != 0 || len(multi.Available) != 2 || !strings.Contains(multi.Reason, "Multiple") {
		t.Fatalf("expected selectionRequired with available entries, got %+v", multi)
	}
	web, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-multi", "apps/web", 0)
	if err != nil || web.File != "apps/web/Makefile" || web.Component != "apps/web" || len(web.Targets) != 1 || web.Targets[0].Name != "web-test" {
		t.Fatalf("component selection failed, got %+v err=%v", web, err)
	}
	webComp := web.Component
	missing, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-multi", "apps/missing", 0)
	if !errors.Is(err, workspace.ErrUnknownComponent) {
		t.Fatalf("unknown component should return ErrUnknownComponent, got %+v err=%v", missing, err)
	}

	// Revision selection returns the Makefile content from that immutable revision.
	if _, err := src.InitBlank(ctx, "mk-rev", "Make Rev", "u"); err != nil {
		t.Fatal(err)
	}
	rev2 := applyFiles(t, src, "mk-rev", 1,
		sourcefiles.ChangeOp{Op: "upsert", Path: "Makefile", Content: ".PHONY: old-task\nold-task: ## Old\n\t@echo old\n"},
	)
	applyFiles(t, src, "mk-rev", rev2,
		sourcefiles.ChangeOp{Op: "upsert", Path: "Makefile", Content: ".PHONY: new-task\nnew-task: ## New\n\t@echo new\n"},
	)
	atRev2, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-rev", "", rev2)
	if err != nil || len(atRev2.Targets) != 1 || atRev2.Targets[0].Name != "old-task" || atRev2.Revision != rev2 {
		t.Fatalf("revision-bound Makefile discovery failed: %+v err=%v", atRev2, err)
	}
	latest, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-rev", "", 0)
	if err != nil || len(latest.Targets) != 1 || latest.Targets[0].Name != "new-task" {
		t.Fatalf("latest Makefile discovery failed: %+v err=%v", latest, err)
	}

	// Root Makefile binds to the single root component's exact ID.
	if _, err := src.InitBlank(ctx, "mk-single", "Make Single", "u"); err != nil {
		t.Fatal(err)
	}
	applyFiles(t, src, "mk-single", 1,
		sourcefiles.ChangeOp{Op: "upsert", Path: "go.mod", Content: "module example.com/single\n\ngo 1.27\n"},
		sourcefiles.ChangeOp{Op: "upsert", Path: "Makefile", Content: ".PHONY: build\nbuild: ## Build\n\t@echo build\n"},
	)
	single, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-single", "", 0)
	if err != nil || single.File != "Makefile" {
		t.Fatalf("root single-component discovery: %+v err=%v", single, err)
	}
	if single.Component == "" || single.Component != "root" {
		t.Fatalf("root Makefile should bind single root component ID, got %q", single.Component)
	}
	_ = webComp

	// No Makefile returns a truthful reason.
	if _, err := src.InitBlank(ctx, "mk-none", "Make None", "u"); err != nil {
		t.Fatal(err)
	}
	applyFiles(t, src, "mk-none", 1, sourcefiles.ChangeOp{Op: "upsert", Path: "apps/api/go.mod", Content: "module example.com/none\n\ngo 1.27\n"})
	none, err := DiscoverProjectMakefileForComponent(ctx, src, "mk-none", "", 0)
	if err != nil || none.File != "" || len(none.Targets) != 0 || !strings.Contains(none.Reason, "No Makefile") {
		t.Fatalf("missing Makefile reason wrong: %+v err=%v", none, err)
	}
}
