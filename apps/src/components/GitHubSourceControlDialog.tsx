import { GitBranch } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { GitHubSourceControlPanel } from "./GitHubSourceControlPanel";

interface Props {
  open: boolean;
  projectId: string;
  dirtyLocal: boolean;
  onClose: () => void;
  onSynced?: () => void;
}

export function GitHubSourceControlDialog({ open, projectId, dirtyLocal, onClose, onSynced }: Props) {
  return (
    <Dialog open={open} onOpenChange={(isOpen) => { if (!isOpen) onClose(); }}>
      <DialogContent className="fixed inset-y-0 right-0 left-auto top-0 flex h-full w-full max-w-md translate-x-0 translate-y-0 flex-col gap-3 overflow-y-auto rounded-none border-y-0 border-r-0 border-l p-4 sm:max-w-md">
        <DialogHeader className="text-left">
          <DialogTitle className="flex items-center gap-2 text-base">
            <GitBranch className="size-4 text-primary" />
            GitHub Source Control
          </DialogTitle>
          <DialogDescription>
            Sync committed Workspace revisions with your authorized GitHub repository.
          </DialogDescription>
        </DialogHeader>
        <GitHubSourceControlPanel projectId={projectId} dirtyLocal={dirtyLocal} onSynced={onSynced} />
      </DialogContent>
    </Dialog>
  );
}
