import { useCallback, useEffect, useRef, useState } from "react";
import { RefreshCw, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { assetUrlsIn, snapshotOf } from "@/domain/motion-preview";

interface FetchedAsset {
  url: string;
  type: string;
  data: ArrayBuffer;
}

async function fetchAssets(urls: readonly string[]): Promise<FetchedAsset[]> {
  const out: FetchedAsset[] = [];
  for (const url of urls) {
    try {
      const response = await fetch(url);
      if (!response.ok) continue;
      out.push({ url, type: response.headers.get("Content-Type") ?? "", data: await response.arrayBuffer() });
    } catch {
      // An asset that cannot be read stays a broken link in the preview, as it would in the app.
    }
  }
  return out;
}

/**
 * A screen's motion, as the published app runs it: the page script with GSAP, ScrollTrigger and Three.js. It runs in a
 * sandboxed frame with an opaque origin (no cookies, no reach into the Studio), because a page script is code a person or an
 * assistant wrote. The frame gets a snapshot of what the Studio drew, so it is for watching, not for editing or clicking.
 */
export function MotionFrame({ doc, script, onClose }: { doc: Document; script: string; onClose: () => void }) {
  const frameRef = useRef<HTMLIFrameElement | null>(null);
  const [round, setRound] = useState(0);
  const [loading, setLoading] = useState(true);

  const send = useCallback(async () => {
    const frame = frameRef.current?.contentWindow;
    if (!frame) return;
    const snapshot = snapshotOf(doc, script);
    const assets = await fetchAssets(assetUrlsIn(snapshot.head, snapshot.body, snapshot.script));
    frame.postMessage({ type: "ma-motion", ...snapshot, assets }, "*", assets.map((asset) => asset.data));
    setLoading(false);
  }, [doc, script]);

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      if (event.source !== frameRef.current?.contentWindow) return;
      if ((event.data as { type?: string } | null)?.type === "ma-motion-ready") void send();
    };
    window.addEventListener("message", onMessage);
    return () => window.removeEventListener("message", onMessage);
  }, [send]);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center justify-between gap-2 border-b bg-background px-3 py-1.5 text-xs text-muted-foreground">
        <span>Motion preview: a snapshot of this screen with its page script. Clicks are off here; use Preview for those.</span>
        <span className="flex items-center gap-1">
          <Button type="button" size="sm" variant="ghost" onClick={() => { setLoading(true); setRound((n) => n + 1); }} aria-label="Reload the motion preview">
            <RefreshCw className="size-3.5" /> Reload
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={onClose} aria-label="Close the motion preview">
            <X className="size-3.5" /> Close
          </Button>
        </span>
      </div>
      <iframe
        key={round}
        ref={frameRef}
        title="Motion preview"
        src="/api/v1/preview/motion"
        sandbox="allow-scripts"
        className="min-h-0 w-full flex-1 border-0 bg-white"
        aria-busy={loading}
      />
    </div>
  );
}
