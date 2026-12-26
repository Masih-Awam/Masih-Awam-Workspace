import { useCallback, useEffect, useRef, useState } from "react";
import { RefreshCw, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { assetUrlsIn, snapshotOf } from "@/domain/motion-preview";

export interface MotionAssetMeta {
  url: string;
  name?: string;
  fileName?: string;
}

interface FetchedAsset {
  url: string;
  name?: string;
  fileName?: string;
  type: string;
  data: ArrayBuffer;
}

async function fetchAssets(
  urls: readonly string[],
  metaByUrl: ReadonlyMap<string, MotionAssetMeta>,
  signal?: AbortSignal,
): Promise<FetchedAsset[]> {
  const results = await Promise.all(
    urls.map(async (url): Promise<FetchedAsset | null> => {
      try {
        const response = await fetch(url, { signal });
        if (!response.ok) return null;
        const meta = metaByUrl.get(url);
        return {
          url,
          name: meta?.name,
          fileName: meta?.fileName,
          type: response.headers.get("Content-Type") ?? "",
          data: await response.arrayBuffer(),
        };
      } catch {
        return null;
      }
    }),
  );
  return results.filter((a): a is FetchedAsset => a !== null);
}

/**
 * A screen's motion, as the published app runs it: the page script with GSAP, ScrollTrigger and Three.js. It runs in a
 * sandboxed frame with an opaque origin (no cookies, no reach into the Studio), because a page script is code a person or an
 * assistant wrote. The frame gets a snapshot of what the Studio drew, plus live non-destructive DOM updates when actions run.
 */
export function MotionFrame({
  doc,
  script,
  assetsMeta,
  onClose,
  onAction,
  frameless = false,
}: {
  doc: Document;
  script: string;
  assetsMeta?: readonly MotionAssetMeta[];
  onClose: () => void;
  onAction?: (actionId: string) => void;
  frameless?: boolean;
}) {
  const frameRef = useRef<HTMLIFrameElement | null>(null);
  const [round, setRound] = useState(0);
  const [loading, setLoading] = useState(true);

  const send = useCallback(async () => {
    const frame = frameRef.current?.contentWindow;
    if (!frame) return;
    const snapshot = snapshotOf(doc, script);
    const metaByUrl = new Map<string, MotionAssetMeta>();
    const urlSet = new Set(assetUrlsIn(snapshot.head, snapshot.body, snapshot.script));
    for (const meta of assetsMeta ?? []) {
      if (!meta.url) continue;
      metaByUrl.set(meta.url, meta);
      if (
        (meta.fileName && snapshot.script.includes(meta.fileName)) ||
        (meta.name && snapshot.script.includes(meta.name))
      ) {
        urlSet.add(meta.url);
      }
    }
    const assets = await fetchAssets([...urlSet], metaByUrl);
    frame.postMessage({ type: "ma-motion", ...snapshot, assets }, "*", assets.map((asset) => asset.data));
    setLoading(false);
  }, [assetsMeta, doc, script]);

  useEffect(() => {
    if (loading) return;
    let raf = 0;
    const observer = new MutationObserver(() => {
      if (raf) cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => {
        const frame = frameRef.current?.contentWindow;
        if (!frame) return;
        const { body } = snapshotOf(doc, "");
        frame.postMessage({ type: "ma-dom-sync", body }, "*");
      });
    });
    observer.observe(doc.body, { childList: true, subtree: true, characterData: true, attributes: true });
    return () => {
      if (raf) cancelAnimationFrame(raf);
      observer.disconnect();
    };
  }, [doc, loading]);

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      if (event.source !== frameRef.current?.contentWindow) return;
      const data = event.data as { type?: string; actionId?: string } | null;
      if (data?.type === "ma-motion-ready") void send();
      else if (data?.type === "ma-action" && typeof data.actionId === "string") onAction?.(data.actionId);
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [onAction, send]);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {!frameless && (
        <div className="flex items-center justify-between gap-2 border-b bg-background px-3 py-1.5 text-xs text-muted-foreground">
          <span>Motion &amp; 3D preview active (live Three.js &amp; GSAP). Switch to static Preview for full data flows.</span>
          <span className="flex items-center gap-1">
            <Button type="button" size="sm" variant="ghost" onClick={() => { setLoading(true); setRound((n) => n + 1); }} aria-label="Reload the motion preview">
              <RefreshCw className="size-3.5" /> Reload
            </Button>
            <Button type="button" size="sm" variant="ghost" onClick={onClose} aria-label="Close the motion preview">
              <X className="size-3.5" /> Static Preview
            </Button>
          </span>
        </div>
      )}
      <iframe
        key={round}
        ref={frameRef}
        title="Motion preview"
        src="/api/v1/preview/motion"
        sandbox="allow-scripts"
        className="min-h-0 w-full flex-1 border-0 bg-background"
        aria-busy={loading}
      />
    </div>
  );
}
