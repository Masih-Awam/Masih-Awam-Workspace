import { useCallback, useEffect, useRef, useState } from "react";
import { CheckCircle2, Download, Loader2, RefreshCw, Wrench } from "lucide-react";
import { fetchToolchainsApi, installToolchainApi, type ToolchainItem } from "@/adapters/codegen-api";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

export function WorkspaceToolchainsTab({ onChanged }: { onChanged?: () => void }) {
  const [items, setItems] = useState<ToolchainItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [installing, setInstalling] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const genRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);

  const load = useCallback(async (isRefresh = false) => {
    const gen = ++genRef.current;
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    if (isRefresh) {
      setRefreshing(true);
    } else {
      setLoading(true);
    }
    setError(null);
    const res = await fetchToolchainsApi(ac.signal);
    if (ac.signal.aborted || gen !== genRef.current) return;
    setLoading(false);
    setRefreshing(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    setItems(res.items);
  }, []);

  const cancelLoad = useCallback(() => {
    genRef.current++;
    abortRef.current?.abort();
    abortRef.current = null;
  }, []);

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void load(false);
    });
    return () => {
      cancelled = true;
      cancelLoad();
    };
  }, [load, cancelLoad]);

  const handleInstall = async (stack: string) => {
    setInstalling(stack);
    setError(null);
    const res = await installToolchainApi(stack);
    setInstalling(null);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    setItems((prev) => prev.map((it) => (it.stack === stack ? res.item : it)));
    onChanged?.();
  };

  if (loading && items.length === 0) {
    return <PanelListSkeleton rows={4} label="Loading toolchains and language servers..." />;
  }

  return (
    <div className="space-y-3 text-xs">
      <div className="flex items-center justify-between gap-2">
        <p className="text-muted-foreground">
          On-demand runtimes &amp; language servers.
        </p>
        <Button type="button" size="xs" variant="ghost" onClick={() => void load(true)} disabled={refreshing || installing !== null}>
          <RefreshCw className={`size-3.5 ${refreshing ? "animate-spin" : ""}`} /> Refresh
        </Button>
      </div>

      {error && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
          <span>{error}</span>
          <Button type="button" size="xs" variant="ghost" onClick={() => void load(items.length > 0)}>
            Retry
          </Button>
        </div>
      )}

      {items.length === 0 && !error ? (
        <div className="rounded-lg border border-border bg-muted/20 p-4 text-center text-muted-foreground">
          No toolchains available.
        </div>
      ) : (
        <div className="max-h-72 space-y-2 overflow-y-auto pr-1">
          {items.map((item) => {
            const isInstalled = Boolean(item.installed);
            const needsUpdate = isInstalled && Boolean(item.bundled) && item.bundled !== "latest" && item.installed !== item.bundled;
            const busy = installing === item.stack;
            return (
              <div key={item.stack} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-card p-3">
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    {isInstalled ? (
                      <CheckCircle2 className="size-4 shrink-0 text-emerald-500" />
                    ) : (
                      <Wrench className="size-4 shrink-0 text-muted-foreground" />
                    )}
                    <span className="font-medium text-foreground">{item.name}</span>
                    <Badge variant={isInstalled ? "secondary" : "outline"} className="text-[10px]">
                      {isInstalled ? (needsUpdate ? `${item.installed} → ${item.bundled}` : item.installed) : "Not installed"}
                    </Badge>
                  </div>
                  <p className="font-mono text-[11px] text-muted-foreground">{item.tools.join(" · ")}</p>
                  {item.supported === false && item.compatibilityNote && (
                    <p className="text-[11px] text-amber-600 dark:text-amber-400">{item.compatibilityNote}</p>
                  )}
                </div>

                {(!isInstalled || needsUpdate) && (
                  <Button
                    type="button"
                    size="xs"
                    variant={needsUpdate ? "outline" : "default"}
                    disabled={installing !== null || item.supported === false}
                    onClick={() => void handleInstall(item.stack)}
                  >
                    {busy ? <Loader2 className="size-3.5 animate-spin" /> : <Download className="size-3.5" />}
                    {busy ? "Installing..." : needsUpdate ? "Update" : "Install"}
                  </Button>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
