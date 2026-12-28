// Package projectdeps provides deterministic, read-only dependency discovery,
// normalized graph construction, revision diffing, agent evidence validation and
// opt-in OSV advisory lookup for High-Code Workspace projects.
package projectdeps

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	ParserSchemaVersion = "2026-12-28.1"
	MaxRoots            = 64
	MaxManifestBytes    = 16 << 20
	MaxNodes            = 20000
	MaxEdges            = 80000
	MaxInteractiveNodes = 200
	MaxInteractiveEdges = 800
	MaxListPage         = 200
	MaxEvidenceBytes    = 4 << 20
)

const (
	CompletenessResolved    = "resolved"
	CompletenessPartial     = "partial"
	CompletenessUnsupported = "unsupported"
	CompletenessEmpty       = "empty"
	CompletenessError       = "error"
)

const (
	ResolutionLockfile      = "canonical_lockfile"
	ResolutionManifest      = "declared_manifest"
	ResolutionAgentReported = "agent_reported_resolution"
	ResolutionNone          = "none"
)

const (
	ScopeRuntime     = "runtime"
	ScopeDev         = "dev"
	ScopeBuild       = "build"
	ScopeTest        = "test"
	ScopeOptional    = "optional"
	ScopePeer        = "peer"
	ScopeUnknown     = "unknown"
	StatusResolved   = "resolved"
	StatusDeclared   = "declared"
	StatusUnresolved = "unresolved"
)

type Root struct {
	RootID           string   `json:"rootId"`
	Ecosystem        string   `json:"ecosystem"`
	ManifestPath     string   `json:"manifestPath"`
	LockfilePath     string   `json:"lockfilePath,omitempty"`
	MemberManifests  []string `json:"memberManifests,omitempty"`
	ResolutionSource string   `json:"resolutionSource"`
	Completeness     string   `json:"completeness"`
	Reason           string   `json:"reason,omitempty"`
	DeclaredCount    int      `json:"declaredCount"`
	ManifestDigest   string   `json:"manifestDigest,omitempty"`
	LockDigest       string   `json:"lockDigest,omitempty"`
	Parser           string   `json:"parser,omitempty"`
	Issues           []Issue  `json:"issues,omitempty"`
}

type Node struct {
	InstanceID    string   `json:"instanceId"`
	RootID        string   `json:"rootId"`
	Ecosystem     string   `json:"ecosystem"`
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	DeclaredRange string   `json:"declaredRange,omitempty"`
	PURL          string   `json:"purl,omitempty"`
	SourceKind    string   `json:"sourceKind"`
	Source        string   `json:"source,omitempty"`
	Direct        bool     `json:"direct"`
	Scope         string   `json:"scope"`
	Status        string   `json:"status"`
	Category      string   `json:"category"`
	Location      string   `json:"location,omitempty"`
	ManifestPath  string   `json:"manifestPath,omitempty"`
	Line          int      `json:"line,omitempty"`
	EvidenceRefs  []string `json:"evidenceRefs,omitempty"`
	AuditEligible bool     `json:"auditEligible,omitempty"`
	AuditExcluded string   `json:"auditExcluded,omitempty"`
}

type Edge struct {
	FromID      string `json:"fromId"`
	ToID        string `json:"toId"`
	Kind        string `json:"kind"`
	Requirement string `json:"requirement,omitempty"`
	Conditions  string `json:"conditions,omitempty"`
	Evidence    string `json:"evidence,omitempty"`
}

type Issue struct {
	Code     string `json:"code"`
	Detail   string `json:"detail"`
	File     string `json:"file,omitempty"`
	Severity string `json:"severity,omitempty"`
}

type Counts struct {
	Instances          int `json:"instances"`
	UniqueCoordinates  int `json:"uniqueCoordinates"`
	Direct             int `json:"direct"`
	Unresolved         int `json:"unresolved"`
	Findings           int `json:"findings"`
	DistinctAdvisories int `json:"distinctAdvisories"`
	Roots              int `json:"roots"`
}

type Coverage struct {
	Completeness string `json:"completeness"`
	Truncated    bool   `json:"truncated"`
	HiddenNodes  int    `json:"hiddenNodes"`
	HiddenEdges  int    `json:"hiddenEdges"`
	TotalNodes   int    `json:"totalNodes"`
	TotalEdges   int    `json:"totalEdges"`
	Page         int    `json:"page"`
	PageSize     int    `json:"pageSize"`
	HasMore      bool   `json:"hasMore"`
	NextCursor   string `json:"nextCursor,omitempty"`
}

type EvidenceSummary struct {
	ID            string         `json:"id"`
	Ecosystem     string         `json:"ecosystem"`
	ManifestPath  string         `json:"manifestPath"`
	Revision      int64          `json:"revision"`
	TreeDigest    string         `json:"treeDigest"`
	ReportedAt    string         `json:"reportedAt"`
	Collector     string         `json:"collector"`
	CollectorVer  string         `json:"collectorVersion,omitempty"`
	Command       string         `json:"command,omitempty"`
	Configuration map[string]any `json:"configuration,omitempty"`
	OutputDigest  string         `json:"outputDigest,omitempty"`
	Assurance     string         `json:"assurance"`
	Digest        string         `json:"digest"`
}

type Graph struct {
	SchemaVersion       string            `json:"schemaVersion"`
	ParserSchemaVersion string            `json:"parserSchemaVersion"`
	SnapshotID          string            `json:"snapshotId"`
	ProjectID           string            `json:"projectId"`
	AuthoringMode       string            `json:"authoringMode"`
	Revision            int64             `json:"revision"`
	TreeDigest          string            `json:"treeDigest"`
	CapturedAt          string            `json:"capturedAt"`
	Roots               []Root            `json:"roots"`
	Nodes               []Node            `json:"nodes"`
	Edges               []Edge            `json:"edges"`
	Issues              []Issue           `json:"issues"`
	Counts              Counts            `json:"counts"`
	Coverage            Coverage          `json:"coverage"`
	Evidence            []EvidenceSummary `json:"evidence"`
	// Audit is attached per request from the audit store; it is never fetched over the network while building a graph.
	Audit *AuditSummary `json:"audit,omitempty"`
}

// GraphResponse is the interactive (bounded) graph response returned by the graph endpoint.
type GraphResponse struct {
	Graph
}

type NodeSummary struct {
	InstanceID    string `json:"instanceId"`
	RootID        string `json:"rootId"`
	Ecosystem     string `json:"ecosystem"`
	Name          string `json:"name"`
	Version       string `json:"version"`
	DeclaredRange string `json:"declaredRange,omitempty"`
	PURL          string `json:"purl,omitempty"`
	SourceKind    string `json:"sourceKind"`
	Direct        bool   `json:"direct"`
	Scope         string `json:"scope"`
	Status        string `json:"status"`
	Category      string `json:"category"`
	ManifestPath  string `json:"manifestPath,omitempty"`
	Line          int    `json:"line,omitempty"`
}

type Finding struct {
	AdvisoryID    string       `json:"advisoryId"`
	AdvisoryIDs   []string     `json:"advisoryIds,omitempty"`
	Aliases       []string     `json:"aliases,omitempty"`
	Summary       string       `json:"summary"`
	Severity      string       `json:"severity"`
	CVSSScore     *float64     `json:"cvssScore,omitempty"`
	AffectedRange string       `json:"affectedRange,omitempty"`
	FixedVersions []string     `json:"fixedVersions,omitempty"`
	Published     string       `json:"published,omitempty"`
	Modified      string       `json:"modified,omitempty"`
	Withdrawn     string       `json:"withdrawn,omitempty"`
	SourceURL     string       `json:"sourceUrl"`
	Instances     []FindingRef `json:"instances"`
	Package       PackageCoord `json:"package"`
}

type FindingRef struct {
	NodeID    string `json:"nodeId"`
	RootID    string `json:"rootId"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Ecosystem string `json:"ecosystem"`
}

type PackageCoord struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
}

type AuditExclusion struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Reason    string `json:"reason"`
}

type AuditError struct {
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Retryable bool   `json:"retryable"`
}

type AuditSummary struct {
	ID                 string           `json:"id"`
	ProjectID          string           `json:"projectId"`
	Revision           int64            `json:"revision"`
	TreeDigest         string           `json:"treeDigest"`
	SnapshotID         string           `json:"snapshotId"`
	RootID             string           `json:"rootId,omitempty"`
	Scope              string           `json:"scope,omitempty"`
	ScopeDigest        string           `json:"scopeDigest,omitempty"`
	Provider           string           `json:"provider"`
	Status             string           `json:"status"`
	StartedAt          string           `json:"startedAt,omitempty"`
	CompletedAt        string           `json:"completedAt,omitempty"`
	ExpiresAt          string           `json:"expiresAt,omitempty"`
	Queried            int              `json:"queried"`
	Succeeded          int              `json:"succeeded"`
	Skipped            int              `json:"skipped"`
	Failed             int              `json:"failed"`
	Eligible           int              `json:"eligible"`
	Exclusions         []AuditExclusion `json:"exclusions,omitempty"`
	FindingCount       int              `json:"findingCount"`
	AffectedInstances  int              `json:"affectedInstances"`
	DistinctAdvisories int              `json:"distinctAdvisories"`
	AuditComplete      bool             `json:"auditComplete"`
	Retryable          bool             `json:"retryable"`
	Error              *AuditError      `json:"error,omitempty"`
}

type AuditRecord struct {
	AuditSummary
	Findings []Finding `json:"findings"`
	cacheKey string
}

type ExplainPath struct {
	NodeIDs []string `json:"nodeIds"`
	Edges   []string `json:"edges,omitempty"`
}

type Explain struct {
	NodeID            string        `json:"nodeId"`
	RootID            string        `json:"rootId"`
	RootContext       string        `json:"rootContext,omitempty"`
	Direct            bool          `json:"direct"`
	Scope             string        `json:"scope"`
	Parents           []NodeSummary `json:"parents"`
	Children          []NodeSummary `json:"children"`
	Paths             []ExplainPath `json:"paths"`
	Impact            []ExplainPath `json:"impact"`
	PathsTruncated    bool          `json:"pathsTruncated"`
	ImpactTruncated   bool          `json:"impactTruncated"`
	Findings          []string      `json:"findingIds,omitempty"`
	EvidenceRefs      []string      `json:"evidenceRefs,omitempty"`
	ManifestPath      string        `json:"manifestPath,omitempty"`
	Line              int           `json:"line,omitempty"`
	AuditEligible     bool          `json:"auditEligible"`
	StatusExplanation string        `json:"statusExplanation,omitempty"`
}

type DiffNode struct {
	Key          string `json:"key"`
	RootID       string `json:"rootId"`
	Ecosystem    string `json:"ecosystem"`
	Name         string `json:"name"`
	FromVersion  string `json:"fromVersion,omitempty"`
	ToVersion    string `json:"toVersion,omitempty"`
	FromRange    string `json:"fromRange,omitempty"`
	ToRange      string `json:"toRange,omitempty"`
	FromInstance string `json:"fromInstanceId,omitempty"`
	ToInstance   string `json:"toInstanceId,omitempty"`
	FromStatus   string `json:"fromStatus,omitempty"`
	ToStatus     string `json:"toStatus,omitempty"`
	RootManifest string `json:"manifestPath,omitempty"`
}

type EdgeChange struct {
	FromKey     string `json:"fromKey"`
	ToKey       string `json:"toKey"`
	Kind        string `json:"kind"`
	Requirement string `json:"requirement,omitempty"`
}

type RevisionDiff struct {
	ProjectID        string        `json:"projectId"`
	FromRevision     int64         `json:"fromRevision"`
	ToRevision       int64         `json:"toRevision"`
	FromTreeDigest   string        `json:"fromTreeDigest"`
	ToTreeDigest     string        `json:"toTreeDigest"`
	FromCompleteness string        `json:"fromCompleteness"`
	ToCompleteness   string        `json:"toCompleteness"`
	RootID           string        `json:"rootId,omitempty"`
	Added            []DiffNode    `json:"added"`
	Removed          []DiffNode    `json:"removed"`
	Changed          []DiffNode    `json:"changed"`
	Unknown          []DiffNode    `json:"unknown"`
	EdgesAdded       []EdgeChange  `json:"edgesAdded"`
	EdgesRemoved     []EdgeChange  `json:"edgesRemoved"`
	AdvisoryChange   *AdvisoryDiff `json:"advisoryChange,omitempty"`
	AdvisoryNote     string        `json:"advisoryNote,omitempty"`
	GeneratedAt      string        `json:"generatedAt"`
}

type AdvisoryDiff struct {
	Comparable  bool     `json:"comparable"`
	FromAuditID string   `json:"fromAuditId,omitempty"`
	ToAuditID   string   `json:"toAuditId,omitempty"`
	Introduced  []string `json:"introduced,omitempty"`
	Removed     []string `json:"removed,omitempty"`
	Unchanged   []string `json:"unchanged,omitempty"`
	Note        string   `json:"note,omitempty"`
}

// EvidenceSubmission is the revision-bound input envelope accepted by the evidence endpoint and MCP tool.
type EvidenceSubmission struct {
	SchemaVersion string         `json:"schemaVersion"`
	ProjectID     string         `json:"projectId"`
	Revision      int64          `json:"revision"`
	TreeDigest    string         `json:"treeDigest"`
	ManifestPath  string         `json:"manifestPath"`
	Ecosystem     string         `json:"ecosystem"`
	CapturedAt    string         `json:"capturedAt"`
	Collector     ToolInfo       `json:"collector"`
	Command       CommandInfo    `json:"command"`
	Configuration map[string]any `json:"configuration,omitempty"`
	OutputDigest  string         `json:"outputDigest,omitempty"`
	Go            *GoEvidence    `json:"go,omitempty"`
	Cargo         *CargoEvidence `json:"cargo,omitempty"`
}

type ToolInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type CommandInfo struct {
	Label string   `json:"label"`
	Args  []string `json:"args,omitempty"`
}

type GoModuleEvidence struct {
	Path           string `json:"path"`
	Version        string `json:"version,omitempty"`
	ReplacePath    string `json:"replacePath,omitempty"`
	ReplaceVersion string `json:"replaceVersion,omitempty"`
	Main           bool   `json:"main,omitempty"`
	Indirect       bool   `json:"indirect,omitempty"`
}

type GoEvidence struct {
	Modules []GoModuleEvidence `json:"modules"`
	Graph   []string           `json:"graph"`
}

type CargoEvidencePackage struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source,omitempty"`
}

type CargoEvidenceDepKind struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
}

type CargoEvidenceDep struct {
	Pkg      string                 `json:"pkg"`
	DepKinds []CargoEvidenceDepKind `json:"depKinds,omitempty"`
}

type CargoEvidenceResolveNode struct {
	ID   string             `json:"id"`
	Deps []CargoEvidenceDep `json:"deps"`
}

type CargoEvidence struct {
	Packages         []CargoEvidencePackage     `json:"packages"`
	ResolveNodes     []CargoEvidenceResolveNode `json:"resolveNodes"`
	WorkspaceMembers []string                   `json:"workspaceMembers"`
	Target           string                     `json:"target,omitempty"`
	Features         []string                   `json:"features,omitempty"`
	DefaultFeatures  *bool                      `json:"defaultFeatures,omitempty"`
	Toolchain        string                     `json:"toolchain,omitempty"`
}

// Typed errors carried through HTTP/MCP adapters.
type Error struct {
	Code      string
	Detail    string
	Status    int
	Retryable bool
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

var (
	ErrConsentRequired  = &Error{Code: "consent_required", Detail: "An explicit user-approved consentId from the Workspace Dependencies dialog is required before sending package coordinates to OSV.", Status: 400}
	ErrRevisionConflict = &Error{Code: "revision_conflict", Detail: "The source revision changed while the dependency graph was being read.", Status: 409, Retryable: true}
	ErrStaleEvidence    = &Error{Code: "stale_evidence", Detail: "Evidence is not bound to the requested revision and tree digest.", Status: 409}
	ErrInvalidEvidence  = &Error{Code: "invalid_evidence", Detail: "Evidence envelope is invalid or unsupported.", Status: 422}
	ErrGraphLimit       = &Error{Code: "graph_limit", Detail: "Dependency graph exceeds size limits.", Status: 413}
)

func schemaVersion() string { return "projectdeps.graph.v1" }

func makeSnapshotID(projectID string, revision int64, treeDigest string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s|%s", projectID, revision, treeDigest, ParserSchemaVersion)))
	return "snap_" + hex.EncodeToString(h[:12])
}

func digestHex(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func normalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "highcode") {
		return "highcode"
	}
	return strings.ToLower(strings.TrimSpace(mode))
}

func deriveCounts(g *Graph) Counts {
	c := Counts{Roots: len(g.Roots)}
	seenCoord := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Category == "root" {
			continue
		}
		c.Instances++
		coord := n.Ecosystem + "|" + n.Name + "|" + n.Version
		if n.Version == "" {
			coord = n.InstanceID
		}
		seenCoord[coord] = true
		if n.Direct {
			c.Direct++
		}
		if n.Status != StatusResolved {
			c.Unresolved++
		}
	}
	c.UniqueCoordinates = len(seenCoord)
	return c
}

func deriveCompleteness(roots []Root) string {
	if len(roots) == 0 {
		return CompletenessEmpty
	}
	allResolved := true
	allUnsupported := true
	allError := true
	allEmpty := true
	anyPartial := false
	for _, r := range roots {
		if r.Completeness != CompletenessResolved {
			allResolved = false
		}
		if r.Completeness != CompletenessUnsupported {
			allUnsupported = false
		}
		if r.Completeness != CompletenessError {
			allError = false
		}
		if r.Completeness != CompletenessEmpty {
			allEmpty = false
		}
		if r.Completeness == CompletenessPartial {
			anyPartial = true
		}
	}
	switch {
	case allResolved:
		return CompletenessResolved
	case allUnsupported:
		return CompletenessUnsupported
	case allError:
		return CompletenessError
	case allEmpty:
		return CompletenessEmpty
	case anyPartial:
		return CompletenessPartial
	default:
		return CompletenessPartial
	}
}

func sortNodesEdges(g *Graph) {
	sort.SliceStable(g.Nodes, func(i, j int) bool {
		if g.Nodes[i].RootID != g.Nodes[j].RootID {
			return g.Nodes[i].RootID < g.Nodes[j].RootID
		}
		if g.Nodes[i].Category != g.Nodes[j].Category {
			return nodeCategoryRank(g.Nodes[i].Category) < nodeCategoryRank(g.Nodes[j].Category)
		}
		if g.Nodes[i].Name != g.Nodes[j].Name {
			return g.Nodes[i].Name < g.Nodes[j].Name
		}
		if g.Nodes[i].Version != g.Nodes[j].Version {
			return g.Nodes[i].Version < g.Nodes[j].Version
		}
		return g.Nodes[i].InstanceID < g.Nodes[j].InstanceID
	})
	sort.SliceStable(g.Edges, func(i, j int) bool {
		if g.Edges[i].FromID != g.Edges[j].FromID {
			return g.Edges[i].FromID < g.Edges[j].FromID
		}
		if g.Edges[i].ToID != g.Edges[j].ToID {
			return g.Edges[i].ToID < g.Edges[j].ToID
		}
		if g.Edges[i].Kind != g.Edges[j].Kind {
			return g.Edges[i].Kind < g.Edges[j].Kind
		}
		return g.Edges[i].Requirement < g.Edges[j].Requirement
	})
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

func nodeCategoryRank(c string) int {
	switch c {
	case "root":
		return 0
	case "direct":
		return 1
	case "transitive":
		return 2
	default:
		return 3
	}
}

func dedupeEdges(edges []Edge) []Edge {
	type key struct{ from, to, kind, req string }
	seen := make(map[key]bool, len(edges))
	out := make([]Edge, 0, len(edges))
	for _, e := range edges {
		k := key{e.FromID, e.ToID, e.Kind, e.Requirement}
		if e.FromID == "" || e.ToID == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	return out
}

func nowRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func encodeNpmPURL(name, version string) string {
	if name == "" || version == "" {
		return ""
	}
	enc := strings.ReplaceAll(name, "@", "%40")
	enc = strings.ReplaceAll(enc, "/", "%2F")
	return "pkg:npm/" + enc + "@" + version
}

func encodeCargoPURL(name, version string) string {
	if name == "" || version == "" {
		return ""
	}
	return "pkg:cargo/" + name + "@" + version
}

func encodeGoPURL(path, version string) string {
	if path == "" || version == "" {
		return ""
	}
	return "pkg:golang/" + path + "@" + version
}
