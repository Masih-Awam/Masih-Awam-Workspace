import { Badge } from "@/components/ui/badge";
import type { GitHubLocalCommitSummary } from "@/domain/github";

export function GitHubPendingCommitsSection({ pendingCommits }: { pendingCommits: GitHubLocalCommitSummary[] }) {
  if (pendingCommits.length === 0) return null;
  return (
    <div className="space-y-1 rounded-md border border-border bg-muted/20 p-2">
      <div className="flex items-center justify-between text-[11px] font-medium">
        <span>Pending Local Commits</span>
        <Badge variant="secondary" className="h-4 px-1.5 text-[10px]">
          {pendingCommits.length}
        </Badge>
      </div>
      <div className="max-h-24 space-y-1 overflow-y-auto">
        {pendingCommits.map((pc) => (
          <div key={pc.id} className="flex items-center justify-between gap-2 text-[11px]">
            <span className="truncate text-foreground">{pc.message.split("\n")[0]}</span>
            <span className="shrink-0 font-mono text-[10px] text-muted-foreground">{pc.id.slice(0, 12)}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
