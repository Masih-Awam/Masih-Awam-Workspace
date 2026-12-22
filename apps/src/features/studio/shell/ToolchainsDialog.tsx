import { useEffect, useState } from "react";
import { CheckCircle2, Download, Loader2, RefreshCw, Wrench } from "lucide-react";
import { installToolchainApi, listToolchainsApi, type ToolchainItem } from "@/adapters/codegen-api";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

const STACK_HINTS: Record<string, string> = {
  nodejs: "Node.js runtime, TypeScript, Biome, and Vitest for app builds and previews.",
  video: "Remotion, headless Chromium, and FFmpeg for HD MP4 video rendering (downloads on demand).",
};

export function ToolchainsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [items, setItems] = useState<ToolchainItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [installingStack, setInstallingStack] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    let active = true;
    listToolchainsApi()
      .then((res) => {
        if (active) setItems(res);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [open]);

  async function handleRefresh() {
    setErrorMsg(null);
    setLoading(true);
    const res = await listToolchainsApi();
    setItems(res);
    setLoading(false);
  }

  async function handleInstall(stack: string) {
    setErrorMsg(null);
    setInstallingStack(stack);
    const res = await installToolchainApi(stack);
    setInstallingStack(null);
    if (!res.ok) {
      setErrorMsg(res.message);
      return;
    }
    setItems((prev) =>
      prev.some((t) => t.stack === stack)
        ? prev.map((t) => (t.stack === stack ? res.item : t))
        : [...prev, res.item],
    );
  }

  return (
    <Dialog open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <div className="flex items-center justify-between gap-2 pr-6">
            <DialogTitle className="flex items-center gap-2 text-base">
              <Wrench className="size-4 text-primary" />
              Sandbox Tools
            </DialogTitle>
            <Button
              type="button"
              size="xs"
              variant="ghost"
              disabled={loading || installingStack !== null}
              onClick={() => void handleRefresh()}
            >
              <RefreshCw className={`size-3.5 ${loading ? "animate-spin" : ""}`} />
              Check Updates
            </Button>
          </div>
          <DialogDescription>
            Keep the sandbox lightweight — install only the toolchains this project needs on demand.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3">
          {loading && items.length === 0 ? (
            <div role="status" className="grid gap-3 py-2">
              <span className="sr-only">Loading sandbox toolchains...</span>
              <Skeleton className="h-16 w-full rounded-lg" />
              <Skeleton className="h-16 w-full rounded-lg" />
              <Skeleton className="h-16 w-full rounded-lg" />
            </div>
          ) : items.length === 0 ? (
            <div className="rounded-lg border border-border bg-muted/30 p-3 text-xs text-muted-foreground">
              No toolchains reported by the sandbox.
            </div>
          ) : (
            items.map((item) => {
              const isInstalled = Boolean(item.installed);
              const needsUpdate = isInstalled && Boolean(item.bundled) && item.installed !== item.bundled;
              const isBusy = installingStack === item.stack;
              return (
                <div
                  key={item.stack}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-muted/20 p-3"
                >
                  <div className="min-w-0 flex-1 space-y-0.5">
                    <div className="flex items-center gap-2">
                      {isInstalled ? (
                        <CheckCircle2 className="size-4 shrink-0 text-emerald-500" />
                      ) : (
                        <Wrench className="size-4 shrink-0 text-muted-foreground" />
                      )}
                      <span className="text-xs font-semibold">{item.name}</span>
                      {isInstalled ? (
                        <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-600 dark:text-emerald-400">
                          {needsUpdate ? `${item.installed} → ${item.bundled}` : `v${item.installed}`}
                        </span>
                      ) : (
                        <span className="rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
                          Not installed
                        </span>
                      )}
                    </div>
                    <p className="text-xs text-muted-foreground">
                      {STACK_HINTS[item.stack] || item.tools.join(" · ")}
                    </p>
                  </div>

                  {(!isInstalled || needsUpdate) && (
                    <Button
                      type="button"
                      size="xs"
                      variant={needsUpdate ? "outline" : "default"}
                      disabled={installingStack !== null}
                      onClick={() => void handleInstall(item.stack)}
                    >
                      {isBusy ? <Loader2 className="size-3.5 animate-spin" /> : <Download className="size-3.5" />}
                      {isBusy ? "Installing..." : needsUpdate ? "Update" : "Install"}
                    </Button>
                  )}
                </div>
              );
            })
          )}

          {errorMsg && (
            <div className="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
              {errorMsg}
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
