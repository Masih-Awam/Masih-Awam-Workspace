import { useState } from "react";
import { GitBranch } from "lucide-react";
import { Button } from "@/components/ui/button";
import { GitHubSourceControlDialog } from "./GitHubSourceControlDialog";

interface Props {
  projectId: string;
  dirtyLocal: boolean;
  onSynced?: () => void;
}

export function GitHubToolbarButton({ projectId, dirtyLocal, onSynced }: Props) {
  const [open, setOpen] = useState(false);

  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => setOpen(true)}
        className="h-7 gap-1 px-2 text-xs"
        title="GitHub Source Control"
        data-testid="github-source-control-trigger"
      >
        <GitBranch className="size-3.5" />
        <span className="hidden sm:inline">GitHub</span>
      </Button>
      {open && (
        <GitHubSourceControlDialog
          open={open}
          projectId={projectId}
          dirtyLocal={dirtyLocal}
          onClose={() => setOpen(false)}
          onSynced={onSynced}
        />
      )}
    </>
  );
}
