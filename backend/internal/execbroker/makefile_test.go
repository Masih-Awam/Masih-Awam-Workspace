package execbroker

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestParseMakefileTargetsAndValidation(t *testing.T) {
	raw := `
.PHONY: build test clean _helper

##@ Build
build: ## Compile binary
	go build ./...

test: build ## Run tests
	go test ./...

##@ Utils
clean:
	rm -rf dist

_helper:
	echo internal

%.o: %.c
	cc -c $<

VERSION := 1.0.0
`
	targets := ParseMakefileTargets(raw)
	if len(targets) != 3 {
		t.Fatalf("expected 3 user targets, got %d: %+v", len(targets), targets)
	}
	if targets[0].Name != "build" || !targets[0].Phony || targets[0].Category != "Build" || targets[0].Description != "Compile binary" {
		t.Fatalf("unexpected target[0]: %+v", targets[0])
	}
	if targets[1].Name != "test" || !targets[1].Phony || targets[1].Description != "Run tests" {
		t.Fatalf("unexpected target[1]: %+v", targets[1])
	}
	if targets[2].Name != "clean" || targets[2].Category != "Utils" {
		t.Fatalf("unexpected target[2]: %+v", targets[2])
	}

	for _, bad := range []string{"", "-n", "--version", "_priv", ".PHONY", "../evil", "%.o", "a b", "a;rm"} {
		if ValidMakeTarget(bad) {
			t.Fatalf("expected ValidMakeTarget(%q) == false", bad)
		}
	}
	for _, good := range []string{"build", "test", "db/migrate", "dev-server", "lint_all"} {
		if !ValidMakeTarget(good) {
			t.Fatalf("expected ValidMakeTarget(%q) == true", good)
		}
	}
}

func TestBrokerRunMakefileTargetInSandbox(t *testing.T) {
	sb := sandboxd.DetectCapabilities()
	if ok, reason := StrictExecutionReady(sb); !ok {
		t.Skipf("strict OS sandbox unavailable: %s", reason)
	}
	if pinsJSON, pErr := BuildHostTrustedPinsJSON("make"); pErr == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}

	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj-make", "Makefile App", "owner-1"); err != nil {
		t.Fatalf("InitBlank: %v", err)
	}
	_, err := src.ApplyChangeset(ctx, "proj-make", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "add Makefile",
		Ops: []sourcefiles.ChangeOp{
			{
				Op:      "upsert",
				Path:    "Makefile",
				Content: ".PHONY: hello\nhello: ## Print greeting\n\t@echo hello-from-makefile\n",
			},
		},
	})
	if err != nil {
		t.Fatalf("apply changeset: %v", err)
	}

	file, targets, err := DiscoverProjectMakefile(ctx, src, "proj-make")
	if err != nil || file != "Makefile" || len(targets) != 1 || targets[0].Name != "hello" {
		t.Fatalf("DiscoverProjectMakefile: file=%q targets=%+v err=%v", file, targets, err)
	}

	b := NewBroker(src, t.TempDir())
	defer b.Shutdown()

	// Reject undeclared target
	if _, err := b.StartJob(ctx, "proj-make", "owner-1", StartJobRequest{
		TaskID:         "make:missing",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	}); !errors.Is(err, ErrUnknownTask) {
		t.Fatalf("expected ErrUnknownTask for undeclared target, got %v", err)
	}

	// Run declared make:hello target
	job, err := b.StartJob(ctx, "proj-make", "owner-1", StartJobRequest{
		TaskID:         "make:hello",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob make:hello: %v", err)
	}

	detail := waitForJobDone(t, b, "proj-make", job.ID)
	if detail.Job.Status != "succeeded" || detail.Job.ExitCode != 0 {
		t.Fatalf("expected succeeded, got %s (exit=%d) output=%q", detail.Job.Status, detail.Job.ExitCode, detail.Output)
	}
	if !strings.Contains(detail.Output, "hello-from-makefile") {
		t.Fatalf("expected hello-from-makefile in output, got %q", detail.Output)
	}
}
