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
  const supported = item.supported !== false && item.state !== "blocked";
  const installed = item.installedVersion ?? item.installed ?? "";
  const target = item.targetVersion ?? item.bundled;
  const installable = supported && (item.installable ?? (!installed && item.state !== "unhealthy"));
  const updatable = supported && (item.updatable ?? Boolean(installed && item.bundled && item.bundled !== item.installed && item.state !== "unhealthy"));
  const repairable = supported && (item.repairable ?? true);
  const healthy = item.healthy === true;
  const provider = item.source ?? "Workspace-provisioned";
  const platform = item.platformOs && item.platformArch ? `${item.platformOs}/${item.platformArch}` : "backend platform";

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
      className="rounded-lg border border-border bg-card p-3 text-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-2">
            <Wrench className="size-4 shrink-0 text-primary" aria-hidden="true" />
            <span className="font-semibold text-foreground">{item.name}</span>
            <span className="font-mono text-[10px] text-muted-foreground">{item.stack}</span>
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
            <div><dt className="inline text-muted-foreground">Installed: </dt><dd className="inline font-mono">{installed || "Not installed"}</dd></div>
            <div><dt className="inline text-muted-foreground">Target: </dt><dd className="inline font-mono">{target}</dd></div>
            <div><dt className="inline text-muted-foreground">Health: </dt><dd className="inline">{healthy ? "Verified" : installed ? "Not verified" : "Not installed"}</dd></div>
            <div><dt className="inline text-muted-foreground">Source: </dt><dd className="inline">{provider}</dd></div>
            <div><dt className="inline text-muted-foreground">Platform: </dt><dd className="inline font-mono">{platform}</dd></div>
            <div><dt className="inline text-muted-foreground">Tools: </dt><dd className="inline">{item.tools.join(" · ")}</dd></div>
            {item.releaseTag && (
              <div><dt className="inline text-muted-foreground">Release: </dt><dd className="inline font-mono">{item.releaseTag}</dd></div>
            )}
            <div><dt className="inline text-muted-foreground">Profiles: </dt><dd className="inline">{item.stack === "nodejs" ? (item.profiles?.length ? item.profiles.join(", ") : "core") : "n/a"}</dd></div>
          </dl>
          {(item.blockedReason || item.compatibilityNote) && (
            <p role="status" className="flex items-start gap-1.5 text-[11px] text-amber-700 dark:text-amber-400">
              <ShieldAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
              <span>{item.blockedReason ?? item.compatibilityNote}</span>
            </p>
          )}
          {item.stack === "nodejs" && (
            <fieldset className="space-y-1">
              <legend className="text-[11px] font-medium text-muted-foreground">Node.js dependency profiles</legend>
              <div className="flex flex-wrap gap-3">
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
          <Button type="button" size="xs" variant="outline" disabled={!repairable || Boolean(activeOp) || actionPending} onClick={() => run("repair")}>
            <Wrench className="size-3.5" /> Repair
          </Button>
        </div>
      </div>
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
  const [profileOverrides, setProfileOverrides] = useState<Record<string, string[]>>({});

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

  if (status === "loading" && items.length === 0) {
    return <PanelListSkeleton rows={5} label="Loading toolchains and language servers..." />;
  }

  return (
    <div className="space-y-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-muted-foreground">
          Reviewed on-demand runtimes, language servers and video dependencies. Exact versions are server-controlled.
        </p>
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

      {error && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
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

      {actionError && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
          <span>{actionError.remediation ? `${actionError.message} ${actionError.remediation}` : actionError.message}</span>
          <Button type="button" size="xs" variant="ghost" onClick={clearActionError}>
            Dismiss
          </Button>
        </div>
      )}

      {items.length === 0 && status === "ready" && !error ? (
        <div className="rounded-md border border-border bg-muted/20 p-3 text-muted-foreground">
          No toolchains are available in the reviewed catalog.
        </div>
      ) : (
        <div className="max-h-96 space-y-2 overflow-y-auto pr-1">
          {items.map((item) => {
            const requested = requestedProfiles.filter((p): p is string => (NODE_PROFILE_OPTIONS as readonly string[]).includes(p));
            const selected = item.stack === "nodejs"
              ? NODE_PROFILE_OPTIONS.filter((profile) =>
                  (item.profiles ?? []).includes(profile) ||
                  requested.includes(profile) ||
                  (profileOverrides.nodejs ?? []).includes(profile),
                )
              : [];
            return (
              <ToolchainRow
                key={item.stack}
                item={item}
                selectedProfiles={selected}
                onProfilesChange={(profiles) => setProfileOverrides((prev) => ({ ...prev, [item.stack]: profiles }))}
              />
            );
          })}
        </div>
      )}

      <DependencyActivity kind="toolchain" itemNames={itemNames} />
    </div>
  );
}
