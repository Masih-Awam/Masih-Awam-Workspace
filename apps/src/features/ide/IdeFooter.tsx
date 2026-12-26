import type { IdeCapabilityReport, IdeLSPServerStatus, IdeTabState } from "@/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import type { IdeSseStatus } from "@/store/ide-store";

interface Props {
  mode: AuthoringMode;
  revision: number;
  sseStatus: IdeSseStatus;
  capabilities: IdeCapabilityReport | null;
  lspServers: IdeLSPServerStatus[];
  telemetryLoading?: boolean;
  activeTab: IdeTabState | null;
  cursorPos: { line: number; col: number };
}

export function IdeFooter({
  mode,
  revision,
  sseStatus,
  capabilities,
  lspServers,
  telemetryLoading = false,
  activeTab,
  cursorPos,
}: Props) {
  return (
    <footer className="flex h-6 shrink-0 items-center justify-between border-t border-border bg-card px-3 text-[11px] text-muted-foreground">
      <div className="flex items-center gap-3">
        <span>{mode === "highcode" ? `High-Code · r${revision}` : "Low-Code · Read-Only Inspection"}</span>
        <span className="hidden sm:inline">SSE: {sseStatus}</span>
        <span className="hidden md:inline">
          {mode === "highcode"
            ? telemetryLoading && !capabilities
              ? "Sandbox: checking... · LSP: checking..."
              : `Sandbox: ${capabilities?.strictReady ? capabilities.sandbox.activeDriver : "blocked"} · LSP: ${
                  lspServers.filter((s) => s.status === "supported").map((s) => s.server).join(", ") || "unavailable"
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
