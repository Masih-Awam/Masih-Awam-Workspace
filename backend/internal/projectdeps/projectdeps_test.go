package projectdeps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

type memSource struct {
	projectID string
	revision  int64
	digest    string
	files     map[string]string
	revFiles  map[int64]map[string]string
}

func newMemSource(files map[string]string) *memSource {
	ms := &memSource{projectID: "p1", revision: 1, files: files, revFiles: map[int64]map[string]string{}}
	ms.revFiles[1] = files
	ms.digest = ms.digestFor(files)
	return ms
}

func (m *memSource) digestFor(files map[string]string) string {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		_, _ = h.Write([]byte(p + "\x00" + files[p] + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (m *memSource) addRevision(rev int64, files map[string]string) {
	m.revFiles[rev] = files
	if rev > m.revision {
		m.revision = rev
		m.files = files
		m.digest = m.digestFor(files)
	}
}

func (m *memSource) TreeAtRevision(_ context.Context, projectID string, revision int64) (sourcefiles.TreeResponse, error) {
	rev := revision
	if rev <= 0 {
		rev = m.revision
	}
	files, ok := m.revFiles[rev]
	if !ok {
		return sourcefiles.TreeResponse{}, sourcefiles.ErrNotFound
	}
	entries := make([]sourcefiles.FileEntry, 0, len(files))
	for p, c := range files {
		sum := sha256.Sum256([]byte(c))
		entries = append(entries, sourcefiles.FileEntry{Path: p, Size: int64(len(c)), SHA256: hex.EncodeToString(sum[:])})
	}
	return sourcefiles.TreeResponse{ProjectID: projectID, Revision: rev, TreeDigest: m.digestFor(files), Files: entries}, nil
}

func (m *memSource) ReadRawFile(_ context.Context, _ string, relPath string, revision int64) ([]byte, sourcefiles.FileContent, error) {
	rev := revision
	if rev <= 0 {
		rev = m.revision
	}
	files, ok := m.revFiles[rev]
	if !ok {
		return nil, sourcefiles.FileContent{}, sourcefiles.ErrNotFound
	}
	c, ok := files[relPath]
	if !ok {
		return nil, sourcefiles.FileContent{}, sourcefiles.ErrNotFound
	}
	sum := sha256.Sum256([]byte(c))
	return []byte(c), sourcefiles.FileContent{Path: relPath, Content: c, Size: int64(len(c)), SHA256: hex.EncodeToString(sum[:]), Revision: rev}, nil
}

func buildTestService(t *testing.T, files map[string]string) (*Service, *memSource) {
	t.Helper()
	ms := newMemSource(files)
	svc := NewService(ms, t.TempDir())
	return svc, ms
}

func TestNPMLockGraphWorkspaceDuplicateAliasAndUnresolved(t *testing.T) {
	files := map[string]string{
		"frontend/package.json": `{
  "name": "web", "version": "1.0.0", "workspaces": ["packages/*"],
  "dependencies": {"pkg-a": "^1.0.0", "alias-dep": "npm:pkg-alias@^2.0.0", "local-lib": "file:../local"},
  "devDependencies": {"dev-tool": "^3.0.0"}
}`,
		"frontend/package-lock.json": `{
  "name": "web", "lockfileVersion": 3,
  "packages": {
    "": {"name": "web", "version": "1.0.0"},
    "node_modules/pkg-a": {"version": "1.2.0", "resolved": "https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz", "dependencies": {"pkg-b": "^2.0.0", "pkg-a": "^1.0.0"}},
    "node_modules/pkg-b": {"version": "2.0.0", "resolved": "https://registry.npmjs.org/pkg-b/-/pkg-b-2.0.0.tgz", "dependencies": {"pkg-c": "^3.0.0"}},
    "node_modules/pkg-c": {"version": "3.0.0", "resolved": "https://registry.npmjs.org/pkg-c/-/pkg-c-3.0.0.tgz"},
    "node_modules/pkg-b/node_modules/pkg-c": {"version": "3.1.0", "resolved": "https://registry.npmjs.org/pkg-c/-/pkg-c-3.1.0.tgz"},
    "node_modules/alias-dep": {"name": "pkg-alias", "version": "2.1.0", "resolved": "https://registry.npmjs.org/pkg-alias/-/pkg-alias-2.1.0.tgz"},
    "node_modules/local-lib": {"version": "1.0.0", "resolved": "file:../local"},
    "node_modules/dev-tool": {"version": "3.2.0", "resolved": "https://registry.npmjs.org/dev-tool/-/dev-tool-3.2.0.tgz", "peerDependencies": {"missing-peer": "^1.0.0"}},
    "node_modules/@scope/ui": {"version": "4.0.0", "resolved": "https://registry.npmjs.org/@scope/ui/-/ui-4.0.0.tgz"},
    "node_modules/missing-pkg-dep": {"version": "1.0.0", "resolved": "https://registry.npmjs.org/missing-pkg-dep/-/missing-pkg-dep-1.0.0.tgz", "dependencies": {"absent-child": "^1.0.0"}},
    "packages/ui": {"name": "@ws/ui", "version": "0.1.0"},
    "node_modules/@ws/ui": {"resolved": "packages/ui", "link": true}
  }
}`,
		"frontend/packages/ui/package.json": `{"name":"@ws/ui","version":"0.1.0","dependencies":{"pkg-b":"^2.0.0"}}`,
	}
	svc, _ := buildTestService(t, files)
	g, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Roots) != 1 {
		t.Fatalf("expected 1 npm root, got %d", len(g.Roots))
	}
	root := g.Roots[0]
	if root.LockfilePath != "frontend/package-lock.json" || root.MemberManifests[0] != "frontend/packages/ui/package.json" {
		t.Fatalf("unexpected root metadata: %+v", root)
	}
	byNameVersion := map[string][]Node{}
	for _, n := range g.Nodes {
		if n.Category == "root" {
			continue
		}
		byNameVersion[n.Name+"@"+n.Version] = append(byNameVersion[n.Name+"@"+n.Version], n)
	}
	if len(byNameVersion["pkg-c@3.0.0"]) != 1 || len(byNameVersion["pkg-c@3.1.0"]) != 1 {
		t.Fatalf("duplicate pkg-c versions must remain distinct: %+v", byNameVersion)
	}
	if len(byNameVersion["pkg-alias@2.1.0"]) != 1 {
		t.Fatalf("alias should resolve actual package coordinate pkg-alias@2.1.0: %+v", byNameVersion)
	}
	if byNameVersion["pkg-alias@2.1.0"][0].PURL != "pkg:npm/pkg-alias@2.1.0" {
		t.Fatalf("unexpected alias purl %q", byNameVersion["pkg-alias@2.1.0"][0].PURL)
	}
	if nodes := byNameVersion["local-lib@1.0.0"]; len(nodes) != 1 || nodes[0].SourceKind != "path" || nodes[0].AuditEligible {
		t.Fatalf("file dependency must be path source and audit-excluded: %+v", nodes)
	}
	if nodes := byNameVersion["dev-tool@3.2.0"]; len(nodes) != 1 || nodes[0].Scope != ScopeDev || !nodes[0].Direct {
		t.Fatalf("dev dependency scope/direct wrong: %+v", nodes)
	}
	foundAbsent := false
	for _, n := range g.Nodes {
		if n.Name == "absent-child" && n.Status == StatusUnresolved && n.Category == "transitive" {
			foundAbsent = true
		}
	}
	if !foundAbsent {
		t.Fatalf("missing transitive dependency must produce explicit unresolved node")
	}
	if len(g.Issues) == 0 {
		t.Fatalf("expected diagnostics for unresolved/missing peer")
	}
	// Direct root edges include workspace member edges.
	memberNode := ""
	for _, n := range g.Nodes {
		if n.Name == "@ws/ui" && n.Category == "root" {
			memberNode = n.InstanceID
		}
	}
	if memberNode == "" {
		t.Fatal("workspace member root node missing")
	}
	foundMemberEdge := false
	for _, e := range g.Edges {
		if e.FromID == memberNode {
			foundMemberEdge = true
		}
	}
	if !foundMemberEdge {
		t.Fatal("workspace member must have member-specific root edges")
	}
	// Graph explain paths/impact with cycle pkg-a -> pkg-a must terminate.
	var pkgA Node
	for _, n := range g.Nodes {
		if n.Name == "pkg-a" {
			pkgA = n
		}
	}
	ex, err := svc.Explain(context.Background(), "p1", "highcode", 0, pkgA.InstanceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex.Paths) == 0 || len(ex.Children) == 0 {
		t.Fatalf("expected root-to-instance path and children for pkg-a: %+v", ex)
	}
}

func TestNPMShrinkwrapPrecedenceAndUnsupportedFormats(t *testing.T) {
	files := map[string]string{
		"package.json":             `{"name":"demo","dependencies":{"a":"^1.0.0"}}`,
		"package-lock.json":        `{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"1.0.0"}}}`,
		"npm-shrinkwrap.json":      `{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"1.5.0"}}}`,
		"legacy/package.json":      `{"name":"old","dependencies":{"x":"^1.0.0"}}`,
		"legacy/package-lock.json": `{"lockfileVersion":1,"dependencies":{"x":{"version":"1.0.0"}}}`,
		"yarn/package.json":        `{"name":"y","dependencies":{"z":"^1.0.0"}}`,
		"yarn/yarn.lock":           `# yarn lockfile v1`,
		"python/requirements.txt":  `requests==2.0.0`,
	}
	svc, _ := buildTestService(t, files)
	g, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	byRoot := map[string]Root{}
	for _, r := range g.Roots {
		byRoot[r.RootID] = r
	}
	if byRoot["npm:."].LockfilePath != "npm-shrinkwrap.json" || g.Roots[0].Completeness == CompletenessEmpty {
		t.Fatalf("shrinkwrap must take precedence: %+v", byRoot["npm:."])
	}
	foundShrink := false
	for _, n := range g.Nodes {
		if n.RootID == "npm:." && n.Name == "a" && n.Version == "1.5.0" {
			foundShrink = true
		}
	}
	if !foundShrink {
		t.Fatal("expected shrinkwrap version 1.5.0")
	}
	if byRoot["npm:legacy"].Completeness != CompletenessUnsupported {
		t.Fatalf("v1 lock must be unsupported: %+v", byRoot["npm:legacy"])
	}
	if byRoot["npm:yarn"].Completeness != CompletenessUnsupported {
		t.Fatalf("yarn lock must be unsupported: %+v", byRoot["npm:yarn"])
	}
	if byRoot["python:python"].Completeness != CompletenessUnsupported {
		t.Fatalf("python ecosystem must be unsupported: %+v", byRoot["python:python"])
	}
	if g.Coverage.Completeness == CompletenessResolved {
		t.Fatal("overall completeness must not be resolved with unsupported roots")
	}
}

func TestCargoLockDuplicateVersionsWorkspaceAndEvidence(t *testing.T) {
	files := map[string]string{
		"Cargo.toml": `[workspace]
members = ["crates/*"]
[workspace.dependencies]
serde = "1.0"
`,
		"crates/app/Cargo.toml": `[package]
name = "app"
version = "0.1.0"
[dependencies]
serde = { workspace = true }
dup = "1"
gitdep = { git = "https://example.com/gitdep.git" }
`,
		"Cargo.lock": `version = 3
[[package]]
name = "app"
version = "0.1.0"
dependencies = [
 "serde",
 "dup 1.0.0",
 "dup 2.0.0",
 "gitdep",
]
[[package]]
name = "serde"
version = "1.0.200"
source = "registry+https://github.com/rust-lang/crates.io-index"
checksum = "abc"
[[package]]
name = "dup"
version = "1.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
[[package]]
name = "dup"
version = "2.0.0"
source = "registry+https://github.com/rust-lang/crates.io-index"
[[package]]
name = "gitdep"
version = "0.5.0"
source = "git+https://example.com/gitdep.git#abc"
`,
	}
	svc, _ := buildTestService(t, files)
	g, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Roots) != 1 || g.Roots[0].Ecosystem != "cargo" {
		t.Fatalf("expected one cargo workspace root: %+v", g.Roots)
	}
	versions := map[string]int{}
	for _, n := range g.Nodes {
		if n.Name == "dup" {
			versions[n.Version]++
		}
	}
	if versions["1.0.0"] != 1 || versions["2.0.0"] != 1 {
		t.Fatalf("duplicate crate versions must be distinct: %+v", versions)
	}
	// dup declared with "1" matches multiple lock versions -> must be ambiguous diagnostic, not guessed edge.
	foundAmbiguous := false
	for _, iss := range g.Issues {
		if iss.Code == "ambiguous_dependency" {
			foundAmbiguous = true
		}
	}
	if !foundAmbiguous {
		t.Fatalf("expected ambiguous dependency diagnostic for dup; issues=%+v", g.Issues)
	}
	// Cargo metadata evidence yields exact selected graph.
	rev := g.Revision
	ev := EvidenceSubmission{
		SchemaVersion: "1", ProjectID: "p1", Revision: rev, TreeDigest: g.TreeDigest,
		ManifestPath: "Cargo.toml", Ecosystem: "cargo", Collector: ToolInfo{Name: "cargo", Version: "1.80.0"},
		Command:       CommandInfo{Label: "cargo metadata --format-version 1 --locked --offline"},
		Configuration: map[string]any{"target": "x86_64-unknown-linux-gnu", "features": []any{"default"}},
		Cargo: &CargoEvidence{
			Packages: []CargoEvidencePackage{
				{ID: "path+file:///workspace/crates/app#0.1.0", Name: "app", Version: "0.1.0"},
				{ID: "registry+https://github.com/rust-lang/crates.io-index#serde@1.0.200", Name: "serde", Version: "1.0.200", Source: "registry+https://github.com/rust-lang/crates.io-index"},
				{ID: "registry+https://github.com/rust-lang/crates.io-index#dup@1.0.0", Name: "dup", Version: "1.0.0", Source: "registry+https://github.com/rust-lang/crates.io-index"},
			},
			ResolveNodes: []CargoEvidenceResolveNode{
				{ID: "path+file:///workspace/crates/app#0.1.0", Deps: []CargoEvidenceDep{
					{Pkg: "registry+https://github.com/rust-lang/crates.io-index#serde@1.0.200", DepKinds: []CargoEvidenceDepKind{{Kind: "normal"}}},
					{Pkg: "registry+https://github.com/rust-lang/crates.io-index#dup@1.0.0", DepKinds: []CargoEvidenceDepKind{{Kind: "normal", Target: "cfg(unix)"}}},
				}},
			},
			WorkspaceMembers: []string{"path+file:///workspace/crates/app#0.1.0"},
			Target:           "x86_64-unknown-linux-gnu",
		},
	}
	if _, err := svc.StoreEvidence(context.Background(), "p1", ev); err != nil {
		t.Fatalf("store cargo evidence: %v", err)
	}
	g2, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	if g2.Roots[0].ResolutionSource != ResolutionAgentReported {
		t.Fatalf("expected agent reported resolution, got %+v evidence=%+v", g2.Roots[0], svc.loadEvidence("p1"))
	}
	if len(g2.Evidence) != 1 || g2.Evidence[0].Assurance != "AGENT_REPORTED" {
		t.Fatalf("evidence summary missing/wrong assurance: %+v", g2.Evidence)
	}
	for _, rec := range svc.loadEvidence("p1") {
		rawRec, _ := json.Marshal(rec)
		if strings.Contains(string(rawRec), "file:///workspace") || strings.Contains(string(rawRec), "file:///home") {
			t.Fatalf("stored evidence must strip absolute local paths: %s", rawRec)
		}
	}
}

func TestGoDeclaredInventoryAndAgentEvidence(t *testing.T) {
	files := map[string]string{
		"go.mod": `module example.com/demo

go 1.24
require (
	github.com/pkg/errors v0.9.1
	golang.org/x/text v0.14.0 // indirect
)
replace github.com/pkg/errors => github.com/fork/errors v0.9.2
`,
		"go.sum": `github.com/pkg/errors v0.9.1 h1:abc=
golang.org/x/text v0.13.0 h1:obsolete=
`,
	}
	svc, _ := buildTestService(t, files)
	g, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Roots) != 1 || g.Roots[0].Completeness != CompletenessPartial || g.Roots[0].ResolutionSource != ResolutionManifest {
		t.Fatalf("expected partial declared Go root: %+v", g.Roots[0])
	}
	for _, n := range g.Nodes {
		if n.Category == "root" {
			continue
		}
		if n.Version != "" || n.Status != StatusDeclared || n.DeclaredRange == "" {
			t.Fatalf("go declared inventory must not fabricate selected versions: %+v", n)
		}
	}
	// go.sum must not create nodes or edges.
	for _, n := range g.Nodes {
		if n.Name == "golang.org/x/text" && n.Version == "0.13.0" {
			t.Fatalf("obsolete go.sum entry must not become a graph node: %+v", n)
		}
	}
	if g.Nodes[0].Category != "root" {
		t.Fatalf("expected root first, got %+v", g.Nodes[0])
	}
	// Submit revision-bound go list + go mod graph evidence.
	tree, _ := svc.Build(context.Background(), "p1", "highcode", 0)
	ev := EvidenceSubmission{
		SchemaVersion: "1", ProjectID: "p1", Revision: tree.Revision, TreeDigest: tree.TreeDigest,
		ManifestPath: "go.mod", Ecosystem: "go",
		Collector:     ToolInfo{Name: "go", Version: "go1.27.4"},
		Command:       CommandInfo{Label: "go list -m -json all && go mod graph", Args: []string{"list", "-m", "-json", "all"}},
		Configuration: map[string]any{"goos": "linux", "goarch": "amd64", "moduleSource": "proxy.golang.org", "publicRegistry": true},
		Go: &GoEvidence{
			Modules: []GoModuleEvidence{
				{Path: "example.com/demo", Main: true},
				{Path: "github.com/pkg/errors", Version: "v0.9.1", ReplacePath: "github.com/fork/errors", ReplaceVersion: "v0.9.2"},
				{Path: "golang.org/x/text", Version: "v0.14.0", Indirect: true},
			},
			Graph: []string{
				"example.com/demo@ github.com/pkg/errors@v0.9.1",
				"github.com/pkg/errors@v0.9.1 golang.org/x/text@v0.14.0",
				"example.com/demo go@1.24",
				"go@1.24 toolchain@go1.24",
			},
		},
	}
	summary, err := svc.StoreEvidence(context.Background(), "p1", ev)
	if err != nil {
		t.Fatalf("store go evidence: %v", err)
	}
	if summary.Assurance != "AGENT_REPORTED" || summary.Revision != 1 {
		t.Fatalf("unexpected evidence summary: %+v", summary)
	}
	g2, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	if g2.Roots[0].ResolutionSource != ResolutionAgentReported || g2.Roots[0].Completeness != CompletenessResolved {
		t.Fatalf("expected resolved agent evidence root: %+v", g2.Roots[0])
	}
	foundReplaced := false
	for _, n := range g2.Nodes {
		if n.Name == "github.com/fork/errors" && n.Version == "v0.9.2" && n.SourceKind == "replace" && n.AuditEligible {
			foundReplaced = true
		}
	}
	if !foundReplaced {
		t.Fatalf("expected replaced module with selected version + public eligibility: %+v", g2.Nodes)
	}
	// Stale evidence digest rejected.
	ev.TreeDigest = "deadbeef"
	if _, err := svc.StoreEvidence(context.Background(), "p1", ev); err == nil || !strings.Contains(err.Error(), "stale_evidence") {
		t.Fatalf("expected stale_evidence rejection, got %v", err)
	}
}

func approveAuditScopeForTest(t *testing.T, svc *Service, actorID, projectID, mode string, revision int64, rootID string) (AuditConsentRecord, AuditPreview) {
	t.Helper()
	em := (error)(nil)
	_ = em
	preview, err := svc.PreviewAuditConsent(context.Background(), projectID, mode, revision, rootID, 1)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	rec, err := svc.CreateAuditConsent(context.Background(), actorID, projectID, mode, AuditConsentRequest{
		Revision: preview.Revision, RootID: rootID, Scope: preview.Scope,
		EligibleCount: preview.Eligible, ScopeDigest: preview.ScopeDigest,
	})
	if err != nil {
		t.Fatalf("create consent: %v", err)
	}
	return rec, preview
}

func TestEvidenceIDsAreRevisionBoundAndPersistedSeparately(t *testing.T) {
	ms := newMemSource(map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n",
	})
	svc := NewService(ms, t.TempDir())
	ctx := context.Background()
	g1, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil {
		t.Fatal(err)
	}
	payload := func() *GoEvidence {
		return &GoEvidence{
			Modules: []GoModuleEvidence{
				{Path: "example.com/demo", Main: true},
				{Path: "github.com/google/uuid", Version: "v1.6.0", Indirect: true},
			},
			Graph: []string{"example.com/demo github.com/google/uuid@v1.6.0", "example.com/demo go@1.24", "go@1.24 toolchain@go1.24"},
		}
	}
	ev1, err := svc.StoreEvidence(ctx, "p1", EvidenceSubmission{
		SchemaVersion: "1", ProjectID: "p1", Revision: 1, TreeDigest: g1.TreeDigest,
		ManifestPath: "go.mod", Ecosystem: "go",
		Collector: ToolInfo{Name: "go", Version: "go1.27.5"}, Command: CommandInfo{Label: "go list -m -json all && go mod graph"},
		Configuration: map[string]any{"moduleSource": "proxy.golang.org", "publicRegistry": true},
		Go:            payload(),
	})
	if err != nil {
		t.Fatalf("store r1 evidence: %v", err)
	}
	ms.addRevision(2, map[string]string{
		"go.mod": "// revision 2\nmodule example.com/demo\n\ngo 1.24\n\nrequire github.com/google/uuid v1.6.0\n",
	})
	g2, err := svc.Build(ctx, "p1", "highcode", 2)
	if err != nil {
		t.Fatal(err)
	}
	ev2, err := svc.StoreEvidence(ctx, "p1", EvidenceSubmission{
		SchemaVersion: "1", ProjectID: "p1", Revision: 2, TreeDigest: g2.TreeDigest,
		ManifestPath: "go.mod", Ecosystem: "go",
		Collector: ToolInfo{Name: "go", Version: "go1.27.5"}, Command: CommandInfo{Label: "go list -m -json all && go mod graph"},
		Configuration: map[string]any{"moduleSource": "proxy.golang.org", "publicRegistry": true},
		Go:            payload(),
	})
	if err != nil {
		t.Fatalf("store r2 evidence: %v", err)
	}
	if ev1.ID == ev2.ID {
		t.Fatalf("identical evidence payloads at different revisions must keep distinct IDs, got %s", ev1.ID)
	}
	for _, rev := range []int64{1, 2} {
		g, err := svc.Build(ctx, "p1", "highcode", rev)
		if err != nil {
			t.Fatal(err)
		}
		if g.Roots[0].Completeness != CompletenessResolved || len(g.Roots[0].Issues) != 0 {
			t.Fatalf("revision %d should resolve with toolchain pseudo-modules ignored: %+v issues=%+v", rev, g.Roots[0], g.Roots[0].Issues)
		}
		found := false
		for _, n := range g.Nodes {
			if n.Name == "github.com/google/uuid" && n.Version == "v1.6.0" {
				found = true
			}
		}
		if !found {
			t.Fatalf("revision %d missing resolved uuid node", rev)
		}
	}
	g1Reloaded, err := svc.Build(ctx, "p1", "highcode", 1)
	if err != nil || len(g1Reloaded.Evidence) != 1 || g1Reloaded.Evidence[0].Revision != 1 || g1Reloaded.Evidence[0].ID != ev1.ID {
		t.Fatalf("revision 1 evidence must remain intact after storing revision 2: %+v err=%v", g1Reloaded.Evidence, err)
	}
}

func TestAuditConsentAndPartialStatesWithMockOSV(t *testing.T) {
	var queries []map[string]any
	failDetails := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var body struct {
				Queries []map[string]any `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			queries = body.Queries
			w.Header().Set("Content-Type", "application/json")
			results := make([]map[string]any, len(body.Queries))
			if len(results) > 0 {
				results[0] = map[string]any{"vulns": []map[string]any{{"id": "GHSA-aaaa-bbbb-cccc", "modified": "2026-01-01T00:00:00Z"}, {"id": "OSV-WITHDRAWN"}}}
			}
			for i := 1; i < len(results); i++ {
				results[i] = map[string]any{"vulns": []any{}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case "/v1/vulns/GHSA-aaaa-bbbb-cccc":
			if failDetails {
				http.Error(w, "nope", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"GHSA-aaaa-bbbb-cccc","summary":"Prototype pollution","aliases":["CVE-2026-0001"],"modified":"2026-01-01T00:00:00Z","severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}],"affected":[{"package":{"ecosystem":"npm","name":"pkg-a"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"1.2.5"}]}]}]}`))
		case "/v1/vulns/OSV-WITHDRAWN":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"OSV-WITHDRAWN","summary":"Old","withdrawn":"2025-01-01T00:00:00Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	files := map[string]string{
		"package.json":      `{"name":"demo","dependencies":{"pkg-a":"^1.0.0","pkg-a-dup": "npm:pkg-a@^1.0.0"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.2.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz"},"node_modules/pkg-a-dup":{"name":"pkg-a","version":"1.2.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.2.0.tgz"}}}`,
		"go.mod":            "module example.com/demo\n\ngo 1.24\n",
	}
	ms := newMemSource(files)
	svc := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(srv.URL)), WithAuditTTL(time.Hour))
	g, err := svc.Build(context.Background(), "p1", "highcode", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Boolean confirm alone (even with coordinates) must fail closed and perform no network request.
	if _, err := svc.StartAudit(context.Background(), "p1", "p1", "highcode", AuditRequest{Revision: g.Revision, Confirm: true, Coordinates: []PackageCoord{{Ecosystem: "npm", Name: "pkg-a", Version: "1.2.0"}}}); err == nil || !strings.Contains(err.Error(), "consent_required") {
		t.Fatalf("expected consent_required for confirm-only start, got %v", err)
	}
	if len(queries) != 0 {
		t.Fatalf("unapproved start must not send an OSV query, got %d", len(queries))
	}
	consent, preview := approveAuditScopeForTest(t, svc, "p1", "p1", "highcode", g.Revision, "")
	if preview.Eligible != 1 || consent.Scope != AuditConsentScopeAllEligible || consent.EligibleCount != 1 {
		t.Fatalf("unexpected consent preview/record: preview=%+v consent=%+v", preview, consent)
	}
	if _, err := svc.StartAudit(context.Background(), "other-actor", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true}); err == nil || !strings.Contains(err.Error(), "consent_actor_mismatch") {
		t.Fatalf("expected actor mismatch rejection, got %v", err)
	}
	if _, err := svc.StartAudit(context.Background(), "p1", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true, Coordinates: []PackageCoord{{Ecosystem: "npm", Name: "pkg-a", Version: "1.2.0"}}}); err == nil || !strings.Contains(err.Error(), "consent_scope_changed") {
		t.Fatalf("expected coordinates widening rejection, got %v", err)
	}
	// Evidence change at the same revision must invalidate the consent snapshot binding before scanning.
	if _, err := svc.StoreEvidence(context.Background(), "p1", EvidenceSubmission{
		SchemaVersion: "1", ProjectID: "p1", Revision: g.Revision, TreeDigest: g.TreeDigest,
		ManifestPath: "go.mod", Ecosystem: "go",
		Collector: ToolInfo{Name: "go", Version: "go1.27.4"}, Command: CommandInfo{Label: "go list -m -json all"},
		Go: &GoEvidence{Modules: []GoModuleEvidence{{Path: "example.com/demo", Main: true}}, Graph: []string{"example.com/demo@"}},
	}); err != nil {
		t.Fatalf("store evidence: %v", err)
	}
	if _, err := svc.StartAudit(context.Background(), "p1", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true}); err == nil || !strings.Contains(err.Error(), "consent_scope_changed") {
		t.Fatalf("expected evidence change to invalidate consent, got %v", err)
	}
	// Approved scope works and network request uses exact coordinated payload.
	consent, _ = approveAuditScopeForTest(t, svc, "p1", "p1", "highcode", g.Revision, "")
	rec, err := svc.StartAudit(context.Background(), "p1", "p1", "highcode", AuditRequest{ConsentID: consent.ID, Revision: g.Revision, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != "scanning" {
		// Fast mock may finish before return; poll either way.
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, err := svc.GetAudit("p1", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if cur.Status != "scanning" {
			rec = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(queries) != 1 {
		t.Fatalf("expected duplicate package coordinate deduped to one query, got %d", len(queries))
	}
	if queries[0]["version"] != "1.2.0" || queries[0]["package"].(map[string]any)["ecosystem"] != "npm" {
		t.Fatalf("unexpected OSV query body: %+v", queries[0])
	}
	if rec.Status != "completed" {
		t.Fatalf("expected completed scan, got %s error=%+v summary=%+v exclusions=%+v issues=%+v coverage=%+v roots=%+v", rec.Status, rec.Error, rec.AuditSummary, rec.Exclusions, g.Issues, g.Coverage, g.Roots)
	}
	if len(rec.Findings) != 1 || rec.Findings[0].AdvisoryID != "GHSA-aaaa-bbbb-cccc" || rec.Findings[0].Severity != "critical" {
		t.Fatalf("unexpected normalized finding: %+v", rec.Findings)
	}
	if len(rec.Findings[0].Instances) != 2 || rec.Findings[0].FixedVersions[0] != "1.2.5" {
		t.Fatalf("finding should preserve both instances and fixed version: %+v", rec.Findings[0])
	}
	if rec.Findings[0].CVSSScore == nil || *rec.Findings[0].CVSSScore != 9.8 {
		t.Fatalf("expected CVSS 9.8, got %+v", rec.Findings[0].CVSSScore)
	}

	// Detail failure must not produce a clean result.
	failDetails = true
	svc2 := NewService(ms, t.TempDir(), WithOSVClient(NewOSVClientWithBaseURL(srv.URL)))
	consent2, _ := approveAuditScopeForTest(t, svc2, "p1", "p1", "highcode", g.Revision, "")
	rec2, err := svc2.StartAudit(context.Background(), "p1", "p1", "highcode", AuditRequest{ConsentID: consent2.ID, Revision: g.Revision, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := svc2.GetAudit("p1", rec2.ID)
		if cur.Status != "scanning" {
			rec2 = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rec2.Status == "completed" || rec2.Status == "failed" && len(rec2.Findings) > 0 {
		t.Fatalf("detail failure must be partial/failed, not clean: %+v", rec2.AuditSummary)
	}
	if rec2.Error == nil {
		t.Fatalf("failed detail must include safe error: %+v", rec2)
	}
}

func TestAuditPreviewPaginationAndScopeBinding(t *testing.T) {
	var pkgDeps, lockPkgs []string
	for i := 0; i < 55; i++ {
		name := "pkg-" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		pkgDeps = append(pkgDeps, `"`+name+`":"^1.0.0"`)
		lockPkgs = append(lockPkgs, `"node_modules/`+name+`":{"version":"1.0.0","resolved":"https://registry.npmjs.org/`+name+`/-/`+name+`-1.0.0.tgz"}`)
	}
	files := map[string]string{
		"package.json":      `{"name":"many","dependencies":{` + strings.Join(pkgDeps, ",") + `}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{` + strings.Join(lockPkgs, ",") + `}}`,
	}
	svc := NewService(newMemSource(files), t.TempDir())
	page1, err := svc.PreviewAuditConsent(context.Background(), "p1", "highcode", 1, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if page1.Eligible != 55 || len(page1.Coordinates) != 50 || !page1.HasMore || page1.NextCursor != "2" || page1.PageSize != 50 {
		t.Fatalf("unexpected preview page 1: eligible=%d len=%d hasMore=%v next=%q", page1.Eligible, len(page1.Coordinates), page1.HasMore, page1.NextCursor)
	}
	page2, err := svc.PreviewAuditConsent(context.Background(), "p1", "highcode", 1, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Coordinates) != 5 || page2.HasMore || page2.NextCursor != "" || page2.ScopeDigest != page1.ScopeDigest {
		t.Fatalf("unexpected preview page 2: len=%d hasMore=%v digestEqual=%v", len(page2.Coordinates), page2.HasMore, page2.ScopeDigest == page1.ScopeDigest)
	}
	seen := map[string]bool{}
	for _, c := range append(page1.Coordinates, page2.Coordinates...) {
		seen[c.Ecosystem+"|"+c.Name+"|"+c.Version] = true
	}
	if len(seen) != 55 {
		t.Fatalf("complete preview must cover all 55 unique coordinates, got %d", len(seen))
	}
	if _, err := svc.PreviewAuditConsent(context.Background(), "p1", "highcode", 1, "", 3); err == nil || !strings.Contains(err.Error(), "invalid_cursor") {
		t.Fatalf("expected invalid_cursor past final page, got %v", err)
	}
	// Stale count/digest must be rejected.
	if _, err := svc.CreateAuditConsent(context.Background(), "actor-1", "p1", "highcode", AuditConsentRequest{Revision: 1, Scope: AuditConsentScopeAllEligible, EligibleCount: 54, ScopeDigest: page1.ScopeDigest}); err == nil || !strings.Contains(err.Error(), "consent_scope_changed") {
		t.Fatalf("expected stale count rejection, got %v", err)
	}
	if _, err := svc.CreateAuditConsent(context.Background(), "actor-1", "p1", "highcode", AuditConsentRequest{Revision: 1, RootID: "npm:.", Scope: AuditConsentScopeAllEligible, EligibleCount: 55, ScopeDigest: page1.ScopeDigest}); err == nil || !strings.Contains(err.Error(), "consent_scope_changed") {
		t.Fatalf("expected scope digest root binding rejection, got %v", err)
	}
	if _, err := svc.CreateAuditConsent(context.Background(), "", "p1", "highcode", AuditConsentRequest{Revision: 1, Scope: AuditConsentScopeAllEligible, EligibleCount: 55, ScopeDigest: page1.ScopeDigest}); err == nil || !strings.Contains(err.Error(), "consent_actor_required") {
		t.Fatalf("expected actor requirement, got %v", err)
	}
	rec, err := svc.CreateAuditConsent(context.Background(), "actor-1", "p1", "highcode", AuditConsentRequest{Revision: 1, Scope: AuditConsentScopeAllEligible, EligibleCount: 55, ScopeDigest: page1.ScopeDigest})
	if err != nil || rec.Scope != AuditConsentScopeAllEligible || rec.EligibleCount != 55 {
		t.Fatalf("expected valid consent record, got %+v err=%v", rec, err)
	}
	// Different project, missing actor, or missing confirmation rejects before any scan.
	if _, err := svc.StartAudit(context.Background(), "actor-1", "p2", "highcode", AuditRequest{ConsentID: rec.ID, Revision: 1, Confirm: true}); err == nil || !strings.Contains(err.Error(), "consent_project_mismatch") {
		t.Fatalf("expected project mismatch rejection, got %v", err)
	}
	if _, err := svc.StartAudit(context.Background(), "", "p1", "highcode", AuditRequest{ConsentID: rec.ID, Revision: 1, Confirm: true}); err == nil || !strings.Contains(err.Error(), "consent_actor_required") {
		t.Fatalf("expected missing actor rejection, got %v", err)
	}
	if _, err := svc.StartAudit(context.Background(), "actor-1", "p1", "highcode", AuditRequest{ConsentID: rec.ID, Revision: 1, Confirm: false}); err == nil || !strings.Contains(err.Error(), "consent_required") {
		t.Fatalf("expected missing confirmation rejection, got %v", err)
	}
}

func TestDiffAndUnresolvedUnknownStates(t *testing.T) {
	ms := newMemSource(map[string]string{
		"package.json":      `{"name":"demo","dependencies":{"pkg-a":"^1.0.0","pkg-b":"^1.0.0"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.0.0.tgz"},"node_modules/pkg-b":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-b/-/pkg-b-1.0.0.tgz"}}}`,
	})
	ms.addRevision(2, map[string]string{
		"package.json":      `{"name":"demo","dependencies":{"pkg-a":"^1.1.0","pkg-c":"^1.0.0"}}`,
		"package-lock.json": `{"lockfileVersion":3,"packages":{"node_modules/pkg-a":{"version":"1.1.0","resolved":"https://registry.npmjs.org/pkg-a/-/pkg-a-1.1.0.tgz"},"node_modules/pkg-c":{"version":"1.0.0","resolved":"https://registry.npmjs.org/pkg-c/-/pkg-c-1.0.0.tgz"}}}`,
	})
	// Revision 3 has missing lock -> partial; diff 2 -> 3 must not report false removals.
	ms.addRevision(3, map[string]string{
		"package.json": `{"name":"demo","dependencies":{"pkg-a":"^1.1.0","pkg-c":"^1.0.0"}}`,
	})
	svc := NewService(ms, t.TempDir())
	diff, err := svc.Diff(context.Background(), "p1", "highcode", 1, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changed) != 1 || diff.Changed[0].Name != "pkg-a" || diff.Changed[0].ToVersion != "1.1.0" {
		t.Fatalf("expected pkg-a changed: %+v", diff.Changed)
	}
	if len(diff.Added) != 1 || diff.Added[0].Name != "pkg-c" || len(diff.Removed) != 1 || diff.Removed[0].Name != "pkg-b" {
		t.Fatalf("expected pkg-c added / pkg-b removed: %+v %+v", diff.Added, diff.Removed)
	}
	unknownDiff, err := svc.Diff(context.Background(), "p1", "highcode", 2, 3, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(unknownDiff.Removed) != 0 || len(unknownDiff.Unknown) == 0 {
		t.Fatalf("partial target revision must produce unknown instead of false removals: %+v", unknownDiff)
	}
}
