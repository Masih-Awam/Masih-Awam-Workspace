import { useEffect, useMemo } from "react";
import { Database, Download, RefreshCw, ShieldAlert, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { DependencyActivity } from "@/components/DependencyActivity";
import type { Connector } from "@/domain/connectors";
import { actionLabel } from "@/domain/dependencies";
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

function ConnectorRow({ item }: { item: Connector }) {
  const startOperation = useDependenciesStore((s) => s.startOperation);
  const skipConnectorUpdate = useDependenciesStore((s) => s.skipConnectorUpdate);
  const actionPending = useDependenciesStore((s) => s.actionPending);
  const activeOp = useDependenciesStore((s) =>
    selectActiveOperationForTarget(s, "connector", item.engine),
  );
  const stateLabel = connectorStateLabel(item);
  const installable = item.installable ?? !item.installed;
  const updatable = item.updatable ?? Boolean(item.installed && item.update && !item.skipped);
  const repairable = item.repairable ?? true;
  const installedLabel = item.installedVersion ?? item.installed ?? "Not installed";
  const targetLabel = item.targetVersion ?? item.bundled;
  const driverLabel = `${item.driver}${item.driverVersion ?? item.bundled ? ` ${item.driverVersion ?? item.bundled}` : ""}`;
  const sourceLabel = item.source === "builtin" ? "Built-in multicall binary" : "Bundled connector";
  const healthy = item.healthy === true;

  const run = (action: "install" | "update" | "repair") => {
    void startOperation({ kind: "connector", targetId: item.engine, action });
  };

  return (
    <div
      data-settings-item={`connector:${item.engine}`}
      tabIndex={-1}
      className="rounded-lg border border-border bg-card p-3 text-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-2">
            <Database className="size-4 shrink-0 text-primary" aria-hidden="true" />
            <span className="font-semibold text-foreground">{item.name}</span>
            <span className="font-mono text-[10px] text-muted-foreground">{item.engine}</span>
            <Badge variant={stateLabel === "Ready" ? "secondary" : "outline"} className="text-[10px]">
              {stateLabel}
            </Badge>
            {activeOp && (
              <Badge variant="outline" className="text-[10px]">
                {actionLabel(activeOp.action)} running
              </Badge>
            )}
          </div>
          <dl className="grid grid-cols-2 gap-x-4 gap-y-0.5 text-[11px] sm:grid-cols-3">
            <div><dt className="inline text-muted-foreground">Driver: </dt><dd className="inline font-mono">{driverLabel}</dd></div>
            <div><dt className="inline text-muted-foreground">Installed: </dt><dd className="inline font-mono">{installedLabel}</dd></div>
            <div><dt className="inline text-muted-foreground">Target: </dt><dd className="inline font-mono">{targetLabel}</dd></div>
            <div><dt className="inline text-muted-foreground">Source: </dt><dd className="inline">{sourceLabel}</dd></div>
            <div><dt className="inline text-muted-foreground">Health: </dt><dd className="inline">{healthy ? "Verified" : installedLabel === "Not installed" ? "Not installed" : "Not verified"}</dd></div>
            <div><dt className="inline text-muted-foreground">Profiles: </dt><dd className="inline">Workspace default</dd></div>
          </dl>
          {(item.blockedReason || item.compatibilityNote) && (
            <p role="status" className="flex items-start gap-1.5 text-[11px] text-amber-700 dark:text-amber-400">
              <ShieldAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
              <span>{item.blockedReason ?? item.compatibilityNote}</span>
            </p>
          )}
          {item.engine === "sqlite" && (
            <p className="text-[11px] text-muted-foreground">
              SQLite uses the embedded driver directly; no external database server is installed or required.
            </p>
          )}
        </div>
        <div className="flex shrink-0 flex-wrap gap-1.5">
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

  if (status === "loading" && connectors.length === 0) {
    return <PanelListSkeleton rows={4} label="Loading database connectors..." />;
  }

  return (
    <div className="space-y-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-muted-foreground">
          Database drivers embedded or bundled with the Workspace. No PostgreSQL, MySQL or MariaDB server is installed here.
        </p>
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

      {error && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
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
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
          <span>{actionError.remediation ? `${actionError.message} ${actionError.remediation}` : actionError.message}</span>
          <Button type="button" size="xs" variant="ghost" onClick={clearActionError}>
            Dismiss
          </Button>
        </div>
      )}

      {connectors.length === 0 && status === "ready" && !error ? (
        <div className="rounded-md border border-border bg-muted/20 p-3 text-muted-foreground">
          No database connectors are registered in the sandbox.
        </div>
      ) : (
        <div className="max-h-[30rem] space-y-2 overflow-y-auto pr-1">
          {connectors.map((item) => (
            <ConnectorRow key={item.engine} item={item} />
          ))}
        </div>
      )}

      <DependencyActivity kind="connector" itemNames={itemNames} />
    </div>
  );
}
