import { useState } from "react";
import { Check, CircleAlert, ExternalLink, Loader2, X } from "lucide-react";
import { viewAppApi } from "@/adapters/runtime-api";
import { GitHubToolbarButton } from "@/components/GitHubToolbarButton";
import { Button } from "@/components/ui/button";
import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import { useProjectsStore } from "@/shared/state/projects-store";

/**
 * Shared 1-Click Publish / Open App action pill + error toast used across Frontend
 * Interface, Logic, and Data studio top bars.
 */
export function StudioPublishChip({
  project,
  publishState,
  onPublish,
}: {
  project: Project;
  publishState: PublishButtonState;
  onPublish: () => void;
}) {
  const [viewError, setViewError] = useState<{ message: string; url?: string } | null>(null);
  const isReactApp = project.kind === "frontend" && project.stackId === "react";

  const handleViewApp = async () => {
    setViewError(null);
    const res = await viewAppApi(project.id);
    if (!res.ok) setViewError({ message: res.message, url: res.url });
  };

  return (
    <>
      {publishState.status === "checking" ? (
        <Button size="xs" variant="outline" disabled className="h-7 rounded-full px-3 font-medium">
          <Loader2 className="size-3 animate-spin" />
          <span>Checking…</span>
        </Button>
      ) : publishState.status === "publishing" ? (
        <Button size="xs" disabled className="h-7 rounded-full bg-ring px-3 font-medium text-primary-foreground">
          <Loader2 className="size-3 animate-spin" />
          <span>Publishing…</span>
        </Button>
      ) : publishState.status === "up_to_date" && isReactApp ? (
        <Button
          size="xs"
          onClick={() => void handleViewApp()}
          className="h-7 rounded-full bg-ring px-3 font-medium text-primary-foreground hover:bg-ring/90"
        >
          <ExternalLink className="size-3" />
          <span>Open app</span>
        </Button>
      ) : publishState.status === "up_to_date" ? (
        <Button size="xs" variant="outline" disabled className="h-7 rounded-full px-3 font-medium">
          <Check className="size-3 text-success" />
          <span>Published</span>
        </Button>
      ) : publishState.status === "errors" ? (
        <Button
          size="xs"
          onClick={onPublish}
          title={`${publishState.errorCount} error(s)${publishState.warningCount ? `, ${publishState.warningCount} warning(s)` : ""} in TrueChange`}
          className="h-7 rounded-full bg-destructive-solid px-3 font-medium text-destructive-solid-foreground hover:bg-destructive-solid-hover"
        >
          <CircleAlert className="size-3" />
          <span>Publish ({publishState.errorCount + (publishState.warningCount ?? 0)})</span>
        </Button>
      ) : publishState.status === "changes" && (publishState.warningCount ?? 0) > 0 ? (
        <Button
          size="xs"
          onClick={onPublish}
          title={`${publishState.warningCount} warning(s) in TrueChange`}
          className="h-7 rounded-full bg-amber-500 px-3 font-medium text-black hover:bg-amber-500/90"
        >
          <CircleAlert className="size-3" />
          <span>Publish ({publishState.warningCount})</span>
        </Button>
      ) : (
        <Button
          size="xs"
          onClick={onPublish}
          className="h-7 rounded-full bg-ring px-3 font-medium text-primary-foreground hover:bg-ring/90"
        >
          <span>1-Click Publish</span>
        </Button>
      )}

      <GitHubToolbarButton projectId={project.id} dirtyLocal={false} onSynced={() => void useProjectsStore.getState().load()} />

      {viewError && (
        <div
          role="alert"
          className="fixed top-12 right-3 z-50 flex max-w-sm items-center gap-2 rounded-md border border-destructive/40 bg-card px-3 py-2 text-xs text-destructive shadow-md"
        >
          <CircleAlert className="size-3.5 shrink-0" />
          <span className="flex-1">{viewError.message}</span>
          {viewError.url && (
            <a
              href={viewError.url}
              target="_blank"
              rel="noopener noreferrer"
              onClick={() => setViewError(null)}
              className="font-medium underline"
            >
              Open app
            </a>
          )}
          <button type="button" aria-label="Dismiss error" onClick={() => setViewError(null)} className="rounded p-0.5 hover:bg-muted">
            <X className="size-3" />
          </button>
        </div>
      )}
    </>
  );
}
