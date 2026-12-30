package execbroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	CapabilitySandboxDev        = "sandbox.dev"
	CapabilityDependencyRestore = "dependency.restore"

	GrantKindSingleShot = "single_shot"
	GrantKindDevSession = "dev_session"

	DefaultGrantTTLSeconds    = 900
	MaxDevSessionTTLSeconds   = 3600
	maxStoredGrantsPerProject = 100
	maxAuditEventsReturned    = 100
)

var (
	ErrGrantDenied       = errors.New("execution grant denied")
	ErrGrantExpired      = errors.New("execution grant expired")
	ErrGrantRevoked      = errors.New("execution grant revoked")
	ErrCorruptGrantStore = errors.New("corrupt execution grant store")
)

var approvedRestoreRegistries = map[string]bool{
	"proxy.golang.org":   true,
	"sum.golang.org":     true,
	"index.crates.io":    true,
	"static.crates.io":   true,
	"registry.npmjs.org": true,
}

var lowRiskDevSessionTasks = map[string]bool{
	"go_test":      true,
	"go_build":     true,
	"go_vet":       true,
	"go_run_cli":   true,
	"cargo_check":  true,
	"cargo_test":   true,
	"cargo_build":  true,
	"node_test":    true,
	"node_run_cli": true,
	"tsc_check":    true,
	"lsp":          true,
	"preview":      true,
	"media_render": true,
	"verify":       true,
}

// ExecutionGrant represents a server-enforced, time- and scope-bound execution permission.
type ExecutionGrant struct {
	ID                string     `json:"id"`
	Kind              string     `json:"kind"` // "single_shot" | "dev_session"
	ActorID           string     `json:"actorId"`
	CredentialID      string     `json:"credentialId,omitempty"`
	IssuedBy          string     `json:"issuedBy"`
	ProjectID         string     `json:"projectId"`
	Capability        string     `json:"capability"` // "sandbox.dev" | "dependency.restore"
	Tasks             []string   `json:"tasks"`
	ExecutionLocation string     `json:"executionLocation"`
	Revision          int64      `json:"revision,omitempty"`
	TreeDigest        string     `json:"treeDigest,omitempty"`
	Component         string     `json:"component,omitempty"`
	Registries        []string   `json:"registries,omitempty"`
	IssuedAt          time.Time  `json:"issuedAt"`
	ExpiresAt         time.Time  `json:"expiresAt"`
	ConsumedAt        *time.Time `json:"consumedAt,omitempty"`
	RevokedAt         *time.Time `json:"revokedAt,omitempty"`
	RevokedBy         string     `json:"revokedBy,omitempty"`
	RevokeReason      string     `json:"revokeReason,omitempty"`
}

// IssueGrantRequest requests creation of a scoped grant or reusable development session.
type IssueGrantRequest struct {
	Kind         string   `json:"kind,omitempty"` // defaults to "single_shot"
	ActorID      string   `json:"actorId"`
	CredentialID string   `json:"credentialId,omitempty"`
	ProjectID    string   `json:"projectId"`
	Capability   string   `json:"capability"`
	Tasks        []string `json:"tasks"`
	Revision     int64    `json:"revision,omitempty"`
	TreeDigest   string   `json:"treeDigest,omitempty"`
	Component    string   `json:"component,omitempty"`
	Registries   []string `json:"registries,omitempty"`
	TTLSeconds   int      `json:"ttlSeconds,omitempty"`
}

// AuthorizeGrantRequest validates an execution attempt against persisted grants.
type AuthorizeGrantRequest struct {
	GrantID           string
	ActorID           string
	CredentialID      string
	ProjectID         string
	Capability        string
	TaskID            string
	ExecutionLocation string
	Revision          int64
	TreeDigest        string
	Component         string
}

// GrantAuditEvent records grant issuance, use, denial, expiry, and revocation without secrets.
type GrantAuditEvent struct {
	Timestamp  time.Time `json:"timestamp"`
	Action     string    `json:"action"` // "issued" | "used" | "denied" | "expired" | "revoked"
	GrantID    string    `json:"grantId,omitempty"`
	ActorID    string    `json:"actorId"`
	ProjectID  string    `json:"projectId"`
	Capability string    `json:"capability,omitempty"`
	TaskID     string    `json:"taskId,omitempty"`
	Revision   int64     `json:"revision,omitempty"`
	Component  string    `json:"component,omitempty"`
	Reason     string    `json:"reason,omitempty"`
}

// GrantStore persists and enforces OWASP/RFC-9700-aligned scoped execution grants.
type GrantStore struct {
	workRoot string
	onRevoke func(grantID string)

	mu           sync.Mutex
	grants       map[string]*ExecutionGrant
	activeLeases map[string]map[string]context.CancelFunc
	loadErr      error
}

// AdmissionLease binds an in-flight or active workload to a validated ExecutionGrant.
type AdmissionLease struct {
	Grant    ExecutionGrant
	Deadline time.Time
	store    *GrantStore
	leaseID  string
}

// BindCancel registers an active cancellation handle under the grant lease so revocation immediately cancels it.
func (l *AdmissionLease) BindCancel(cancel context.CancelFunc) (func(), error) {
	if l == nil || l.store == nil {
		return func() {}, nil
	}
	gs := l.store
	gs.mu.Lock()
	g, ok := gs.grants[l.Grant.ID]
	if !ok || g.RevokedAt != nil || !time.Now().UTC().Before(g.ExpiresAt) {
		gs.mu.Unlock()
		return nil, fmt.Errorf("%w: grant revoked or expired during startup", ErrPolicyDenied)
	}
	if gs.activeLeases[l.Grant.ID] == nil {
		gs.activeLeases[l.Grant.ID] = make(map[string]context.CancelFunc)
	}
	gs.activeLeases[l.Grant.ID][l.leaseID] = cancel
	gs.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			gs.mu.Lock()
			if m := gs.activeLeases[l.Grant.ID]; m != nil {
				delete(m, l.leaseID)
				if len(m) == 0 {
					delete(gs.activeLeases, l.Grant.ID)
				}
			}
			gs.mu.Unlock()
		})
	}, nil
}

// Validate checks that the leased grant has not been revoked or expired.
func (l *AdmissionLease) Validate() error {
	if l == nil || l.store == nil {
		return fmt.Errorf("%w: missing admission lease", ErrGrantDenied)
	}
	l.store.mu.Lock()
	defer l.store.mu.Unlock()
	if l.store.loadErr != nil {
		return l.store.loadErr
	}
	g, ok := l.store.grants[l.Grant.ID]
	if !ok {
		return ErrGrantDenied
	}
	if g.RevokedAt != nil {
		return ErrGrantRevoked
	}
	if !time.Now().UTC().Before(g.ExpiresAt) {
		return ErrGrantExpired
	}
	return nil
}

// NewGrantStore initializes a GrantStore and loads persisted grants from disk.
func NewGrantStore(workRoot string, onRevoke func(grantID string)) *GrantStore {
	gs := &GrantStore{
		workRoot:     workRoot,
		onRevoke:     onRevoke,
		grants:       make(map[string]*ExecutionGrant),
		activeLeases: make(map[string]map[string]context.CancelFunc),
	}
	gs.loadLocked()
	return gs
}

func (gs *GrantStore) grantsFile() string {
	return filepath.Join(gs.workRoot, "grants", "grants.json")
}

func (gs *GrantStore) auditFile() string {
	return filepath.Join(gs.workRoot, "grants", "audit.jsonl")
}

func (gs *GrantStore) revocationsFile() string {
	return filepath.Join(gs.workRoot, "grants", "revocations.jsonl")
}

func (gs *GrantStore) dirtySentinelFile() string {
	return filepath.Join(gs.workRoot, "grants", ".revoke-dirty")
}

type revocationTombstone struct {
	GrantID   string    `json:"grantId"`
	ProjectID string    `json:"projectId"`
	RevokedAt time.Time `json:"revokedAt"`
	RevokedBy string    `json:"revokedBy"`
	Reason    string    `json:"reason,omitempty"`
}

func (gs *GrantStore) appendTombstoneLocked(tb revocationTombstone) error {
	if err := os.MkdirAll(filepath.Dir(gs.revocationsFile()), 0o750); err != nil {
		return err
	}
	line, err := json.Marshal(tb)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(gs.revocationsFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func (gs *GrantStore) loadLocked() {
	if _, err := os.Stat(gs.dirtySentinelFile()); err == nil {
		gs.loadErr = fmt.Errorf("%w: unresolved failed-revocation sentinel present", ErrCorruptGrantStore)
		return
	}
	raw, err := os.ReadFile(gs.grantsFile())
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			gs.loadErr = fmt.Errorf("%w: %v", ErrCorruptGrantStore, err)
		}
		return
	}
	var list []ExecutionGrant
	if err := json.Unmarshal(raw, &list); err != nil {
		gs.loadErr = fmt.Errorf("%w: %v", ErrCorruptGrantStore, err)
		return
	}
	for i := range list {
		g := list[i]
		gs.grants[g.ID] = &g
	}

	// Reconcile durable revocation tombstones & audit revocations so revoked grants can never resurrect on restart.
	reconciled := false
	if tbRaw, tbErr := os.ReadFile(gs.revocationsFile()); tbErr == nil {
		for _, ln := range strings.Split(strings.TrimSpace(string(tbRaw)), "\n") {
			if strings.TrimSpace(ln) == "" {
				continue
			}
			var tb revocationTombstone
			if json.Unmarshal([]byte(ln), &tb) != nil {
				gs.loadErr = fmt.Errorf("%w: corrupt revocation tombstone log", ErrCorruptGrantStore)
				return
			}
			if g, ok := gs.grants[tb.GrantID]; ok && g.RevokedAt == nil {
				ts := tb.RevokedAt
				g.RevokedAt = &ts
				g.RevokedBy = tb.RevokedBy
				g.RevokeReason = tb.Reason
				reconciled = true
			}
		}
	} else if !errors.Is(tbErr, os.ErrNotExist) {
		gs.loadErr = fmt.Errorf("%w: %v", ErrCorruptGrantStore, tbErr)
		return
	}
	if aRaw, aErr := os.ReadFile(gs.auditFile()); aErr == nil {
		for _, ln := range strings.Split(strings.TrimSpace(string(aRaw)), "\n") {
			if strings.TrimSpace(ln) == "" {
				continue
			}
			var ev GrantAuditEvent
			if json.Unmarshal([]byte(ln), &ev) == nil && ev.Action == "revoked" && ev.GrantID != "" {
				if g, ok := gs.grants[ev.GrantID]; ok && g.RevokedAt == nil {
					ts := ev.Timestamp
					g.RevokedAt = &ts
					g.RevokedBy = ev.ActorID
					g.RevokeReason = ev.Reason
					reconciled = true
				}
			}
		}
	}
	if reconciled {
		if err := gs.persistLocked(); err != nil {
			gs.loadErr = fmt.Errorf("%w: failed to reconcile revoked grants: %v", ErrCorruptGrantStore, err)
		}
	}
}

func (gs *GrantStore) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(gs.grantsFile()), 0o750); err != nil {
		return err
	}
	list := make([]ExecutionGrant, 0, len(gs.grants))
	for _, g := range gs.grants {
		list = append(list, *g)
	}
	slices.SortFunc(list, func(a, b ExecutionGrant) int {
		return a.IssuedAt.Compare(b.IssuedAt)
	})
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := gs.grantsFile() + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, gs.grantsFile())
}

func (gs *GrantStore) appendAuditLocked(ev GrantAuditEvent) error {
	if err := os.MkdirAll(filepath.Dir(gs.auditFile()), 0o750); err != nil {
		return err
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(gs.auditFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return nil
}

// Issue creates a least-privilege execution grant or reusable development session.
func (gs *GrantStore) Issue(ctx context.Context, issuerID string, req IssueGrantRequest) (ExecutionGrant, error) {
	if err := ctx.Err(); err != nil {
		return ExecutionGrant{}, err
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = GrantKindSingleShot
	}
	if kind != GrantKindSingleShot && kind != GrantKindDevSession {
		return ExecutionGrant{}, fmt.Errorf("%w: invalid grant kind %q", ErrPolicyDenied, kind)
	}
	actorID := strings.TrimSpace(req.ActorID)
	credID := strings.TrimSpace(req.CredentialID)
	projectID := strings.TrimSpace(req.ProjectID)
	capName := strings.TrimSpace(req.Capability)
	if actorID == "" || projectID == "" {
		return ExecutionGrant{}, fmt.Errorf("%w: actorId and projectId are required", ErrPolicyDenied)
	}
	if credID == "" {
		return ExecutionGrant{}, fmt.Errorf("%w: credentialId is required for execution grants", ErrPolicyDenied)
	}
	if capName != CapabilitySandboxDev && capName != CapabilityDependencyRestore {
		return ExecutionGrant{}, fmt.Errorf("%w: unsupported capability %q", ErrPolicyDenied, capName)
	}
	if kind == GrantKindDevSession && capName != CapabilitySandboxDev {
		return ExecutionGrant{}, fmt.Errorf("%w: reusable dev_session is limited to %s", ErrPolicyDenied, CapabilitySandboxDev)
	}
	if len(req.Tasks) == 0 {
		return ExecutionGrant{}, fmt.Errorf("%w: at least one explicit task is required", ErrPolicyDenied)
	}
	cleanTasks := make([]string, 0, len(req.Tasks))
	for _, rawTask := range req.Tasks {
		t := strings.ToLower(strings.TrimSpace(rawTask))
		if t == "lsp" || t == "preview" || t == "media_render" || t == "verify" {
			if capName != CapabilitySandboxDev {
				return ExecutionGrant{}, fmt.Errorf("%w: %s task requires %s", ErrPolicyDenied, t, CapabilitySandboxDev)
			}
			cleanTasks = append(cleanTasks, t)
			continue
		}
		if strings.HasPrefix(t, "make:") {
			target := strings.TrimPrefix(rawTask, "make:")
			if !ValidMakeTarget(target) {
				return ExecutionGrant{}, fmt.Errorf("%w: invalid Makefile target %q", ErrPolicyDenied, target)
			}
			if capName != CapabilitySandboxDev {
				return ExecutionGrant{}, fmt.Errorf("%w: make task requires %s", ErrPolicyDenied, CapabilitySandboxDev)
			}
			if kind == GrantKindDevSession {
				return ExecutionGrant{}, fmt.Errorf("%w: arbitrary Makefile target %q is not permitted in reusable dev_session", ErrPolicyDenied, rawTask)
			}
			cleanTasks = append(cleanTasks, "make:"+target)
			continue
		}
		profile, err := LookupTaskProfile(t)
		if err != nil {
			return ExecutionGrant{}, err
		}
		if capName == CapabilitySandboxDev && profile.Category == "restore" {
			return ExecutionGrant{}, fmt.Errorf("%w: restore task %q requires %s capability", ErrPolicyDenied, t, CapabilityDependencyRestore)
		}
		if capName == CapabilityDependencyRestore && profile.Category != "restore" {
			return ExecutionGrant{}, fmt.Errorf("%w: %s only permits lockfile restore tasks", ErrPolicyDenied, CapabilityDependencyRestore)
		}
		if kind == GrantKindDevSession && !lowRiskDevSessionTasks[t] {
			return ExecutionGrant{}, fmt.Errorf("%w: task %q is not permitted in reusable dev_session", ErrPolicyDenied, t)
		}
		cleanTasks = append(cleanTasks, t)
	}

	var cleanRegs []string
	if capName == CapabilityDependencyRestore {
		if len(req.Registries) == 0 {
			return ExecutionGrant{}, fmt.Errorf("%w: dependency.restore requires explicit approved registries", ErrPolicyDenied)
		}
		for _, r := range req.Registries {
			host := strings.ToLower(strings.TrimSpace(r))
			if !approvedRestoreRegistries[host] {
				return ExecutionGrant{}, fmt.Errorf("%w: unapproved registry destination %q", ErrPolicyDenied, r)
			}
			cleanRegs = append(cleanRegs, host)
		}
	}

	if kind == GrantKindSingleShot || capName == CapabilityDependencyRestore {
		if req.Revision <= 0 || strings.TrimSpace(req.TreeDigest) == "" {
			return ExecutionGrant{}, fmt.Errorf("%w: single_shot and dependency.restore grants require exact revision and treeDigest", ErrPolicyDenied)
		}
	}

	ttl := req.TTLSeconds
	if ttl <= 0 {
		ttl = DefaultGrantTTLSeconds
	}
	maxTTL := DefaultGrantTTLSeconds
	if kind == GrantKindDevSession {
		maxTTL = MaxDevSessionTTLSeconds
	}
	if ttl > maxTTL {
		return ExecutionGrant{}, fmt.Errorf("%w: ttlSeconds %d exceeds maximum %d", ErrPolicyDenied, ttl, maxTTL)
	}

	component := strings.TrimSpace(req.Component)
	if component != "" {
		if len(component) > 256 || strings.ContainsAny(component, "\\\x00") || strings.HasPrefix(component, "/") || strings.Contains(component, "..") || strings.Contains(component, ":") {
			return ExecutionGrant{}, fmt.Errorf("%w: invalid component scope %q", ErrPolicyDenied, req.Component)
		}
	}
	now := time.Now().UTC()
	grant := ExecutionGrant{
		ID:                "grant-" + uuid.NewString()[:12],
		Kind:              kind,
		ActorID:           actorID,
		CredentialID:      credID,
		IssuedBy:          issuerID,
		ProjectID:         projectID,
		Capability:        capName,
		Tasks:             cleanTasks,
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          req.Revision,
		TreeDigest:        strings.TrimSpace(req.TreeDigest),
		Component:         component,
		Registries:        cleanRegs,
		IssuedAt:          now,
		ExpiresAt:         now.Add(time.Duration(ttl) * time.Second),
	}

	gs.mu.Lock()
	defer gs.mu.Unlock()
	if gs.loadErr != nil {
		return ExecutionGrant{}, gs.loadErr
	}
	gs.grants[grant.ID] = &grant
	if err := gs.persistLocked(); err != nil {
		delete(gs.grants, grant.ID)
		return ExecutionGrant{}, err
	}
	if err := gs.appendAuditLocked(GrantAuditEvent{
		Timestamp:  now,
		Action:     "issued",
		GrantID:    grant.ID,
		ActorID:    grant.ActorID,
		ProjectID:  grant.ProjectID,
		Capability: grant.Capability,
		Revision:   grant.Revision,
		Component:  grant.Component,
		Reason:     grant.Kind,
	}); err != nil {
		delete(gs.grants, grant.ID)
		_ = gs.persistLocked()
		return ExecutionGrant{}, err
	}
	return grant, nil
}

// Authorize verifies an active grant (or matching dev_session) without consuming single_shot grants.
func (gs *GrantStore) Authorize(ctx context.Context, req AuthorizeGrantRequest) (ExecutionGrant, error) {
	lease, err := gs.admit(ctx, req, false)
	if err != nil {
		return ExecutionGrant{}, err
	}
	return lease.Grant, nil
}

// AcquireAdmission atomically validates, consumes single_shot grants, and returns a revocable AdmissionLease.
func (gs *GrantStore) AcquireAdmission(ctx context.Context, req AuthorizeGrantRequest) (*AdmissionLease, error) {
	return gs.admit(ctx, req, true)
}

func (gs *GrantStore) admit(ctx context.Context, req AuthorizeGrantRequest, consumeSingleShot bool) (*AdmissionLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	taskID := strings.ToLower(strings.TrimSpace(req.TaskID))

	gs.mu.Lock()
	defer gs.mu.Unlock()

	if gs.loadErr != nil {
		return nil, gs.loadErr
	}

	deny := func(err error, grantID, action, reason string) (*AdmissionLease, error) {
		_ = gs.appendAuditLocked(GrantAuditEvent{
			Timestamp:  now,
			Action:     action,
			GrantID:    grantID,
			ActorID:    req.ActorID,
			ProjectID:  req.ProjectID,
			Capability: req.Capability,
			TaskID:     taskID,
			Revision:   req.Revision,
			Component:  req.Component,
			Reason:     reason,
		})
		return nil, fmt.Errorf("%w: %s", err, reason)
	}

	callerCredID := strings.TrimSpace(req.CredentialID)
	if callerCredID == "" {
		return deny(ErrPolicyDenied, strings.TrimSpace(req.GrantID), "denied", "caller credentialId is required")
	}

	var candidate *ExecutionGrant
	if strings.TrimSpace(req.GrantID) != "" {
		g, ok := gs.grants[strings.TrimSpace(req.GrantID)]
		if !ok {
			return deny(ErrPolicyDenied, req.GrantID, "denied", "unknown grantId")
		}
		candidate = g
	} else {
		// Look for an active reusable dev_session matching actor, exact credential, project, capability, and task.
		for _, g := range gs.grants {
			if g.Kind != GrantKindDevSession || g.ProjectID != req.ProjectID || g.ActorID != req.ActorID || g.Capability != req.Capability {
				continue
			}
			if g.CredentialID == "" || g.CredentialID != callerCredID {
				continue
			}
			if g.RevokedAt != nil || !now.Before(g.ExpiresAt) {
				continue
			}
			if slices.Contains(g.Tasks, taskID) {
				candidate = g
				break
			}
		}
		if candidate == nil {
			return deny(ErrPolicyDenied, "", "denied", "no active scoped grant or dev_session authorizes this operation")
		}
	}

	if candidate.RevokedAt != nil {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "grant revoked")
	}
	if !now.Before(candidate.ExpiresAt) {
		return deny(ErrPolicyDenied, candidate.ID, "expired", "grant expired")
	}
	if candidate.ActorID != req.ActorID {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "actor mismatch")
	}
	if candidate.CredentialID == "" || candidate.CredentialID != callerCredID {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "credential mismatch")
	}
	if candidate.ProjectID != req.ProjectID {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "project mismatch")
	}
	if candidate.Capability != req.Capability {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "capability mismatch")
	}
	if req.ExecutionLocation != "" && candidate.ExecutionLocation != req.ExecutionLocation {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "execution location mismatch")
	}
	if !slices.Contains(candidate.Tasks, taskID) {
		return deny(ErrPolicyDenied, candidate.ID, "denied", "task not in grant scope")
	}
	grantComponent := strings.TrimSpace(candidate.Component)
	reqComponent := strings.TrimSpace(req.Component)
	if grantComponent != "" && reqComponent != grantComponent {
		return deny(ErrPolicyDenied, candidate.ID, "denied", fmt.Sprintf("component %q not in grant scope %q", reqComponent, grantComponent))
	}
	var consumedNow bool
	if candidate.Kind == GrantKindSingleShot || candidate.Capability == CapabilityDependencyRestore {
		if candidate.Revision != req.Revision || candidate.TreeDigest != req.TreeDigest {
			return deny(ErrPolicyDenied, candidate.ID, "denied", "grant revision/treeDigest mismatch")
		}
		if candidate.ConsumedAt != nil {
			return deny(ErrPolicyDenied, candidate.ID, "denied", "single_shot grant already consumed")
		}
		if consumeSingleShot {
			consumed := now
			candidate.ConsumedAt = &consumed
			if err := gs.persistLocked(); err != nil {
				candidate.ConsumedAt = nil
				return nil, err
			}
			consumedNow = true
		}
	}

	if err := gs.appendAuditLocked(GrantAuditEvent{
		Timestamp:  now,
		Action:     "used",
		GrantID:    candidate.ID,
		ActorID:    req.ActorID,
		ProjectID:  req.ProjectID,
		Capability: req.Capability,
		TaskID:     taskID,
		Revision:   req.Revision,
		Component:  req.Component,
		Reason:     candidate.Kind,
	}); err != nil {
		if consumedNow {
			candidate.ConsumedAt = nil
			_ = gs.persistLocked()
		}
		return nil, err
	}
	return &AdmissionLease{
		Grant:    *candidate,
		Deadline: candidate.ExpiresAt,
		store:    gs,
		leaseID:  uuid.NewString()[:8],
	}, nil
}

// Revoke immediately revokes a grant, records audit trail, and notifies active workload cleanup.
func (gs *GrantStore) Revoke(ctx context.Context, actorID, projectID, grantID, reason string) (ExecutionGrant, error) {
	if err := ctx.Err(); err != nil {
		return ExecutionGrant{}, err
	}
	now := time.Now().UTC()
	gs.mu.Lock()
	if gs.loadErr != nil {
		gs.mu.Unlock()
		return ExecutionGrant{}, gs.loadErr
	}
	g, ok := gs.grants[grantID]
	if !ok || g.ProjectID != projectID {
		gs.mu.Unlock()
		return ExecutionGrant{}, fmt.Errorf("%w: grant not found", ErrGrantDenied)
	}
	var persistErr error
	if g.RevokedAt == nil {
		g.RevokedAt = &now
		g.RevokedBy = actorID
		g.RevokeReason = strings.TrimSpace(reason)
		if tbErr := gs.appendTombstoneLocked(revocationTombstone{
			GrantID:   g.ID,
			ProjectID: projectID,
			RevokedAt: now,
			RevokedBy: actorID,
			Reason:    g.RevokeReason,
		}); tbErr != nil {
			persistErr = tbErr
		}
		if err := gs.persistLocked(); err != nil && persistErr == nil {
			persistErr = err
		}
		if aErr := gs.appendAuditLocked(GrantAuditEvent{
			Timestamp:  now,
			Action:     "revoked",
			GrantID:    g.ID,
			ActorID:    actorID,
			ProjectID:  projectID,
			Capability: g.Capability,
			Revision:   g.Revision,
			Reason:     g.RevokeReason,
		}); aErr != nil && persistErr == nil {
			persistErr = aErr
		}
		if persistErr != nil {
			_ = os.WriteFile(gs.dirtySentinelFile(), []byte(g.ID+"\n"), 0o600)
			gs.loadErr = fmt.Errorf("%w: revocation persistence failed: %v", ErrCorruptGrantStore, persistErr)
		}
	}
	var cancels []context.CancelFunc
	for _, fn := range gs.activeLeases[grantID] {
		cancels = append(cancels, fn)
	}
	delete(gs.activeLeases, grantID)
	out := *g
	cb := gs.onRevoke
	gs.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	if cb != nil {
		cb(grantID)
	}
	if persistErr != nil {
		return ExecutionGrant{}, persistErr
	}
	return out, nil
}

// List returns persisted grants for projectID, newest first.
func (gs *GrantStore) List(projectID string) []ExecutionGrant {
	gs.mu.Lock()
	defer gs.mu.Unlock()
	out := make([]ExecutionGrant, 0)
	for _, g := range gs.grants {
		if g.ProjectID == projectID {
			out = append(out, *g)
		}
	}
	slices.SortFunc(out, func(a, b ExecutionGrant) int {
		return b.IssuedAt.Compare(a.IssuedAt)
	})
	if len(out) > maxStoredGrantsPerProject {
		out = out[:maxStoredGrantsPerProject]
	}
	return out
}

// ListAudit returns recent grant audit events for projectID, newest first.
func (gs *GrantStore) ListAudit(projectID string, limit int) []GrantAuditEvent {
	if limit <= 0 || limit > maxAuditEventsReturned {
		limit = 50
	}
	gs.mu.Lock()
	raw, err := os.ReadFile(gs.auditFile())
	gs.mu.Unlock()
	if err != nil {
		return []GrantAuditEvent{}
	}
	var out []GrantAuditEvent
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		var ev GrantAuditEvent
		if json.Unmarshal([]byte(lines[i]), &ev) == nil && ev.ProjectID == projectID {
			out = append(out, ev)
		}
	}
	if out == nil {
		return []GrantAuditEvent{}
	}
	return out
}
