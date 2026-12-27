import { useEffect, useState } from "react";
import { Download, ZoomIn, ZoomOut } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { IdeArtifactRecord } from "@/domain/artifacts";

export function ImageSvgViewer({ artifact }: { artifact: IdeArtifactRecord }) {
  const [zoom, setZoom] = useState(1);
  const [loading, setLoading] = useState(true);
  const [loadErr, setLoadErr] = useState(false);

  useEffect(() => {
    setZoom(1);
    setLoading(true);
    setLoadErr(false);
  }, [artifact.id]);

  if (!artifact.contentUrl) {
    return <p className="text-xs text-muted-foreground">Image content URL is unavailable.</p>;
  }

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-card/60 px-2.5 py-1.5 text-xs">
        <span className="font-mono text-[11px] text-muted-foreground">
          {artifact.mediaType}
          {artifact.metadata.width && artifact.metadata.height
            ? ` · ${artifact.metadata.width}×${artifact.metadata.height}`
            : ""}
          {` · ${Math.round(zoom * 100)}%`}
        </span>
        <div className="flex items-center gap-1">
          <Button
            type="button"
            size="xs"
            variant="ghost"
            aria-label="Zoom out"
            onClick={() => setZoom((z) => Math.max(0.25, Number((z - 0.25).toFixed(2))))}
          >
            <ZoomOut className="size-3.5" />
          </Button>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            aria-label="Zoom in"
            onClick={() => setZoom((z) => Math.min(4, Number((z + 0.25).toFixed(2))))}
          >
            <ZoomIn className="size-3.5" />
          </Button>
          <Button type="button" size="xs" variant="ghost" onClick={() => setZoom(1)}>
            Reset
          </Button>
          {artifact.downloadUrl && (
            <a
              href={artifact.downloadUrl}
              download={artifact.filename}
              className="inline-flex items-center gap-1 rounded border border-border px-2 py-1 text-[11px] hover:bg-accent"
            >
              <Download className="size-3" /> Download
            </a>
          )}
        </div>
      </div>

      {loadErr ? (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 p-3 text-xs text-destructive">
          Failed to render {artifact.mediaType} preview. Download the artifact to inspect it directly.
        </div>
      ) : (
        <div className="relative flex max-h-96 min-h-48 items-center justify-center overflow-auto rounded border border-border bg-muted/20 p-4">
          {loading && <Skeleton className="absolute inset-4 rounded" aria-label="Loading image preview" />}
          <img
            src={artifact.contentUrl}
            alt={artifact.label || artifact.filename}
            loading="lazy"
            decoding="async"
            style={{ transform: `scale(${zoom})`, transformOrigin: "center" }}
            className="max-h-80 max-w-full rounded object-contain transition-transform"
            onLoad={() => setLoading(false)}
            onError={() => {
              setLoading(false);
              setLoadErr(true);
            }}
          />
        </div>
      )}
    </div>
  );
}
