import { useEffect, useMemo, useState } from "react";
import { Download, RefreshCw, ShieldAlert, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { DependencyActivity } from "@/components/DependencyActivity";
import type { ToolchainItem } from "@/adapters/codegen-api";
import { NODE_PROFILE_OPTIONS, actionLabel } from "@/domain/dependencies";
import { cn } from "@/lib/utils";
import { selectActiveOperationForTarget, useDependenciesStore } from "@/store/dependencies-store";

function toolchainStateLabel(item: ToolchainItem): string {
  switch (item.state) {
    case "ready":
      return "Ready";
    case "update_available":
      return "Update available";
    case "not_installed":
      return "Not installed";
    case "unhealthy":
      return "Needs repair";
    case "blocked":
      return "Blocked";
    default:
      if (item.supported === false) return "Blocked";
      if (!item.installed) return "Not installed";
      return item.installed !== item.bundled ? "Update available" : "Ready";
  }
}

function stateToneClass(item: ToolchainItem): { badge: string; dot: string } {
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

function toolchainGroupKey(item: ToolchainItem): string {
  if (item.group) return item.group;
  const stack = item.stack.toLowerCase();
  if (stack.startsWith("go")) return "go";
  if (stack.startsWith("rust")) return "rust";
  if (stack === "nodejs" || stack === "ts-lsp") return "node";
  if (stack === "video") return "video";
  return "other";
}

const TOOLCHAIN_GROUP_LABELS: Record<string, string> = {
  go: "Go",
  rust: "Rust",
  node: "Node.js & TypeScript",
  video: "Video renderer",
  other: "Other toolchains",
};

function orderForBulk(targets: ToolchainItem[], allItems: ToolchainItem[]): ToolchainItem[] {
  const byStack = new Map(allItems.map((item) => [item.stack, item]));
  const depthCache = new Map<string, number>();
  const depthOf = (stack: string, seen: Set<string>): number => {
    if (depthCache.has(stack)) return depthCache.get(stack) ?? 0;
    if (seen.has(stack)) return 0;
    seen.add(stack);
    let depth = 0;
    const prereqs = byStack.get(stack)?.prerequisites ?? [];
    for (const prereq of prereqs) {
      const prereqDepth = byStack.has(prereq.stack) ? 1 + depthOf(prereq.stack, seen) : 1;
      depth = Math.max(depth, prereqDepth);
    }
    seen.delete(stack);
    depthCache.set(stack, depth);
    return depth;
  };
  return targets
    .map((item, index) => ({ item, index, depth: depthOf(item.stack, new Set()) }))
    .sort((a, b) => a.depth - b.depth || a.index - b.index)
    .map((entry) => entry.item);
}

async function waitForOperationTerminal(operationId: string): Promise<string | undefined> {
  const deadline = Date.now() + 15 * 60 * 1000;
  while (Date.now() < deadline) {
    const state = useDependenciesStore.getState();
    const current = state.operations[operationId];
    if (current && current.status !== "queued" && current.status !== "running") return current.status;
    await state.pollOperation(operationId);
    const next = useDependenciesStore.getState().operations[operationId];
    if (next && next.status !== "queued" && next.status !== "running") return next.status;
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  return undefined;
}

function ToolchainMeta({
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

function ToolchainRow({
  item,
  selectedProfiles,
  onProfilesChange,
}: {
  item: ToolchainItem;
  selectedProfiles: string[];
  onProfilesChange: (profiles: string[]) => void;
}) {
  const startOperation = useDependenciesStore((s) => s.startOperation);
  const actionPending = useDependenciesStore((s) => s.actionPending);
  const activeOp = useDependenciesStore((s) =>
    selectActiveOperationForTarget(s, "toolchain", item.stack),
  );
  const stateLabel = toolchainStateLabel(item);
  const tone = stateToneClass(item);
  const supported = item.supported !== false && item.state !== "blocked";
  const installed = item.installedVersion ?? item.installed ?? "";
  const target = item.targetVersion ?? item.bundled;
  const prerequisites = item.prerequisites ?? [];
  const prerequisitesReady = prerequisites.every((prerequisite) => prerequisite.ready);
  const prerequisiteBlocker = prerequisites.find((prerequisite) => !prerequisite.ready);
  const baseInstallable = supported && (item.installable ?? (!installed && item.state !== "unhealthy"));
  const installable = baseInstallable && prerequisitesReady;
  const updatable = supported && prerequisitesReady && (item.updatable ?? Boolean(installed && item.bundled && item.bundled !== item.installed && item.state !== "unhealthy"));
  const repairable = supported && prerequisitesReady && (item.repairable ?? true);
  const healthy = item.healthy === true;
  const provider = item.source ?? "Workspace-provisioned";
  const platform = item.platformOs && item.platformArch ? `${item.platformOs}/${item.platformArch}` : "backend platform";
  const installedLabel = installed || (item.state === "unhealthy" ? "Unknown" : "Not installed");
  const healthLabel = healthy ? "Verified" : item.state === "unhealthy" ? "Needs attention" : installed ? "Not verified" : "Not installed";

  const run = (action: "install" | "update" | "repair") => {
    void startOperation({
      kind: "toolchain",
      targetId: item.stack,
      action,
      ...(item.stack === "nodejs" && selectedProfiles.length > 0 ? { profiles: selectedProfiles } : {}),
    });
  };

  return (
    <div
      data-settings-item={`toolchain:${item.stack}`}
      tabIndex={-1}
      className="rounded-xl border border-border/80 bg-card/90 p-4 text-xs shadow-[inset_0_1px_0_rgba(255,255,255,0.03)] transition-colors hover:border-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-start gap-3">
          <span className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-border/70 bg-muted/50 text-primary">
            <Wrench className="size-4" aria-hidden="true" />
          </span>
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <h3 className="text-[13px] leading-5 font-semibold text-foreground">{item.name}</h3>
              <code className="rounded-md border border-border/60 bg-muted/40 px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">{item.stack}</code>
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
            <p className="text-[11px] leading-5 text-muted-foreground">{provider}</p>
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
          {baseInstallable && (
            <Button
              type="button"
              size="xs"
              disabled={!installable || Boolean(activeOp) || actionPending}
              title={prerequisiteBlocker ? `Install ${prerequisiteBlocker.name} first or use Install all` : undefined}
              onClick={() => run("install")}
            >
              <Download className="size-3.5" /> Install
            </Button>
          )}
          {updatable && (
            <Button type="button" size="xs" variant="outline" disabled={Boolean(activeOp) || actionPending} onClick={() => run("update")}>
              <Download className="size-3.5" /> Update
            </Button>
          )}
          <Button type="button" size="xs" variant="outline" disabled={!repairable || Boolean(activeOp) || actionPending} onClick={() => run("repair")}>
            <Wrench className="size-3.5" /> Repair
          </Button>
        </div>
      </div>

      <dl className="mt-3.5 grid grid-cols-2 gap-x-4 gap-y-3 border-t border-border/50 pt-3.5 sm:grid-cols-4">
        <ToolchainMeta label="Installed" mono>{installedLabel}</ToolchainMeta>
        <ToolchainMeta label="Target" mono>{target}</ToolchainMeta>
        <ToolchainMeta label="Health">
          <span className={healthy ? "text-emerald-700 dark:text-emerald-300" : item.state === "unhealthy" ? "text-amber-800 dark:text-amber-300" : "text-muted-foreground"}>
            {healthLabel}
          </span>
        </ToolchainMeta>
        <ToolchainMeta label="Platform" mono>{platform}</ToolchainMeta>
      </dl>

      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-[11px]">
        <span className="flex min-w-0 flex-wrap items-center gap-1.5">
          <span className="text-[10px] font-medium tracking-wider text-muted-foreground uppercase">Tools</span>
          {item.tools.map((tool) => (
            <code key={tool} className="rounded-md bg-muted/60 px-1.5 py-0.5 font-mono text-[10px] text-foreground/80">
              {tool}
            </code>
          ))}
        </span>
        {item.releaseTag && (
          <span className="flex items-center gap-1.5 text-muted-foreground">
            Release
            <code className="rounded-md bg-muted/60 px-1.5 py-0.5 font-mono text-[10px] text-foreground/80">{item.releaseTag}</code>
          </span>
        )}
      </div>

      {(item.blockedReason || item.compatibilityNote) && (
        <p
          role="status"
          className="mt-3.5 flex items-start gap-2 rounded-lg border border-amber-500/25 bg-amber-500/[0.07] px-2.5 py-2 text-[11px] leading-relaxed text-amber-800 dark:text-amber-300"
        >
          <ShieldAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span>{item.blockedReason ?? item.compatibilityNote}</span>
        </p>
      )}

      {prerequisites.length > 0 && (
        <div className="mt-3 border-t border-border/50 pt-2.5" data-testid={`toolchain-prerequisites-${item.stack}`}>
          <p className="text-[10px] font-medium tracking-wider text-muted-foreground uppercase">Prerequisites</p>
          <ul className="mt-1.5 space-y-1">
            {prerequisites.map((prerequisite) => (
              <li key={prerequisite.stack} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px]">
                <span className={cn("inline-flex items-center gap-1.5", prerequisite.ready ? "text-emerald-700 dark:text-emerald-300" : "text-amber-800 dark:text-amber-300")}>
                  <span className={cn("size-1.5 rounded-full", prerequisite.ready ? "bg-emerald-500" : "bg-amber-500")} aria-hidden="true" />
                  {prerequisite.name}
                </span>
                <code className="rounded bg-muted/60 px-1 py-0.5 font-mono text-[10px] text-foreground/80">{prerequisite.stack}</code>
                <span className="text-muted-foreground">
                  {prerequisite.ready
                    ? `Ready${prerequisite.installedVersion ? ` (${prerequisite.installedVersion})` : ""}`
                    : prerequisite.state === "blocked"
                      ? `Blocked${prerequisite.blockedReason ? `: ${prerequisite.blockedReason}` : ""}`
                      : prerequisite.state === "unhealthy"
                        ? "Needs repair"
                        : "Not installed"}
                </span>
                {!prerequisite.ready && prerequisite.blockedReason && prerequisite.state !== "blocked" && (
                  <span className="text-muted-foreground">{prerequisite.blockedReason}</span>
                )}
              </li>
            ))}
          </ul>
          {prerequisiteBlocker && (
            <p role="status" className="mt-1.5 text-[11px] leading-relaxed text-amber-800 dark:text-amber-300">
              Install {prerequisiteBlocker.name} first, or use Install all to install prerequisites in order.
            </p>
          )}
        </div>
      )}

      {item.sdkVersion && (
        <p className="mt-2 text-[11px] text-muted-foreground">
          SDK pair: <code className="rounded bg-muted/60 px-1 py-0.5 font-mono text-[10px] text-foreground/80">{item.sdkStack ?? "sdk"} {item.sdkVersion}</code>
          {item.sdkCompatible === false ? " · incompatible (Run Repair)" : " · compatible"}
        </p>
      )}

      {item.stack === "nodejs" && (
        <fieldset className="mt-3.5 border-t border-border/50 pt-3">
          <legend className="text-[10px] font-medium tracking-wider text-muted-foreground uppercase">Node.js dependency profiles</legend>
          <div className="mt-2 flex flex-wrap gap-x-4 gap-y-2">
            {NODE_PROFILE_OPTIONS.map((profile) => {
              const checked = selectedProfiles.includes(profile);
              const id = `node-profile-${profile}`;
              return (
                <div key={profile} className="flex items-center gap-1.5">
                  <Checkbox
                    id={id}
                    checked={checked}
                    disabled={Boolean(activeOp) || actionPending}
                    onCheckedChange={(next) => {
                      const set = new Set(selectedProfiles);
                      if (next === true) set.add(profile);
                      else set.delete(profile);
                      onProfilesChange(NODE_PROFILE_OPTIONS.filter((p) => set.has(p)));
                    }}
                  />
                  <Label htmlFor={id} className="text-[11px] font-normal capitalize">{profile}</Label>
                </div>
              );
            })}
          </div>
        </fieldset>
      )}
    </div>
  );
}

export function WorkspaceToolchainsTab({
  itemId,
  requestedProfiles = [],
}: {
  itemId?: string | null;
  requestedProfiles?: string[];
}) {
  const items = useDependenciesStore((s) => s.toolchains);
  const status = useDependenciesStore((s) => s.toolchainsStatus);
  const error = useDependenciesStore((s) => s.toolchainsError);
  const refreshing = useDependenciesStore((s) => s.toolchainsRefreshing);
  const actionError = useDependenciesStore((s) => s.actionError);
  const clearActionError = useDependenciesStore((s) => s.clearActionError);
  const loadToolchains = useDependenciesStore((s) => s.loadToolchains);
  const refreshToolchains = useDependenciesStore((s) => s.refreshToolchains);
  const startOperation = useDependenciesStore((s) => s.startOperation);
  const actionPending = useDependenciesStore((s) => s.actionPending);
  const [profileOverrides, setProfileOverrides] = useState<Record<string, string[]>>({});
  const [bulkBusy, setBulkBusy] = useState<"install" | "repair" | null>(null);

  useEffect(() => {
    const current = useDependenciesStore.getState().toolchainsStatus;
    if (current !== "idle" && current !== "error") return;
    const ac = new AbortController();
    void loadToolchains(ac.signal);
    return () => ac.abort();
  }, [loadToolchains]);

  useEffect(() => {
    if (!itemId) return;
    const id = itemId.replace(/^toolchain:/, "");
    const timer = window.setTimeout(() => {
      const target = `toolchain:${id}`;
      const el = Array.from(document.querySelectorAll<HTMLElement>("[data-settings-item]"))
        .find((candidate) => candidate.dataset.settingsItem === target);
      el?.focus();
      el?.scrollIntoView?.({ block: "nearest" });
    }, 60);
    return () => window.clearTimeout(timer);
  }, [itemId, status]);

  const itemNames = useMemo(
    () => Object.fromEntries(items.map((item) => [item.stack, item.name])),
    [items],
  );

  const requested = requestedProfiles.filter((p): p is string => (NODE_PROFILE_OPTIONS as readonly string[]).includes(p));
  const profilesFor = (item: ToolchainItem) => item.stack === "nodejs"
    ? NODE_PROFILE_OPTIONS.filter((profile) =>
        (item.profiles ?? []).includes(profile) ||
        requested.includes(profile) ||
        (profileOverrides.nodejs ?? []).includes(profile),
      )
    : [];
  const supportedItems = items.filter((item) => item.supported !== false && item.state !== "blocked");
  const prerequisitesReady = (item: ToolchainItem) => (item.prerequisites ?? []).every((prerequisite) => prerequisite.ready);
  const installTargets = orderForBulk(
    supportedItems.filter((item) => item.installable === true || item.state === "unhealthy" || (!item.installed && item.state !== "blocked" && item.installable !== false)),
    items,
  );
  const repairTargets = orderForBulk(
    supportedItems.filter((item) => !item.healthy && (item.repairable ?? true) && prerequisitesReady(item)),
    items,
  );

  async function runBulk(action: "install" | "repair", targets: ToolchainItem[]) {
    if (targets.length === 0 || bulkBusy || actionPending) return;
    setBulkBusy(action);
    try {
      const drainsPrerequisites = targets.some((target) => (target.prerequisites?.length ?? 0) > 0);
      for (const target of targets) {
        const selectedProfiles = profilesFor(target);
        const res = await startOperation({
          kind: "toolchain",
          targetId: target.stack,
          action,
          ...(target.stack === "nodejs" && selectedProfiles.length > 0 ? { profiles: selectedProfiles } : {}),
        });
        if (!res.ok) break;
        if (drainsPrerequisites) {
          const status = await waitForOperationTerminal(res.operation.id);
          if (status !== "succeeded") break;
        }
      }
    } finally {
      setBulkBusy(null);
    }
  }

  if (status === "loading" && items.length === 0) {
    return <PanelListSkeleton rows={5} label="Loading toolchains and language servers..." />;
  }

  return (
    <div className="space-y-5 text-xs">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="max-w-xl space-y-1">
          <h2 className="text-sm font-semibold text-foreground">Managed toolchains</h2>
          <p className="text-xs leading-relaxed text-muted-foreground">
            Reviewed on-demand runtimes, language servers and video dependencies. Exact versions are server-controlled.
          </p>
        </div>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
          <Button
            type="button"
            size="xs"
            disabled={bulkBusy !== null || actionPending || installTargets.length === 0}
            onClick={() => void runBulk("install", installTargets)}
          >
            <Download className="size-3.5" />
            {bulkBusy === "install" ? "Installing..." : `Install all${installTargets.length ? ` (${installTargets.length})` : ""}`}
          </Button>
          <Button
            type="button"
            size="xs"
            variant="outline"
            disabled={bulkBusy !== null || actionPending || repairTargets.length === 0}
            onClick={() => void runBulk("repair", repairTargets)}
          >
            <Wrench className="size-3.5" />
            {bulkBusy === "repair" ? "Repairing..." : `Repair all${repairTargets.length ? ` (${repairTargets.length})` : ""}`}
          </Button>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            disabled={refreshing}
            onClick={() => {
              const ac = new AbortController();
              void refreshToolchains(ac.signal);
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
              void loadToolchains(ac.signal);
            }}
          >
            Retry
          </Button>
        </div>
      )}

      {items.some((item) => `${item.blockedReason ?? ""} ${item.compatibilityNote ?? ""}`.includes("sandbox-setup")) && (
        <div role="status" className="rounded-xl border border-border/80 bg-muted/30 px-3.5 py-3 text-xs leading-relaxed text-foreground">
          <p className="font-medium">Native Windows sandbox setup required</p>
          <p className="mt-1 text-muted-foreground">
            Installed desktop package: open Start Menu → Masih Awam Workspace → Masih Awam Workspace CLI, or run this in PowerShell (no PATH entry is needed):
          </p>
          <pre className="mt-2 w-fit max-w-full overflow-x-auto rounded-lg border border-border/70 bg-card px-2.5 py-1.5 font-mono text-[11px] text-foreground select-all">&amp; "$env:LOCALAPPDATA\Programs\Masih Awam Workspace\mawam.exe" sandbox-setup</pre>
          <p className="mt-2 text-muted-foreground">Standalone CLI:</p>
          <pre className="mt-1 w-fit max-w-full overflow-x-auto rounded-lg border border-border/70 bg-card px-2.5 py-1.5 font-mono text-[11px] text-foreground select-all">.\mawam-cli-windows-amd64.exe sandbox-setup</pre>
          <p className="mt-2 text-muted-foreground">
            Run this from an administrator account and approve the same-account Windows UAC consent prompt once; cross-account administrator credentials are not supported. After setup reports "Native Windows sandbox provisioned and verified.", select Refresh (or Recheck sandbox). No app restart is needed; reopen the app only if the status does not refresh. Untrusted workloads never run elevated.
          </p>
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="mt-2"
            disabled={refreshing}
            onClick={() => {
              const ac = new AbortController();
              void refreshToolchains(ac.signal);
            }}
          >
            <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} /> Recheck sandbox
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

      <DependencyActivity kind="toolchain" itemNames={itemNames} />

      {items.length === 0 && status === "ready" && !error ? (
        <div className="rounded-xl border border-dashed border-border bg-muted/20 p-4 text-center text-muted-foreground">
          No toolchains are available in the reviewed catalog.
        </div>
      ) : (
        <div className="space-y-4">
          {Object.entries(TOOLCHAIN_GROUP_LABELS).map(([groupKey, label]) => {
            const groupItems = items.filter((item) => toolchainGroupKey(item) === groupKey);
            if (groupItems.length === 0) return null;
            return (
              <section key={groupKey} aria-label={label} className="space-y-3">
                <h3 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">{label}</h3>
                <div className="space-y-3">
                  {groupItems.map((item) => (
                    <ToolchainRow
                      key={item.stack}
                      item={item}
                      selectedProfiles={profilesFor(item)}
                      onProfilesChange={(profiles) => setProfileOverrides((prev) => ({ ...prev, [item.stack]: profiles }))}
                    />
                  ))}
                </div>
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}
