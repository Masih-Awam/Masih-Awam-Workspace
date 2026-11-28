import { Copy } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Dialog, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";

/** The JSON of a structure, read only. */
export function StructureJsonDialog({ name, json, onClose }: { name: string; json: string; onClose: () => void }) {
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-lg">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>{name}</DialogTitle>
          <DialogDescription>Example JSON with a placeholder for each field.</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <pre aria-label="JSON" className="rounded-md border bg-muted/40 p-3 text-xs break-words whitespace-pre-wrap">{json}</pre>
        </DialogBody>
        <div className="flex justify-end border-t px-6 py-3">
          <Button variant="outline" size="sm" onClick={() => void navigator.clipboard?.writeText(json)}>
            <Copy className="size-4" /> Copy
          </Button>
        </div>
      </ScrollableDialogContent>
    </Dialog>
  );
}
