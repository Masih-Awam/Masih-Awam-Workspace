import { Dialog, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { AddItemDrawer } from "./designer/AddItemDrawer";

/** Opens from an add-block point on the canvas, and puts what is picked at exactly that point. */
export function BlockInserter({
  open,
  project,
  owner,
  onOpenChange,
  onInsertBlock,
  onInsertComponent,
  onInsertPattern,
}: {
  open: boolean;
  project: Project;
  owner: UiElement;
  onOpenChange: (open: boolean) => void;
  onInsertBlock: (blockId: string) => void;
  onInsertComponent: (componentId: string) => void;
  onInsertPattern?: (patternId: string) => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <ScrollableDialogContent className="sm:max-w-sm">
        <DialogHeader className="border-b px-6 py-4">
          <DialogTitle>Add block</DialogTitle>
          <DialogDescription>Pick a UI Component or a reusable Block to put here.</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <AddItemDrawer
            project={project}
            owner={owner}
            hideHeader
            onInsertBlock={onInsertBlock}
            onInsertComponent={onInsertComponent}
            onInsertPattern={onInsertPattern}
            onInserted={() => onOpenChange(false)}
          />
        </DialogBody>
      </ScrollableDialogContent>
    </Dialog>
  );
}
