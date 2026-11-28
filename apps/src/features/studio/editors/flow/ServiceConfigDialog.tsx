import { Button } from "@/components/ui/button";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import type { ExternalServiceElement } from "@/domain/model";
import { protocolOf } from "@/domain/services";
import type { Project } from "@/domain/project";
import { ServiceEditor } from "../ServiceEditor";

/** The settings of an External Service's protocol node: address, security and operations. They save as they change. */
export function ServiceConfigDialog({ project, service, onClose }: { project: Project; service: ExternalServiceElement; onClose: () => void }) {
  const label = protocolOf(service.protocol).label;
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-3xl">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>
            {service.name} · {label}
          </DialogTitle>
          <DialogDescription>Where this service is, how to reach it safely, and what it can be asked to do.</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <ServiceEditor project={project} element={service} embedded />
        </DialogBody>
        <DialogFooter className="border-t px-6 py-4">
          <Button onClick={onClose}>Done</Button>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
