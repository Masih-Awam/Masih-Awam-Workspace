import { RefreshCw } from "lucide-react";
import type { IdeCapabilityReport, IdeLSPServerStatus, IdeTabState } from "@/features/ide/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import { requestProjectSyncReconcile } from "@/lib/project-sync";
import { useProjectSyncStatus } from "@/store/sync-store";

function evidenceLabel(evidence?: string): string {
  switch (evidence) {
    case "last_verified_metadata":
      return "last verified";
    case "host_presence_only":
      return "presence only";
    case "owner_pinned_metadata_pending_admission":
      return "pin pending admission";
    case "metadata_presence_failed":
      return "missing/incomplete";
    case "metadata_unverified":
      return "unverified";
    default:
      return "";
  }
}

interface Props {
  projectId?: string;
  mode: AuthoringMode;
  revision: number;
  capabilities: IdeCapabilityReport | null;
  lspServers: IdeLSPServerStatus[];
  telemetryLoading?: boolean;
  activeTab: IdeTabState | null;
  cursorPos: { line: number; col: number };
}

export function IdeFooter({
  projectId,
  mode,
  revision,
  capabilities,
  lspServers,
  telemetryLoading = false,
  activeTab,
  cursorPos,
}: Props) {
  const sync = useProjectSyncStatus(projectId, ["base", "source"]);
  const showSync = mode === "highcode";
  const canRetry = showSync && (sync.label === "Sync failed" || sync.label === "Signed out");

  return (
    <footer className="flex h-6 shrink-0 items-center justify-between border-t border-border bg-card px-3 text-[11px] text-muted-foreground">
      <div className="flex items-center gap-3">
        <span>{mode === "highcode" ? `High-Code · r${revision}` : "Low-Code · Read-Only Inspection"}</span>
        {showSync && (
          <span className="inline-flex items-center gap-1">
            <span
              data-testid="ide-sync-status"
              title={`${sync.label} — ${sync.detail}`}
              aria-label={`Sync status: ${sync.label}. ${sync.detail}`}
            >
              Sync: {sync.label}
            </span>
            {canRetry && (
              <button
                type="button"
                aria-label="Retry sync"
                title="Retry sync now"
                onClick={() => requestProjectSyncReconcile(projectId, "manual")}
                className="inline-flex items-center gap-1 rounded px-1 py-0.5 text-[11px] text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <RefreshCw className="size-3" />
                <span className="hidden sm:inline">Retry</span>
              </button>
            )}
          </span>
        )}
        <span className="hidden md:inline">
          {mode === "highcode"
            ? telemetryLoading && !capabilities
              ? "Sandbox: checking... · LSP: checking..."
              : `Sandbox: ${capabilities?.strictReady ? capabilities.sandbox.activeDriver : "blocked"} · LSP: ${
                  lspServers
                    .filter((s) => s.status === "supported")
                    .map((s) => {
                      const label = evidenceLabel(s.evidence);
                      return label ? `${s.server} (${label})` : s.server;
                    })
                    .join(", ") || "unavailable"
                }`
            : "Read-only artifact browser"}
        </span>
      </div>
      {activeTab && !activeTab.binary && (
        <span className="font-mono">
          Ln {cursorPos.line}, Col {cursorPos.col}
        </span>
      )}
    </footer>
  );
}
