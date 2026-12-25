import { useCallback, useEffect, useState } from "react";
import { CheckCircle2, Download, Loader2, RefreshCw, Wrench } from "lucide-react";
import { fetchToolchainsApi, installToolchainApi, type ToolchainItem } from "@/adapters/codegen-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

export function WorkspaceToolchainsTab({ onChanged }: { onChanged?: () => void }) {
  const [items, setItems] = useState<ToolchainItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [installing, setInstalling] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    const res = await fetchToolchainsApi();
    setLoading(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    setItems(res.items);
  }, []);

  useEffect(() => {
    let cancelled = false;
    void fetchToolchainsApi().then((res) => {
      if (cancelled) return;
      setLoading(false);
      if (!res.ok) {
        setError(res.message);
        return;
      }
      setItems(res.items);
    });
    return () => {
      cancelled = true;
    };
  }, []);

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

  if (loading) {
    return (
      <div className="flex items-center gap-2 rounded-lg border border-border bg-muted/20 p-4 text-xs text-muted-foreground">
        <Loader2 className="size-4 animate-spin" /> Loading toolchains &amp; language servers...
      </div>
    );
  }

  return (
    <div className="space-y-3 text-xs">
      <div className="flex items-center justify-between gap-2">
        <p className="text-muted-foreground">
          On-demand runtimes &amp; language servers.
        </p>
        <Button type="button" size="xs" variant="ghost" onClick={() => void load()} disabled={installing !== null}>
          <RefreshCw className="size-3.5" /> Refresh
        </Button>
      </div>

      {error && (
        <div role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-destructive">
          {error}
        </div>
      )}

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
    </div>
  );
}
