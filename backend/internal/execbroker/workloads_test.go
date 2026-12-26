package execbroker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestGrantRevokePersistenceFailureFailsClosed(t *testing.T) {
	ctx := context.Background()
	workRoot := t.TempDir()
	gs := NewGrantStore(workRoot, nil)

	g, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
		TTLSeconds:   120,
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
		GrantID:      g.ID,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_test",
	})
	if err != nil {
		t.Fatal(err)
	}
	jobCtx, cancel := context.WithCancel(ctx)
	rel, bErr := lease.BindCancel(cancel)
	if bErr != nil {
		t.Fatal(bErr)
	}
	defer rel()

	// Force persistLocked/appendAuditLocked failure by replacing audit.jsonl with a directory.
	auditPath := filepath.Join(workRoot, "grants", "audit.jsonl")
	_ = os.Remove(auditPath)
	if err := os.MkdirAll(auditPath, 0o750); err != nil {
		t.Fatal(err)
	}

	// First Revoke fails persistence, MUST still cancel active lease, and MUST NOT succeed on retry.
	if _, err := gs.Revoke(ctx, "owner", "p1", g.ID, "faulty revoke"); !errors.Is(err, ErrCorruptGrantStore) {
		// persistErr wraps underlying error, and gs.loadErr becomes ErrCorruptGrantStore
		if err == nil {
			t.Fatal("expected Revoke to return persistence error")
		}
	}
	select {
	case <-jobCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("expected Revoke to cancel active lease even when persistence failed")
	}
	if _, err := gs.Revoke(ctx, "owner", "p1", g.ID, "retry"); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected retry Revoke to fail closed with ErrCorruptGrantStore, got %v", err)
	}
	if _, err := gs.Authorize(ctx, AuthorizeGrantRequest{
		GrantID:      g.ID,
		ActorID:      "agent-1",
		CredentialID: "mcp:tok-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_test",
	}); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected Authorize to fail closed after failed revoke persistence, got %v", err)
	}
}

func TestWorkloadDescriptorsAndCuratedStarters(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)

	cases := []struct {
		tpl      string
		kind     string
		wantTabs []string
		preview  bool
	}{
		{"blank", "blank", []string{"code"}, false},
		{"go_stdlib_api", "api", []string{"code", "preview", "api"}, true},
		{"node_stdlib_api", "api", []string{"code", "preview", "api"}, true},
		{"web_static_preview", "web", []string{"code", "preview"}, true},
		{"fullstack_offline", "fullstack", []string{"code", "preview", "api"}, true},
		{"go_fiber", "api", []string{"code", "api"}, false},
		{"rust_axum", "api", []string{"code", "api"}, false},
		{"node_express", "api", []string{"code", "api"}, false},
		{"node_nestjs", "api", []string{"code", "api"}, false},
		{"react_vite", "web", []string{"code"}, false},
		{"nextjs", "web", []string{"code"}, false},
		{"fullstack_react_api", "fullstack", []string{"code", "api"}, false},
		{"cli", "cli", []string{"code"}, false},
		{"library", "library", []string{"code"}, false},
		{"worker", "worker", []string{"code"}, false},
		{"sql", "sql", []string{"code", "sql"}, false},
		{"media", "media", []string{"code", "media"}, false},
	}
	for _, tc := range cases {
		pid := "proj-" + tc.tpl
		if _, err := src.InitWithTemplate(ctx, pid, "Demo "+tc.tpl, tc.tpl, "u"); err != nil {
			t.Fatalf("InitWithTemplate %s: %v", tc.tpl, err)
		}
		desc, err := DescribeWorkload(ctx, src, pid)
		if err != nil {
			t.Fatalf("DescribeWorkload %s: %v", tc.tpl, err)
		}
		if desc.WorkloadKind != tc.kind || desc.Preview.Supported != tc.preview {
			t.Fatalf("tpl %s: got kind=%s preview=%v, want kind=%s preview=%v", tc.tpl, desc.WorkloadKind, desc.Preview.Supported, tc.kind, tc.preview)
		}
		if strings.Join(desc.ApplicableTabs, ",") != strings.Join(tc.wantTabs, ",") {
			t.Fatalf("tpl %s: got tabs=%v, want %v", tc.tpl, desc.ApplicableTabs, tc.wantTabs)
		}
	}
	// Invalid schemaVersion / non-allowlisted launch args rejected
	badDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(badDir, "mawam.workspace.json"), []byte(`{"schemaVersion":99,"preview":{"tool":"sh","args":["-c","id"]}}`), 0o600)
	if _, err := DescribeWorkloadFromDir(badDir, "bad", 1, "d"); !errors.Is(err, ErrInvalidWorkloadDescriptor) {
		t.Fatalf("expected ErrInvalidWorkloadDescriptor, got %v", err)
	}
}

func TestIsolatedPreviewStartProxyStaleRevoke(t *testing.T) {
	pinsJSON, err := BuildHostTrustedPinsJSON("node")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)

	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["node"].Status != StatusSupported {
		t.Skip("strict sandbox or Node.js unavailable")
	}

	ctx := context.Background()
	workRoot := t.TempDir()
	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitWithTemplate(ctx, "proj-prev", "PreviewApp", "web_static_preview", "u"); err != nil {
		t.Fatal(err)
	}
	gs := NewGrantStore(workRoot, nil)
	pm := NewPreviewManager(src, workRoot, NewCacheCoordinator(workRoot))
	pm.SetGrants(gs)
	defer pm.Shutdown()

	// Non-owner without grant denied
	if _, err := pm.Start(ctx, "proj-prev", "u", "mcp:tok-1", "", false); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied without grant, got %v", err)
	}

	g, err := gs.Issue(ctx, "u", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "u",
		CredentialID: "mcp:tok-1",
		ProjectID:    "proj-prev",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"preview"},
		TTLSeconds:   120,
	})
	if err != nil {
		t.Fatal(err)
	}

	st, err := pm.Start(ctx, "proj-prev", "u", "mcp:tok-1", g.ID, false)
	if err != nil {
		t.Fatalf("Preview Start: %v", err)
	}
	if !st.Running || st.Revision != 1 || st.Stale {
		t.Fatalf("unexpected preview status: %+v", st)
	}

	resp, err := pm.ProxyHTTP(ctx, "proj-prev", "GET", "/health", "", nil, "")
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(resp.Body), `"ok"`) {
		t.Fatalf("ProxyHTTP /health failed: err=%v resp=%+v", err, resp)
	}

	// Cross-credential unauthorized Stop is denied
	if err := pm.Stop("proj-prev", "u", "mcp:tok-OTHER", false); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for cross-credential Stop, got %v", err)
	}

	// Cross-credential unauthorized replacement is denied BEFORE stopping existing preview
	gOther, err := gs.Issue(ctx, "u", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "u",
		CredentialID: "mcp:tok-OTHER",
		ProjectID:    "proj-prev",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"preview"},
		TTLSeconds:   120,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pm.Start(ctx, "proj-prev", "u", "mcp:tok-OTHER", gOther.ID, false); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for cross-credential preview replacement, got %v", err)
	}

	// Commit r2 -> preview reports stale, and RunOpenAPIContractCheck rejects stale preview
	if _, err := src.ApplyChangeset(ctx, "proj-prev", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "bump rev",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "NOTES.txt", Content: "r2\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	st2, err := pm.Status(ctx, "proj-prev")
	if err != nil || !st2.Stale || st2.LatestRevision != 2 {
		t.Fatalf("expected stale preview after r2 commit, got %+v err=%v", st2, err)
	}
	if _, err := RunOpenAPIContractCheck(ctx, src, pm, "proj-prev"); !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("expected ErrPreviewStale on stale preview contract check, got %v", err)
	}

	// Revoking grant stops running preview immediately
	if _, err := gs.Revoke(ctx, "u", "proj-prev", g.ID, "done"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := pm.ProxyHTTP(ctx, "proj-prev", "GET", "/health", "", nil, ""); !errors.Is(err, ErrPreviewNotRunning) {
		t.Fatalf("expected ErrPreviewNotRunning after grant revoke, got %v", err)
	}
}

func TestAnnotationsOpenAPISQLAndMediaRender(t *testing.T) {
	ctx := context.Background()
	workRoot := t.TempDir()
	src := sourcefiles.NewService(t.TempDir(), nil)

	// 1. Agentation annotations: resolution requires non-empty note and resolvedRevision >= item.Revision
	annStore := NewAnnotationStore(workRoot)
	ann, err := annStore.Create(ctx, "owner", CreateAnnotationRequest{
		ProjectID:     "p-ann",
		Revision:      2,
		Route:         "/items",
		Viewport:      "mobile",
		Selector:      "#cta",
		CaptureSource: "dom_pick",
		Comment:       "Button overlaps header on mobile",
	})
	if err != nil || ann.Status != "open" || ann.Viewport != "mobile" || ann.CaptureSource != "dom_pick" {
		t.Fatalf("Create annotation: %+v err=%v", ann, err)
	}
	if _, err := annStore.Update(ctx, "p-ann", ann.ID, "agent", UpdateAnnotationRequest{Status: "resolved", ResolvedRevision: 2}); err == nil {
		t.Fatal("expected Update to reject resolved annotation without resolutionNote")
	}
	if _, err := annStore.Update(ctx, "p-ann", ann.ID, "agent", UpdateAnnotationRequest{Status: "resolved", ResolvedRevision: 1, ResolutionNote: "stale"}); err == nil {
		t.Fatal("expected Update to reject resolvedRevision < item.Revision")
	}
	resolved, err := annStore.Update(ctx, "p-ann", ann.ID, "agent", UpdateAnnotationRequest{
		Status:           "resolved",
		ResolvedRevision: 3,
		ResolutionNote:   "Fixed flex-wrap",
	})
	if err != nil || resolved.Status != "resolved" || resolved.ResolvedRevision != 3 {
		t.Fatalf("Update annotation: %+v err=%v", resolved, err)
	}

	// 2. OpenAPI 3.1 + RFC 9457 + Scalar HTML; CLI rejected
	if _, err := src.InitWithTemplate(ctx, "p-api", "API", "go_stdlib_api", "u"); err != nil {
		t.Fatal(err)
	}
	oai, rawSpec, err := InspectOpenAPI(ctx, src, "p-api")
	if err != nil || oai.OpenAPI != "3.1.0" || !oai.HasRFC9457 || len(oai.Operations) < 3 {
		t.Fatalf("InspectOpenAPI: %+v err=%v", oai, err)
	}
	if !strings.Contains(RenderProjectScalarHTML(oai.Title, rawSpec), `"openapi": "3.1.0"`) {
		t.Fatal("expected self-contained API reference HTML to embed inline OpenAPI 3.1.0 spec")
	}
	if strings.Contains(RenderProjectScalarHTML(oai.Title, rawSpec), "cdn.jsdelivr.net") {
		t.Fatal("expected no unversioned third-party CDN script in self-contained docs HTML")
	}
	if _, err := src.InitWithTemplate(ctx, "p-cli", "CLI", "cli", "u"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := InspectOpenAPI(ctx, src, "p-cli"); !errors.Is(err, ErrNoOpenAPISpec) {
		t.Fatalf("expected ErrNoOpenAPISpec for cli project, got %v", err)
	}

	// 3. SQL derived ERD + AGENTS.md §6 block
	if _, err := src.InitWithTemplate(ctx, "p-sql", "SQL", "sql", "u"); err != nil {
		t.Fatal(err)
	}
	sqlInfo, err := InspectSQLWorkspace(ctx, src, "p-sql")
	if err != nil || len(sqlInfo.Tables) != 2 || len(sqlInfo.Edges) != 1 || sqlInfo.MutationStatus != StatusBlocked {
		t.Fatalf("InspectSQLWorkspace: %+v err=%v", sqlInfo, err)
	}
	if err := BlockRawSQLMigration(); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for raw SQL migration, got %v", err)
	}

	// 4. Media render with sandboxed FFmpeg + ffprobe + quarantine
	if _, err := src.InitWithTemplate(ctx, "p-media", "Media", "media", "u"); err != nil {
		t.Fatal(err)
	}
	mm := NewMediaManager(src, workRoot, NewCacheCoordinator(workRoot))
	qRec := mm.QuarantineExternalArtifact("p-media", 1, "dig", "evil.mp4", []byte("fake"))
	if !qRec.Quarantined || qRec.Status != "quarantined" {
		t.Fatalf("expected quarantined record, got %+v", qRec)
	}
	if _, _, err := mm.ArtifactPath("p-media", qRec.ID); !errors.Is(err, ErrMediaNotFound) {
		t.Fatalf("expected ErrMediaNotFound for quarantined artifact, got %v", err)
	}

	pinsJSON, err := BuildHostTrustedPinsJSON("ffmpeg", "ffprobe")
	if err != nil {
		t.Fatalf("BuildHostTrustedPinsJSON: %v", err)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	caps := DiscoverCapabilities()
	if !caps.StrictReady || caps.Toolchains["ffmpeg"].Status != StatusSupported || caps.Toolchains["ffprobe"].Status != StatusSupported {
		t.Skip("strict sandbox or ffmpeg/ffprobe unavailable")
	}
	rec, err := mm.Render(ctx, "p-media", "u", "session:u", "", true)
	if err != nil || rec.Status != "succeeded" || !rec.DecodeVerified || rec.Width != 640 || rec.Height != 360 || rec.Codec == "" || rec.SHA256 == "" {
		t.Fatalf("Media Render: rec=%+v err=%v", rec, err)
	}

	// Non-FFmpeg engine (e.g. threejs) MUST fail closed with ErrMediaEngineBlocked (no silent FFmpeg substitution)
	if _, err := src.InitWithTemplate(ctx, "p-three", "Three", "blank", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "p-three", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "threejs spec",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "media.spec.json", Content: `{"engine":"threejs","title":"3D"}`}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mm.Render(ctx, "p-three", "u", "session:u", "", true); !errors.Is(err, ErrMediaEngineBlocked) {
		t.Fatalf("expected ErrMediaEngineBlocked for threejs engine, got %v", err)
	}
}
