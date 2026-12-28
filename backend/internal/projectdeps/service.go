package projectdeps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

// Source is the canonical immutable source snapshot reader implemented by sourcefiles.Service.
type Source interface {
	TreeAtRevision(ctx context.Context, projectID string, revision int64) (sourcefiles.TreeResponse, error)
	ReadRawFile(ctx context.Context, projectID, relPath string, revision int64) ([]byte, sourcefiles.FileContent, error)
}

type cacheEntry struct {
	graph Graph
	order int64
}

type Service struct {
	source  Source
	dataDir string
	now     func() time.Time

	cacheMu    sync.Mutex
	cache      map[string]*cacheEntry
	cacheSeq   int64
	cacheLimit int
	buildGroup singleflight.Group

	evidenceMu sync.RWMutex
	evidence   map[string][]storedEvidence

	consentMu sync.Mutex
	consents  map[string]*AuditConsentRecord

	eventsMu sync.RWMutex
	events   *studio.EventBus

	osv            *OSVClient
	auditStore     *auditStore
	auditTTL       time.Duration
	scanSem        chan struct{}
	scanMu         sync.Mutex
	activeAudits   map[string]string
	pendingScans   int
	scanTimeout    time.Duration
	scanMaxPending int
}

type Option func(*Service)

func WithOSVClient(c *OSVClient) Option       { return func(s *Service) { s.osv = c } }
func WithClock(now func() time.Time) Option   { return func(s *Service) { s.now = now } }
func WithAuditTTL(ttl time.Duration) Option   { return func(s *Service) { s.auditTTL = ttl } }
func WithAuditTimeout(d time.Duration) Option { return func(s *Service) { s.scanTimeout = d } }

// NewService creates the shared dependency service. dataDir is the Workspace projects directory
// used to persist evidence metadata and audit records under the owning project directory.
func NewService(source Source, dataDir string, opts ...Option) *Service {
	s := &Service{
		source:         source,
		dataDir:        strings.TrimSpace(dataDir),
		now:            func() time.Time { return time.Now().UTC() },
		cache:          make(map[string]*cacheEntry),
		cacheLimit:     64,
		evidence:       make(map[string][]storedEvidence),
		consents:       make(map[string]*AuditConsentRecord),
		auditTTL:       24 * time.Hour,
		scanSem:        make(chan struct{}, auditMaxConcurrentScans),
		activeAudits:   make(map[string]string),
		scanTimeout:    AuditScanTimeout,
		scanMaxPending: auditMaxPendingScans,
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.osv == nil {
		s.osv = NewOSVClient()
	}
	if s.scanTimeout <= 0 {
		s.scanTimeout = AuditScanTimeout
	}
	if s.scanMaxPending < 0 {
		s.scanMaxPending = 0
	}
	s.auditStore = newAuditStore()
	return s
}

func (s *Service) Now() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

// SnapshotIDFor exposes deterministic snapshot identity for tests and handlers.
func SnapshotIDFor(projectID string, revision int64, treeDigest string) string {
	return makeSnapshotID(projectID, revision, treeDigest)
}

// Build returns the normalized dependency graph for an immutable source revision.
// revision <= 0 captures the current committed revision at operation start.
func (s *Service) Build(ctx context.Context, projectID, authoringMode string, revision int64) (Graph, error) {
	if s.source == nil {
		return Graph{}, errors.New("dependency source reader is not configured")
	}
	tree, err := s.source.TreeAtRevision(ctx, projectID, revision)
	if err != nil {
		return Graph{}, err
	}
	if tree.Revision <= 0 {
		// A High-Code project with no canonical revision should still be reported as an empty graph.
		g := Graph{
			SchemaVersion:       schemaVersion(),
			ParserSchemaVersion: ParserSchemaVersion,
			SnapshotID:          makeSnapshotID(projectID, 0, tree.TreeDigest),
			ProjectID:           projectID,
			AuthoringMode:       normalizeMode(authoringMode),
			Revision:            0,
			TreeDigest:          tree.TreeDigest,
			CapturedAt:          nowRFC3339(s.Now()),
			Roots:               []Root{},
			Nodes:               []Node{},
			Edges:               []Edge{},
			Issues:              []Issue{},
			Evidence:            []EvidenceSummary{},
		}
		g.Coverage = Coverage{Completeness: CompletenessEmpty}
		g.Counts = deriveCounts(&g)
		return g, nil
	}
	resourceFingerprint := syncstate.Fingerprint(s.dataDir, projectID, syncstate.ResourceDependencies)
	key := fmt.Sprintf("%s|%d|%s|%s|%s", projectID, tree.Revision, tree.TreeDigest, ParserSchemaVersion, resourceFingerprint)
	if g, ok := s.cacheGet(key); ok {
		return cloneGraph(g), nil
	}
	res, err, _ := s.buildGroup.Do(key, func() (any, error) {
		if cached, ok := s.cacheGet(key); ok {
			return cached, nil
		}
		g, buildErr := s.buildTree(ctx, projectID, authoringMode, tree)
		if buildErr != nil {
			return Graph{}, buildErr
		}
		s.cachePut(key, g)
		return g, nil
	})
	if err != nil {
		return Graph{}, err
	}
	return cloneGraph(res.(Graph)), nil
}

func (s *Service) cacheGet(key string) (Graph, bool) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	entry, ok := s.cache[key]
	if !ok {
		return Graph{}, false
	}
	s.cacheSeq++
	entry.order = s.cacheSeq
	return entry.graph, true
}

func (s *Service) cachePut(key string, g Graph) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	s.cacheSeq++
	s.cache[key] = &cacheEntry{graph: cloneGraph(g), order: s.cacheSeq}
	for len(s.cache) > s.cacheLimit {
		var oldestKey string
		var oldest int64
		for k, v := range s.cache {
			if oldestKey == "" || v.order < oldest {
				oldestKey, oldest = k, v.order
			}
		}
		delete(s.cache, oldestKey)
	}
}

// InvalidateProject clears cached graphs and evidence memory for a project (call on project delete).
func (s *Service) InvalidateProject(projectID string) {
	s.cacheMu.Lock()
	for k := range s.cache {
		if strings.HasPrefix(k, projectID+"|") {
			delete(s.cache, k)
		}
	}
	s.cacheMu.Unlock()
	s.evidenceMu.Lock()
	delete(s.evidence, projectID)
	s.evidenceMu.Unlock()
	s.auditStore.deleteProject(projectID)
	s.deleteProjectConsents(projectID)
	_ = os.RemoveAll(s.projectDataDir(projectID))
}

func cloneGraph(g Graph) Graph {
	out := g
	out.Roots = append([]Root{}, g.Roots...)
	out.Nodes = append([]Node{}, g.Nodes...)
	out.Edges = append([]Edge{}, g.Edges...)
	out.Issues = append([]Issue{}, g.Issues...)
	out.Evidence = append([]EvidenceSummary{}, g.Evidence...)
	out.Audit = nil
	return out
}

func (s *Service) projectDataDir(projectID string) string {
	if s.dataDir == "" || projectID == "" || strings.ContainsAny(projectID, `/\`) {
		return ""
	}
	return filepath.Join(s.dataDir, projectID, "dependency-data")
}

func (s *Service) buildTree(ctx context.Context, projectID, authoringMode string, tree sourcefiles.TreeResponse) (Graph, error) {
	g := Graph{
		SchemaVersion:       schemaVersion(),
		ParserSchemaVersion: ParserSchemaVersion,
		SnapshotID:          makeSnapshotID(projectID, tree.Revision, tree.TreeDigest),
		ProjectID:           projectID,
		AuthoringMode:       normalizeMode(authoringMode),
		Revision:            tree.Revision,
		TreeDigest:          tree.TreeDigest,
		CapturedAt:          nowRFC3339(s.Now()),
		Roots:               []Root{},
		Nodes:               []Node{},
		Edges:               []Edge{},
		Issues:              []Issue{},
		Evidence:            []EvidenceSummary{},
	}
	disc := discoverTree(tree.Files)
	if len(disc.allDirs()) > MaxRoots*4 {
		g.Issues = append(g.Issues, Issue{Code: "root_limit", Detail: "Too many candidate dependency directories; only the first recognized roots are inspected.", Severity: "warning"})
	}

	reader := &snapshotReader{s: s, ctx: ctx, projectID: projectID, revision: tree.Revision, entries: map[string]sourcefiles.FileEntry{}}
	for _, e := range tree.Files {
		reader.entries[e.Path] = e
	}
	evidence := s.evidenceForRevision(projectID, tree.Revision, tree.TreeDigest)
	g.Evidence = s.evidenceSummaries(evidence)
	b := newGraphBuilder(&g, reader, s.Now())
	b.evidence = evidence
	if err := b.discover(disc); err != nil {
		return Graph{}, err
	}
	if err := ctx.Err(); err != nil {
		return Graph{}, err
	}
	if len(g.Roots) == 0 {
		g.Issues = append(g.Issues, Issue{Code: "no_dependencies_detected", Detail: "No supported project manifests were found in this revision.", Severity: "info"})
	}
	finalizeGraph(&g)
	return g, nil
}

type snapshotReader struct {
	s         *Service
	ctx       context.Context
	projectID string
	revision  int64
	entries   map[string]sourcefiles.FileEntry
	cache     map[string][]byte
	total     int64
}

func (r *snapshotReader) read(relPath string) ([]byte, error) {
	if r.cache == nil {
		r.cache = map[string][]byte{}
	}
	if raw, ok := r.cache[relPath]; ok {
		return raw, nil
	}
	entry, ok := r.entries[relPath]
	if !ok {
		return nil, &Error{Code: "manifest_missing", Detail: "Manifest or lockfile is missing at this revision: " + relPath, Status: 404}
	}
	if r.total+entry.Size > MaxManifestBytes {
		return nil, ErrGraphLimit
	}
	raw, fc, err := r.s.source.ReadRawFile(r.ctx, r.projectID, relPath, r.revision)
	if err != nil {
		if errors.Is(err, sourcefiles.ErrNotFound) {
			return nil, &Error{Code: "manifest_missing", Detail: "Manifest or lockfile was not readable at this revision: " + relPath, Status: 404}
		}
		return nil, err
	}
	if fc.Binary {
		return nil, &Error{Code: "invalid_manifest", Detail: "Manifest is not UTF-8 text: " + relPath, Status: 422}
	}
	if entry.SHA256 != "" && fc.SHA256 != "" && entry.SHA256 != fc.SHA256 {
		return nil, ErrRevisionConflict
	}
	r.cache[relPath] = raw
	r.total += int64(len(raw))
	return raw, nil
}

func finalizeGraph(g *Graph) {
	g.Edges = dedupeEdges(g.Edges)
	sortNodesEdges(g)
	g.Counts = deriveCounts(g)
	g.Coverage = Coverage{
		Completeness: deriveCompleteness(g.Roots),
		TotalNodes:   len(g.Nodes),
		TotalEdges:   len(g.Edges),
		Page:         1,
		PageSize:     MaxInteractiveNodes,
	}
	if g.Coverage.Truncated {
		g.Issues = append(g.Issues, Issue{Code: "graph_limit", Detail: "Dependency graph exceeded safe limits; results are partial.", Severity: "warning"})
	}
	for i := range g.Roots {
		if len(g.Roots[i].Issues) == 0 {
			continue
		}
		for _, iss := range g.Roots[i].Issues {
			if iss.File == "" {
				iss.File = g.Roots[i].ManifestPath
			}
			g.Issues = append(g.Issues, iss)
		}
	}
	sort.SliceStable(g.Issues, func(i, j int) bool {
		if g.Issues[i].File != g.Issues[j].File {
			return g.Issues[i].File < g.Issues[j].File
		}
		if g.Issues[i].Code != g.Issues[j].Code {
			return g.Issues[i].Code < g.Issues[j].Code
		}
		return g.Issues[i].Detail < g.Issues[j].Detail
	})
}

// GraphPage applies deterministic pagination or a bounded focus neighborhood to a cached graph.
func GraphPage(g Graph, rootID, nodeID string, depth, page int) Graph {
	full := g
	if rootID != "" {
		g = filterByRoot(g, rootID)
	}
	if nodeID != "" {
		g = focusNeighborhood(g, nodeID, depth)
		g.Coverage.Page = 1
		g.Coverage.PageSize = MaxInteractiveNodes
		g.Coverage.HasMore = false
		g.Coverage.NextCursor = ""
		g.Coverage.TotalNodes = len(g.Nodes)
		g.Coverage.TotalEdges = len(g.Edges)
		g.Coverage.Truncated = g.Coverage.Truncated || len(g.Nodes) < len(full.Nodes)
		return g
	}
	totalNodes := len(g.Nodes)
	totalEdges := len(g.Edges)
	if totalNodes <= MaxInteractiveNodes {
		g.Coverage.Page = 1
		g.Coverage.PageSize = MaxInteractiveNodes
		g.Coverage.TotalNodes = totalNodes
		g.Coverage.TotalEdges = totalEdges
		g.Coverage.HiddenNodes = 0
		g.Coverage.HiddenEdges = 0
		g.Coverage.HasMore = false
		g.Coverage.NextCursor = ""
		return g
	}
	if page < 1 {
		page = 1
	}
	start := (page - 1) * MaxInteractiveNodes
	if start >= totalNodes {
		start = 0
		page = 1
	}
	end := start + MaxInteractiveNodes
	if end > totalNodes {
		end = totalNodes
	}
	pageNodes := append([]Node{}, g.Nodes[start:end]...)
	include := make(map[string]bool, len(pageNodes))
	for _, n := range pageNodes {
		include[n.InstanceID] = true
	}
	edges := make([]Edge, 0, len(g.Edges))
	for _, e := range g.Edges {
		if include[e.FromID] && include[e.ToID] {
			edges = append(edges, e)
			if len(edges) >= MaxInteractiveEdges {
				break
			}
		}
	}
	g.Nodes = pageNodes
	g.Edges = edges
	g.Coverage.Page = page
	g.Coverage.PageSize = MaxInteractiveNodes
	g.Coverage.TotalNodes = totalNodes
	g.Coverage.TotalEdges = totalEdges
	g.Coverage.HiddenNodes = totalNodes - len(pageNodes)
	g.Coverage.HiddenEdges = totalEdges - len(edges)
	g.Coverage.HasMore = end < totalNodes
	g.Coverage.NextCursor = ""
	if g.Coverage.HasMore {
		g.Coverage.NextCursor = fmt.Sprintf("%d", page+1)
	}
	g.Coverage.Truncated = true
	return g
}

func filterByRoot(g Graph, rootID string) Graph {
	out := g
	out.Nodes = nil
	out.Edges = nil
	include := map[string]bool{}
	for _, n := range g.Nodes {
		if n.RootID == rootID {
			out.Nodes = append(out.Nodes, n)
			include[n.InstanceID] = true
		}
	}
	for _, e := range g.Edges {
		if include[e.FromID] && include[e.ToID] {
			out.Edges = append(out.Edges, e)
		}
	}
	out.Roots = nil
	for _, r := range g.Roots {
		if r.RootID == rootID {
			out.Roots = append(out.Roots, r)
		}
	}
	out.Counts = deriveCounts(&out)
	out.Coverage.TotalNodes = len(out.Nodes)
	out.Coverage.TotalEdges = len(out.Edges)
	return out
}

func focusNeighborhood(g Graph, nodeID string, depth int) Graph {
	if depth <= 0 {
		depth = 2
	}
	if depth > 6 {
		depth = 6
	}
	include := map[string]bool{nodeID: true}
	type qitem struct {
		id string
		d  int
	}
	queue := []qitem{{id: nodeID}}
	adj := map[string][]string{}
	rev := map[string][]string{}
	for _, e := range g.Edges {
		adj[e.FromID] = append(adj[e.FromID], e.ToID)
		rev[e.ToID] = append(rev[e.ToID], e.FromID)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.d >= depth {
			continue
		}
		for _, next := range append(append([]string{}, rev[cur.id]...), adj[cur.id]...) {
			if !include[next] {
				include[next] = true
				queue = append(queue, qitem{id: next, d: cur.d + 1})
			}
		}
	}
	out := g
	out.Nodes = nil
	for _, n := range g.Nodes {
		if include[n.InstanceID] {
			out.Nodes = append(out.Nodes, n)
		}
	}
	out.Edges = nil
	for _, e := range g.Edges {
		if include[e.FromID] && include[e.ToID] {
			out.Edges = append(out.Edges, e)
		}
	}
	out.Coverage.TotalNodes = len(out.Nodes)
	out.Coverage.TotalEdges = len(out.Edges)
	out.Coverage.Truncated = len(out.Nodes) < len(g.Nodes)
	out.Coverage.HiddenNodes = len(g.Nodes) - len(out.Nodes)
	out.Coverage.HiddenEdges = len(g.Edges) - len(out.Edges)
	return out
}

// ListNodes returns deterministic filtered list records with pagination.
func ListNodes(g Graph, rootID, query, filter string, cursor int) ([]NodeSummary, int, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]NodeSummary, 0, MaxListPage)
	total := 0
	for _, n := range g.Nodes {
		if rootID != "" && n.RootID != rootID {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(n.Name), q) &&
			!strings.Contains(strings.ToLower(n.Version), q) &&
			!strings.Contains(strings.ToLower(n.PURL), q) &&
			!strings.Contains(strings.ToLower(n.RootID), q) {
			continue
		}
		switch filter {
		case "direct":
			if !n.Direct || n.Category == "root" {
				continue
			}
		case "transitive":
			if n.Category != "transitive" {
				continue
			}
		case "unresolved":
			if n.Status == StatusResolved || n.Category == "root" {
				continue
			}
		case "findings":
			if g.Audit == nil || !nodeHasFinding(g.Audit, n.InstanceID) {
				continue
			}
		}
		total++
		if total-1 < cursor || len(out) >= MaxListPage {
			continue
		}
		out = append(out, NodeSummary{
			InstanceID: n.InstanceID, RootID: n.RootID, Ecosystem: n.Ecosystem,
			Name: n.Name, Version: n.Version, DeclaredRange: n.DeclaredRange,
			PURL: n.PURL, SourceKind: n.SourceKind, Direct: n.Direct, Scope: n.Scope,
			Status: n.Status, Category: n.Category, ManifestPath: n.ManifestPath, Line: n.Line,
		})
	}
	return out, total, total > cursor+len(out)
}

func nodeHasFinding(a *AuditSummary, nodeID string) bool {
	// AuditSummary carries counts only; callers needing instance filtering use AuditRecord.Findings.
	return a != nil && a.AffectedInstances > 0
}

// SaveEvidence persists validated evidence and returns its summary. It is called by StoreEvidence after validation.
func (s *Service) persistEvidence(projectID string, rec storedEvidence) error {
	dir := s.projectDataDir(projectID)
	if dir == "" {
		s.evidenceMu.Lock()
		s.evidence[projectID] = append(s.evidence[projectID], rec)
		s.evidenceMu.Unlock()
		return nil
	}
	evDir := filepath.Join(dir, "evidence")
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(evDir, rec.Summary.ID+".json")
	if err := writeDurableFile(target, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	s.evidenceMu.Lock()
	if !s.hasEvidenceLocked(projectID, rec.Summary.ID) {
		s.evidence[projectID] = append(s.evidence[projectID], rec)
	}
	s.evidenceMu.Unlock()
	return nil
}

func (s *Service) hasEvidenceLocked(projectID, id string) bool {
	for _, rec := range s.evidence[projectID] {
		if rec.Summary.ID == id {
			return true
		}
	}
	return false
}

func (s *Service) loadEvidence(projectID string) []storedEvidence {
	s.evidenceMu.RLock()
	mem := append([]storedEvidence{}, s.evidence[projectID]...)
	s.evidenceMu.RUnlock()
	dir := s.projectDataDir(projectID)
	if dir == "" {
		return mem
	}
	evDir := filepath.Join(dir, "evidence")
	entries, err := os.ReadDir(evDir)
	if err != nil {
		return mem
	}
	seen := map[string]bool{}
	for _, rec := range mem {
		seen[rec.Summary.ID] = true
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(evDir, entry.Name()))
		if err != nil || len(raw) > MaxEvidenceBytes+4096 {
			continue
		}
		var rec storedEvidence
		if err := json.Unmarshal(raw, &rec); err != nil {
			continue
		}
		if rec.Summary.ID == "" || seen[rec.Summary.ID] {
			continue
		}
		seen[rec.Summary.ID] = true
		mem = append(mem, rec)
		if len(mem) > 200 {
			break
		}
	}
	sort.SliceStable(mem, func(i, j int) bool { return mem[i].Summary.ID < mem[j].Summary.ID })
	return mem
}

func (s *Service) evidenceForRevision(projectID string, revision int64, treeDigest string) []storedEvidence {
	all := s.loadEvidence(projectID)
	out := make([]storedEvidence, 0, len(all))
	for _, rec := range all {
		if rec.Summary.Revision == revision && rec.Summary.TreeDigest == treeDigest {
			out = append(out, rec)
		}
	}
	return out
}

func (s *Service) evidenceSummaries(recs []storedEvidence) []EvidenceSummary {
	out := make([]EvidenceSummary, 0, len(recs))
	for _, rec := range recs {
		out = append(out, rec.Summary)
	}
	return out
}
