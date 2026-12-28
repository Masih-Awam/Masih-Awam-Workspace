import { useEffect, useMemo, useState } from "react";
import { Database, Download, RefreshCw, ShieldAlert, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { DependencyActivity } from "@/components/DependencyActivity";
import type { Connector } from "@/domain/connectors";
import { actionLabel } from "@/domain/dependencies";
import { cn } from "@/lib/utils";
import { selectActiveOperationForTarget, useDependenciesStore } from "@/store/dependencies-store";

function connectorStateLabel(item: Connector): string {
  switch (item.state) {
    case "ready":
      return "Ready";
    case "update_available":
      return "Update available";
    case "not_installed":
      return "Not installed";
    case "unhealthy":
      return "Needs repair";
    case "corrupt":
      return "State damaged";
    case "blocked":
      return "Blocked";
    default:
      if (item.installed) return item.update && !item.skipped ? "Update available" : "Ready";
      return "Not installed";
  }
}

function connectorToneClass(item: Connector): { badge: string; dot: string } {
  switch (item.state) {
    case "ready":
      return {
        badge: "border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
        dot: "bg-emerald-500",
      };
    case "update_available":
      return {
        badge: "border-sky-500/25 bg-sky-500/10 text-sky-700 dark:text-sky-300",
        dot: "bg-sky-500",
      };
    case "unhealthy":
    case "corrupt":
      return {
        badge: "border-amber-500/25 bg-amber-500/10 text-amber-800 dark:text-amber-300",
        dot: "bg-amber-500",
      };
    case "blocked":
      return {
        badge: "border-destructive/25 bg-destructive/10 text-destructive",
        dot: "bg-destructive",
      };
    default:
      return {
        badge: "border-border/70 bg-muted/40 text-muted-foreground",
        dot: "bg-muted-foreground/70",
      };
  }
}

function ConnectorMeta({
  label,
  children,
  mono = false,
}: {
  label: string;
  children: React.ReactNode;
  mono?: boolean;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-[10px] font-medium tracking-wider text-muted-foreground uppercase">{label}</dt>
      <dd className={cn("mt-0.5 truncate text-xs text-foreground", mono && "font-mono")}>{children}</dd>
    </div>
  );
}

function ConnectorRow({ item }: { item: Connector }) {
  const startOperation = useDependenciesStore((s) => s.startOperation);
  const skipConnectorUpdate = useDependenciesStore((s) => s.skipConnectorUpdate);
  const actionPending = useDependenciesStore((s) => s.actionPending);
  const activeOp = useDependenciesStore((s) =>
    selectActiveOperationForTarget(s, "connector", item.engine),
  );
  const stateLabel = connectorStateLabel(item);
  const tone = connectorToneClass(item);
  const installable = item.installable ?? !item.installed;
  const updatable = item.updatable ?? Boolean(item.installed && item.update && !item.skipped);
  const repairable = item.repairable ?? true;
  const installedLabel = item.installedVersion ?? item.installed ?? "";
  const targetLabel = item.targetVersion ?? item.bundled;
  const driverLabel = `${item.driver}${item.driverVersion ?? item.bundled ? ` ${item.driverVersion ?? item.bundled}` : ""}`;
  const sourceLabel = item.source === "builtin" ? "Built-in multicall binary" : "Bundled connector";
  const healthy = item.healthy === true;
  const installedDisplay = installedLabel || (item.state === "unhealthy" || item.state === "corrupt" ? "Unknown" : "Not installed");
  const healthLabel = healthy ? "Verified" : item.state === "unhealthy" || item.state === "corrupt" ? "Needs attention" : installedLabel ? "Not verified" : "Not installed";

  const run = (action: "install" | "update" | "repair") => {
    void startOperation({ kind: "connector", targetId: item.engine, action });
  };

  return (
    <div
      data-settings-item={`connector:${item.engine}`}
      tabIndex={-1}
      className="rounded-xl border border-border/80 bg-card/90 p-4 text-xs shadow-[inset_0_1px_0_rgba(255,255,255,0.03)] transition-colors hover:border-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-border/70 bg-muted/50 text-primary">
            <Database className="size-4" aria-hidden="true" />
          </span>
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <h3 className="text-[13px] leading-5 font-semibold text-foreground">{item.name}</h3>
              <code className="rounded-md border border-border/60 bg-muted/40 px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">{item.engine}</code>
              <span className={cn("inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[10px] font-medium", tone.badge)}>
                <span className={cn("size-1.5 rounded-full", tone.dot)} aria-hidden="true" />
                {stateLabel}
              </span>
              {activeOp && (
                <Badge variant="outline" className="text-[10px]">
                  {actionLabel(activeOp.action)} in progress
                </Badge>
              )}
            </div>
            <p className="text-[11px] leading-5 text-muted-foreground">{sourceLabel}</p>
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
          {installable && (
            <Button type="button" size="xs" disabled={Boolean(activeOp) || actionPending} onClick={() => run("install")}>
              <Download className="size-3.5" /> Install
            </Button>
          )}
          {updatable && (
            <Button type="button" size="xs" variant="outline" disabled={Boolean(activeOp) || actionPending} onClick={() => run("update")}>
              <Download className="size-3.5" /> Update
            </Button>
          )}
          {item.update && !item.skipped && (
            <Button
              type="button"
              size="xs"
              variant="ghost"
              disabled={Boolean(activeOp) || actionPending}
              onClick={() => void skipConnectorUpdate(item.engine)}
            >
              Skip update
            </Button>
          )}
          <Button type="button" size="xs" variant="outline" disabled={!repairable || Boolean(activeOp) || actionPending} onClick={() => run("repair")}>
            <Wrench className="size-3.5" /> Repair
          </Button>
        </div>
      </div>

      <dl className="mt-3.5 grid grid-cols-2 gap-x-4 gap-y-3 border-t border-border/50 pt-3.5 sm:grid-cols-4">
        <ConnectorMeta label="Driver" mono>{driverLabel}</ConnectorMeta>
        <ConnectorMeta label="Installed" mono>{installedDisplay}</ConnectorMeta>
        <ConnectorMeta label="Target" mono>{targetLabel}</ConnectorMeta>
        <ConnectorMeta label="Health">
          <span className={healthy ? "text-emerald-700 dark:text-emerald-300" : item.state === "unhealthy" || item.state === "corrupt" ? "text-amber-800 dark:text-amber-300" : "text-muted-foreground"}>
            {healthLabel}
          </span>
        </ConnectorMeta>
      </dl>

      {item.engine === "sqlite" && (
        <p className="mt-3 text-[11px] leading-relaxed text-muted-foreground">
          SQLite uses the embedded driver directly; no external database server is installed or required.
        </p>
      )}

      {(item.blockedReason || item.compatibilityNote) && (
        <p
          role="status"
          className="mt-3.5 flex items-start gap-2 rounded-lg border border-amber-500/25 bg-amber-500/[0.07] px-2.5 py-2 text-[11px] leading-relaxed text-amber-800 dark:text-amber-300"
        >
          <ShieldAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span>{item.blockedReason ?? item.compatibilityNote}</span>
        </p>
      )}
    </div>
  );
}

export function WorkspaceDatabasesTab({ itemId }: { itemId?: string | null }) {
  const connectors = useDependenciesStore((s) => s.connectors);
  const status = useDependenciesStore((s) => s.connectorsStatus);
  const error = useDependenciesStore((s) => s.connectorsError);
  const refreshing = useDependenciesStore((s) => s.connectorsRefreshing);
  const actionError = useDependenciesStore((s) => s.actionError);
  const clearActionError = useDependenciesStore((s) => s.clearActionError);
  const loadConnectors = useDependenciesStore((s) => s.loadConnectors);
  const refreshConnectors = useDependenciesStore((s) => s.refreshConnectors);
  const startOperation = useDependenciesStore((s) => s.startOperation);
  const actionPending = useDependenciesStore((s) => s.actionPending);
  const [bulkBusy, setBulkBusy] = useState<"install" | "repair" | null>(null);

  useEffect(() => {
    const current = useDependenciesStore.getState().connectorsStatus;
    if (current !== "idle" && current !== "error") return;
    const ac = new AbortController();
    void loadConnectors(ac.signal);
    return () => ac.abort();
  }, [loadConnectors]);

  useEffect(() => {
    if (!itemId) return;
    const id = itemId.replace(/^connector:/, "");
    const timer = window.setTimeout(() => {
      const target = `connector:${id}`;
      const el = Array.from(document.querySelectorAll<HTMLElement>("[data-settings-item]"))
        .find((candidate) => candidate.dataset.settingsItem === target);
      el?.focus();
      el?.scrollIntoView?.({ block: "nearest" });
    }, 60);
    return () => window.clearTimeout(timer);
  }, [itemId]);

  const itemNames = useMemo(
    () => Object.fromEntries(connectors.map((item) => [item.engine, item.name])),
    [connectors],
  );

  const installTargets = connectors.filter((item) => item.state !== "blocked" && (item.installable === true || item.state === "unhealthy" || (!item.installed && item.installable !== false)));
  const repairTargets = connectors.filter((item) => item.state !== "blocked" && !item.healthy && (item.repairable ?? true));

  async function runBulk(action: "install" | "repair", targets: Connector[]) {
    if (targets.length === 0 || bulkBusy || actionPending) return;
    setBulkBusy(action);
    try {
      for (const target of targets) {
        await startOperation({ kind: "connector", targetId: target.engine, action });
      }
    } finally {
      setBulkBusy(null);
    }
  }

  if (status === "loading" && connectors.length === 0) {
    return <PanelListSkeleton rows={4} label="Loading database connectors..." />;
  }

  return (
    <div className="space-y-5 text-xs">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="max-w-xl space-y-1">
          <h2 className="text-sm font-semibold text-foreground">Database connectors</h2>
          <p className="text-xs leading-relaxed text-muted-foreground">
            Database drivers embedded or bundled with the Workspace. No PostgreSQL, MySQL or MariaDB server is installed here.
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
          {installTargets.length > 0 && (
            <Button
              type="button"
              size="xs"
              disabled={bulkBusy !== null || actionPending || installTargets.length === 0}
              onClick={() => void runBulk("install", installTargets)}
            >
              <Download className="size-3.5" />
              {bulkBusy === "install" ? "Installing..." : `Install all (${installTargets.length})`}
            </Button>
          )}
          {repairTargets.length > 0 && (
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={bulkBusy !== null || actionPending || repairTargets.length === 0}
              onClick={() => void runBulk("repair", repairTargets)}
            >
              <Wrench className="size-3.5" />
              {bulkBusy === "repair" ? "Repairing..." : `Repair all (${repairTargets.length})`}
            </Button>
          )}
          <Button
            type="button"
            size="xs"
            variant="ghost"
            disabled={refreshing}
            onClick={() => {
              const ac = new AbortController();
              void refreshConnectors(ac.signal);
            }}
          >
            <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} /> Refresh
          </Button>
        </div>
      </div>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-xl border border-destructive/30 bg-destructive/10 px-3.5 py-2.5 text-destructive">
          <span>{error}</span>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            onClick={() => {
              const ac = new AbortController();
              void loadConnectors(ac.signal);
            }}
          >
            Retry
          </Button>
        </div>
      )}

      {actionError && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-xl border border-destructive/30 bg-destructive/10 px-3.5 py-2.5 text-destructive">
          <span>{actionError.remediation ? `${actionError.message} ${actionError.remediation}` : actionError.message}</span>
          <Button type="button" size="xs" variant="ghost" onClick={clearActionError}>
            Dismiss
          </Button>
        </div>
      )}

      <DependencyActivity kind="connector" itemNames={itemNames} />

      {connectors.length === 0 && status === "ready" && !error ? (
        <div className="rounded-xl border border-dashed border-border bg-muted/20 p-4 text-center text-muted-foreground">
          No database connectors are registered in the sandbox.
        </div>
      ) : (
        <div className="space-y-3">
          {connectors.map((item) => (
            <ConnectorRow key={item.engine} item={item} />
          ))}
        </div>
      )}
    </div>
  );
}
