package sandboxd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// SetOperations attaches a shared dependency operation manager to the daemon.
func (d *Daemon) SetOperations(m *dependency.Manager) { d.ops = m }

// Operations returns the initialized operation manager, creating one for in-process test/CLI use.
func (d *Daemon) Operations() (*dependency.Manager, error) {
	if d == nil {
		return nil, dependency.New(dependency.CodeSandboxUnavailable, dependency.PhasePreflight, "Sandbox daemon is not configured.", "Restart the Workspace.", false, nil)
	}
	d.opsMu.Lock()
	defer d.opsMu.Unlock()
	if d.ops != nil {
		return d.ops, nil
	}
	stateDir := filepath.Join(os.TempDir(), "mawam-dependency-operations")
	if d.store != nil && d.store.dir != "" {
		stateDir = d.store.dir
	}
	m, err := dependency.NewManager(stateDir, d.validateDependencyRequest, d.runDependencyOperation)
	if err != nil {
		if de := dependency.AsError(err); de != nil {
			return nil, de
		}
		return nil, dependency.New(dependency.CodeStateWriteFailed, dependency.PhasePreflight, "Dependency operation storage could not be initialized.", "Fix permissions/free space in the Workspace state directory.", false, err)
	}
	d.ops = m
	return d.ops, nil
}

// CloseOperations cancels and drains the dependency operation manager on graceful shutdown.
func (d *Daemon) CloseOperations(ctx context.Context) error {
	if d == nil {
		return nil
	}
	d.opsMu.Lock()
	m := d.ops
	d.opsMu.Unlock()
	if m == nil {
		return nil
	}
	return m.Close(ctx)
}

func (d *Daemon) validateDependencyRequest(req dependency.Request) (dependency.Request, string, *dependency.Error) {
	switch req.Kind {
	case dependency.KindConnector:
		if d.store == nil {
			return req, "", dependency.New(dependency.CodeSandboxUnavailable, dependency.PhasePreflight, "Connector store is not configured.", "Restart the Workspace.", false, nil)
		}
		b, ok := d.store.bundled[req.TargetID]
		if !ok {
			return req, "", dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "That database connector is not in the reviewed catalog.", "Refresh Workspace Settings and pick one of the listed connectors.", false, nil)
		}
		item, err := d.store.List()
		if err != nil {
			return req, "", dependency.New(dependency.CodeStateReadFailed, dependency.PhasePreflight, "Connector inventory could not be read.", "Check the Workspace state directory and retry.", true, err)
		}
		var current *Item
		for i := range item {
			if item[i].Engine == req.TargetID {
				current = &item[i]
				break
			}
		}
		if current == nil {
			return req, "", dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "That database connector is not in the reviewed catalog.", "Refresh Workspace Settings and pick one of the listed connectors.", false, nil)
		}
		if req.Action == dependency.ActionUpdate && (!current.Update || current.Skipped || !current.Updatable) {
			return req, "", dependency.New(dependency.CodeUnsupportedAction, dependency.PhasePreflight, "No connector update is currently available.", "Use Repair to re-verify the current connector.", false, nil)
		}
		if req.Action == dependency.ActionRepair && !current.Repairable {
			return req, "", dependency.New(dependency.CodeUnsupportedAction, dependency.PhasePreflight, "Connector is not installed yet; install it instead.", "Use the Install action for this connector.", false, nil)
		}
		if len(req.Profiles) > 0 {
			return req, "", dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Database connectors do not accept dependency profiles.", "Remove profiles from the connector request.", false, nil)
		}
		return dependency.Request{Kind: req.Kind, TargetID: req.TargetID, Action: req.Action}, b.Version, nil
	case dependency.KindToolchain:
		if d.toolchains == nil {
			return req, "", dependency.New(dependency.CodeSandboxUnavailable, dependency.PhasePreflight, "Toolchain store is not configured.", "Restart the Workspace.", false, nil)
		}
		spec, ok := d.toolchains.catalog[req.TargetID]
		if !ok {
			return req, "", dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "That toolchain is not in the reviewed catalog.", "Refresh Workspace Settings and pick one of the listed toolchains.", false, nil)
		}
		var profiles []string
		if req.TargetID == "nodejs" {
			norm, err := toolchain.NormalizeProfiles(req.Profiles)
			if err != nil {
				return req, "", dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Unknown Node.js dependency profile requested.", "Choose only backend, frontend, or fullstack profiles.", false, err)
			}
			profiles = norm
		} else if len(req.Profiles) > 0 {
			return req, "", dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Only the Node.js toolchain accepts dependency profiles.", "Remove profiles from this toolchain request.", false, nil)
		}
		items, err := d.toolchains.List()
		if err != nil {
			return req, "", dependency.New(dependency.CodeStateReadFailed, dependency.PhasePreflight, "Toolchain inventory could not be read.", "Check the Workspace state directory and retry.", true, err)
		}
		var current *toolchain.Item
		for i := range items {
			if items[i].Stack == req.TargetID {
				current = &items[i]
				break
			}
		}
		if current == nil {
			return req, "", dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "That toolchain is not in the reviewed catalog.", "Refresh Workspace Settings.", false, nil)
		}
		if !current.Supported {
			code := current.ErrorCode
			if code == "" {
				code = dependency.CodeUnsupportedPlatform
			}
			reason := current.BlockedReason
			if reason == "" {
				reason = current.CompatibilityNote
			}
			if reason == "" {
				reason = "This toolchain is not supported on the current platform."
			}
			remediation := "Review the platform or prerequisite guidance in Workspace Settings."
			if code == dependency.CodeMissingPrerequisite {
				remediation = "Install the documented prerequisite and retry."
			}
			return req, "", dependency.New(code, dependency.PhasePreflight, reason, remediation, false, nil)
		}
		if req.Action == dependency.ActionUpdate && !current.Updatable {
			return req, "", dependency.New(dependency.CodeUnsupportedAction, dependency.PhasePreflight, "No toolchain update is available for this item.", "Use Install for a missing toolchain or Repair to re-verify the current one.", false, nil)
		}
		if req.Action == dependency.ActionRepair && !current.Repairable {
			return req, "", dependency.New(dependency.CodeUnsupportedAction, dependency.PhasePreflight, "Toolchain is not installed yet; install it instead.", "Use the Install action for this toolchain.", false, nil)
		}
		return dependency.Request{Kind: req.Kind, TargetID: req.TargetID, Action: req.Action, Profiles: profiles}, spec.Version, nil
	default:
		return req, "", dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Unsupported dependency kind.", "Use connector or toolchain.", false, nil)
	}
}

func (d *Daemon) runDependencyOperation(ctx context.Context, req dependency.Request, _ dependency.Reporter) (dependency.Result, *dependency.Error) {
	switch req.Kind {
	case dependency.KindConnector:
		item, err := d.store.InstallAction(ctx, req.TargetID, req.Action)
		if err != nil {
			de := structuredError(dependency.PhasePreflight, req.TargetID, err)
			if errors.Is(err, ErrUnknownEngine) {
				return dependency.Result{}, dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "That database connector is not in the reviewed catalog.", "Refresh Workspace Settings.", false, err)
			}
			return dependency.Result{}, de
		}
		if item.Installed == "" || !item.Healthy {
			de := dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Connector installation finished without a verified healthy connector.", "Inspect the operation log and run Repair.", true, nil)
			de.Target = req.TargetID
			return dependency.Result{}, de
		}
		return dependency.Result{Version: item.Installed}, nil
	case dependency.KindToolchain:
		item, err := d.toolchains.InstallAction(ctx, req.TargetID, req.Profiles, req.Action)
		if err != nil {
			de := structuredError(dependency.PhasePreflight, req.TargetID, err)
			if errors.Is(err, ErrUnknownToolchain) {
				return dependency.Result{}, dependency.New(dependency.CodeUnknownTarget, dependency.PhasePreflight, "That toolchain is not in the reviewed catalog.", "Refresh Workspace Settings.", false, err)
			}
			return dependency.Result{}, de
		}
		if item.Installed == "" || !item.Healthy {
			de := dependency.New(dependency.CodeHealthCheckFailed, dependency.PhaseHealth, "Toolchain installation finished without verified health metadata.", "Inspect the operation log and run Repair.", true, nil)
			de.Target = req.TargetID
			return dependency.Result{}, de
		}
		return dependency.Result{Version: item.Installed, Profiles: item.Profiles}, nil
	default:
		return dependency.Result{}, dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Unsupported dependency kind.", "Use connector or toolchain.", false, nil)
	}
}

func dependencyActorFromRequest(r *http.Request) string {
	actor := strings.TrimSpace(r.Header.Get("X-Mawam-Dependency-Actor"))
	if len(actor) > 128 {
		return ""
	}
	for i := 0; i < len(actor); i++ {
		if actor[i] < 0x20 || actor[i] == 0x7f {
			return ""
		}
	}
	return actor
}

func (d *Daemon) startOperation(w http.ResponseWriter, r *http.Request) {
	m, err := d.Operations()
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	var req dependency.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		writeDependencyError(w, dependency.New(dependency.CodeInvalidRequest, dependency.PhasePreflight, "Invalid dependency operation request body.", "Send kind, targetId, action and optional profiles.", false, err))
		return
	}
	actor := dependencyActorFromRequest(r)
	var op dependency.Operation
	var created bool
	var derr *dependency.Error
	if actor != "" {
		op, created, derr = m.Submit(req, actor)
	} else {
		op, created, derr = m.Submit(req)
	}
	if derr != nil {
		writeDependencyError(w, derr)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}
	writeJSON(w, status, op)
}

func (d *Daemon) listOperations(w http.ResponseWriter, r *http.Request) {
	m, err := d.Operations()
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	kind := dependency.Kind(strings.TrimSpace(r.URL.Query().Get("kind")))
	targetID := strings.TrimSpace(r.URL.Query().Get("targetId"))
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		_, _ = fmt.Sscan(raw, &limit)
	}
	actor := dependencyActorFromRequest(r)
	var items []dependency.Operation
	var derr *dependency.Error
	if actor != "" {
		items, derr = m.List(kind, targetID, limit, actor)
	} else {
		items, derr = m.List(kind, targetID, limit)
	}
	if derr != nil {
		writeDependencyError(w, derr)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (d *Daemon) getOperation(w http.ResponseWriter, r *http.Request) {
	m, err := d.Operations()
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	var after int64
	if raw := r.URL.Query().Get("after"); raw != "" {
		_, _ = fmt.Sscan(raw, &after)
	}
	actor := dependencyActorFromRequest(r)
	var op dependency.Operation
	var derr *dependency.Error
	if actor != "" {
		op, derr = m.Get(r.PathValue("id"), after, true, actor)
	} else {
		op, derr = m.Get(r.PathValue("id"), after, true)
	}
	if derr != nil {
		writeDependencyError(w, derr)
		return
	}
	writeJSON(w, http.StatusOK, op)
}

func (d *Daemon) retryOperation(w http.ResponseWriter, r *http.Request) {
	m, err := d.Operations()
	if err != nil {
		writeDependencyError(w, err)
		return
	}
	actor := dependencyActorFromRequest(r)
	var op dependency.Operation
	var created bool
	var derr *dependency.Error
	if actor != "" {
		op, created, derr = m.Retry(r.PathValue("id"), actor)
	} else {
		op, created, derr = m.Retry(r.PathValue("id"))
	}
	if derr != nil {
		writeDependencyError(w, derr)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}
	writeJSON(w, status, op)
}

func writeDependencyError(w http.ResponseWriter, err error) {
	de := dependency.AsError(err)
	if de == nil {
		de = dependency.New(dependency.CodeFailed, dependency.PhasePreflight, "Dependency operation failed.", "Review the Workspace log and retry.", true, err)
	}
	status := dependency.HTTPStatusForCode(de.Code)
	writeJSON(w, status, map[string]any{
		"error":       de.Code,
		"code":        de.Code,
		"message":     de.Message,
		"remediation": de.Remediation,
		"retryable":   de.Retryable,
		"phase":       de.Phase,
		"target":      de.Target,
	})
}
