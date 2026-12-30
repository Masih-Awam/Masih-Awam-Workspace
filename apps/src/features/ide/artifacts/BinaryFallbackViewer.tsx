import { Download, FileArchive, ShieldAlert } from "lucide-react";
import { formatBytes } from "@/features/ide/domain/ide";
import type { IdeArtifactRecord } from "@/features/ide/domain/artifacts";

export function BinaryFallbackViewer({ artifact }: { artifact: IdeArtifactRecord }) {
  return (
    <div className="space-y-3 rounded border border-border bg-muted/20 p-4 text-xs">
      <div className="flex items-start gap-2.5">
        <FileArchive className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <div className="space-y-1">
          <p className="font-medium">{artifact.filename}</p>
          <p className="text-muted-foreground">
            {artifact.mediaType} · {formatBytes(artifact.sizeBytes)} · sha256: {artifact.sha256.slice(0, 16)}…
          </p>
        </div>
      </div>

      <div className="flex items-center gap-2 rounded border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-800 dark:text-amber-300">
        <ShieldAlert className="size-3.5 shrink-0" />
        <span>
          Binary and unsupported artifact types are never executed automatically in the browser or on the host. Download to inspect locally.
        </span>
      </div>

      {artifact.downloadUrl && (
        <a
          href={artifact.downloadUrl}
          download={artifact.filename}
          className="inline-flex items-center gap-1.5 rounded border border-border bg-background px-3 py-1.5 text-xs font-medium hover:bg-accent"
        >
          <Download className="size-3.5" /> Download Artifact
        </a>
      )}
    </div>
  );
}
