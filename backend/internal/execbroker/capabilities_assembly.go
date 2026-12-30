package execbroker

import (
	"runtime"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

func assembleCapabilityReport(
	sb sandboxd.SandboxCapabilities,
	strict bool,
	strictReason string,
	toolchains map[string]ToolProbe,
	lsps map[string]ToolProbe,
) CapabilityReport {
	tasks := make([]TaskProfile, 0, len(baseTaskProfiles))
	for _, tp := range baseTaskProfiles {
		item := tp
		tool := toolchains[item.Tool]
		switch {
		case !strict:
			item.Status = StatusBlocked
			item.Reason = "strict OS sandbox unavailable: " + strictReason
		case item.Category == "restore" && item.RequiresLockfile:
			item.Status = StatusBlocked
			item.Reason = "cold registry dependency restore requires owner-approved registry egress grant (offline cache-only mode cannot fetch uncached dependencies)"
		case tool.Status != StatusSupported:
			item.Status = StatusUnavailable
			item.Reason = tool.Reason
		default:
			item.Status = StatusSupported
		}
		tasks = append(tasks, item)
	}

	return CapabilityReport{
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		DiscoveredAt: time.Now().UTC(),
		Sandbox:      sb,
		StrictReady:  strict,
		Toolchains:   toolchains,
		LSPs:         lsps,
		Tasks:        tasks,
		Policy: ExecutionPolicy{
			DefaultExecutionMode: ExecutionModeAgentFirst,
			WorkspaceJobsOptIn:   true,
			NetworkDefault:       "deny",
			ReservedOwnerPolicies: map[string]string{
				"dependencyMutation": "DENIED (requires owner-approved dependency-change grant & lockfile diff review)",
				"lifecycleScripts":   "DENIED (npm --ignore-scripts enforced; Rust build.rs/proc-macros/build-dependencies blocked)",
				"rawShellOrPTY":      "DENIED (disabled by default; allowlisted non-shell task profiles only)",
				"registryEgress":     "DENIED (offline/cache-only by default; cold restore requires separate dependency.restore grant + egress proxy)",
				"agentExecution":     "ENFORCED (requires owner-issued scoped grant or active dev_session; default-deny)",
				"trustedPublish":     "DEFERRED (dev execution produces WORKSPACE_SANDBOX_DEV only; trustedForPublish=false)",
			},
			ProposedGrantContract: ProposedGrantContract{
				Status:              "active_enforced",
				ScopeFields:         []string{"actorId", "credentialId", "projectId", "capability", "tasks", "revision", "treeDigest", "expiresAt"},
				MaxTTLSeconds:       900,
				RequiresUserConfirm: true,
				Auditable:           true,
				Revocable:           true,
				Note:                "OWASP/RFC-9700-aligned scoped grant & reusable dev_session enforcement active across HTTP, MCP, and broker.",
			},
		},
	}
}
