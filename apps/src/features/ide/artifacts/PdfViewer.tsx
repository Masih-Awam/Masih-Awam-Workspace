import { useEffect, useState } from "react";
import { Download, ExternalLink, FileText } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import type { IdeArtifactRecord } from "@/domain/artifacts";

export function PdfViewer({ artifact }: { artifact: IdeArtifactRecord }) {
  const [loading, setLoading] = useState(true);
  const [loadErr, setLoadErr] = useState(false);

  useEffect(() => {
    setLoading(true);
    setLoadErr(false);
  }, [artifact.id]);

  if (!artifact.contentUrl) {
    return <p className="text-xs text-muted-foreground">PDF content URL is unavailable.</p>;
  }

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-card/60 px-2.5 py-1.5 text-xs">
        <span className="flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
          <FileText className="size-3.5" />
          application/pdf
          {typeof artifact.metadata.pageCount === "number" && artifact.metadata.pageCount > 0
            ? ` · ${artifact.metadata.pageCount} page${artifact.metadata.pageCount === 1 ? "" : "s"}`
            : ""}
        </span>
        <div className="flex items-center gap-1.5">
          <a
            href={artifact.contentUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded border border-border px-2 py-1 text-[11px] hover:bg-accent"
          >
            <ExternalLink className="size-3" /> Open
          </a>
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
          Failed to render PDF inline. Use Open or Download above.
        </div>
      ) : (
        <div className="relative h-96 w-full">
          {loading && <Skeleton className="absolute inset-0 rounded border border-border" aria-label="Loading PDF preview" />}
          <iframe
            title={`PDF preview for ${artifact.filename}`}
            src={artifact.contentUrl}
            loading="lazy"
            className="h-96 w-full rounded border border-border bg-background"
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
