import { useState } from "react";
import { GitBranch } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { GitHubSourceControlDialog } from "./GitHubSourceControlDialog";

interface Props {
  projectId: string;
  dirtyLocal: boolean;
  onSynced?: () => void;
  onToggleSidebar?: () => void;
  active?: boolean;
  changeCount?: number;
  branchName?: string;
}

export function GitHubToolbarButton({
  projectId,
  dirtyLocal,
  onSynced,
  onToggleSidebar,
  active,
  changeCount = 0,
  branchName,
}: Props) {
  const [open, setOpen] = useState(false);

  const handleClick = () => {
    if (onToggleSidebar) {
      onToggleSidebar();
      return;
    }
    setOpen(true);
  };

  return (
    <>
      <Button
        type="button"
        variant={active ? "secondary" : "outline"}
        size="sm"
        onClick={handleClick}
        className="h-7 gap-1 px-2 text-xs"
        title="GitHub Source Control (Ctrl+Shift+G)"
        data-testid="github-source-control-trigger"
      >
        <GitBranch className="size-3.5" />
        <span className="hidden sm:inline">{branchName || "GitHub"}</span>
        {changeCount > 0 && (
          <Badge variant="secondary" className="h-4 px-1 text-[10px]">
            {changeCount}
          </Badge>
        )}
      </Button>
      {!onToggleSidebar && open && (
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
