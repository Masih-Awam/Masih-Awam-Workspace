import { lazy, Suspense, useState } from "react";
import { ChevronDown, ChevronRight, GitGraph } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import type { GitHubBranch } from "@/domain/github";

const GitHubGraphBody = lazy(() =>
  import("./GitHubGraphBody").then((m) => ({ default: m.GitHubGraphBody })),
);

interface Props {
  projectId: string;
  currentBranch: string;
  branches: GitHubBranch[];
  refreshKey: string;
}

export function GitHubGraphSection({
  projectId,
  currentBranch,
  branches,
  refreshKey,
}: Props) {
  const [expanded, setExpanded] = useState(false);

  return (
    <div className="space-y-1.5 border-t border-border/60 pt-2">
      <button
        type="button"
        aria-expanded={expanded}
        onClick={() => setExpanded((v) => !v)}
        className="flex w-full items-center gap-1 px-0.5 text-left text-[11px] font-semibold uppercase tracking-wide text-muted-foreground hover:text-foreground"
      >
        {expanded ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
        <GitGraph className="size-3" />
        Source Control Graph
      </button>

      {expanded && (
        <Suspense fallback={<PanelListSkeleton rows={3} label="Loading commit graph..." />}>
          <GitHubGraphBody
            projectId={projectId}
            currentBranch={currentBranch}
            branches={branches}
            refreshKey={refreshKey}
          />
        </Suspense>
      )}
    </div>
  );
}
