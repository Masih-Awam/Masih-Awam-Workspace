import { Check, Hammer, Loader2, OctagonX, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { buildProgressLine } from "@/domain/plan-build";
import type { DocumentSummary } from "@/domain/documents";
import { useAssistantStore } from "@/store/assistant-store";

/**
 * Under a plan: the button that approves it, and, once the build has started, where it stands. Approving builds every screen
 * in the plan's order, checking each before the next; the plan itself stays in the person's library.
 */
export function PlanBuildPanel({ doc }: { doc: DocumentSummary }) {
  const build = useAssistantStore((s) => (s.planBuild?.documentId === doc.id ? s.planBuild : null));
  const busy = useAssistantStore((s) => s.sending || s.planBuild?.status === "building");
  const project = useAssistantStore((s) => s.project);
  const buildPlan = useAssistantStore((s) => s.buildPlan);
  const stop = useAssistantStore((s) => s.stop);
  const status = build?.status;

  return (
    <div className="mt-2 flex flex-col gap-1.5 border-t pt-2" data-testid="plan-build">
      {build && (
        <p
          className="flex items-start gap-1.5 text-xs"
          role="status"
          aria-live="polite"
          data-testid="plan-build-status"
        >
          {status === "building" ? (
            <Loader2 className="mt-0.5 size-3.5 shrink-0 animate-spin text-muted-foreground" />
          ) : status === "done" ? (
            <Check className="mt-0.5 size-3.5 shrink-0 text-emerald-600" />
          ) : (
            <OctagonX className="mt-0.5 size-3.5 shrink-0 text-destructive" />
          )}
          <span className="min-w-0 break-words">{buildProgressLine(build)}</span>
        </p>
      )}
      {build && build.built.length > 0 && status !== "done" && (
        <p className="text-[11px] text-muted-foreground">Built: {build.built.join(", ")}</p>
      )}
      <div className="flex flex-wrap gap-1.5">
        {status === "building" ? (
          <Button type="button" size="sm" variant="outline" className="h-7 px-2 text-xs" onClick={stop}>
            <Square className="size-3" /> Stop
          </Button>
        ) : status === "done" ? null : (
          <Button
            type="button"
            size="sm"
            className="h-7 px-2 text-xs"
            disabled={busy || !project}
            title={project ? undefined : "Select the project to build in first."}
            onClick={() => void buildPlan(doc.id)}
          >
            <Hammer className="size-3" />
            {status === "failed" || status === "stopped" ? "Continue building" : "Approve and build"}
          </Button>
        )}
      </div>
    </div>
  );
}
