import { useState } from "react";
import { ChevronRight, Link2, Plus } from "lucide-react";
import { NoticeDialog } from "@/components/notice-dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger } from "@/components/ui/context-menu";
import { Dialog, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { Project } from "@/domain/project";
import { importedServices, type SharedService } from "@/domain/service-imports";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { ImportServicesDialog } from "./ImportServicesDialog";

/** The operations of an imported service. It belongs to another project, so it is read only here. */
function OperationsDialog({ shared, onClose }: { shared: SharedService; onClose: () => void }) {
  const { service, source } = shared;
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-md">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>{service.name}</DialogTitle>
          <DialogDescription>Imported from {source.name}. Change its operations in that project.</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <ul className="grid text-sm">
            {service.operations.map((operation) => (
              <li key={operation.id} className="flex justify-between gap-4 border-b py-1.5">
                <span>{operation.name}</span>
                <span className="font-mono text-xs text-muted-foreground">{service.protocol === "rest" || service.protocol === "httpStream" ? `${operation.httpMethod} ` : ""}{operation.route}</span>
              </li>
            ))}
          </ul>
        </DialogBody>
      </ScrollableDialogContent>
    </Dialog>
  );
}

/** Exposed Services of other projects that this project's Client Actions call. */
export function ImportedServicesFolder({ project }: { project: Project }) {
  const projects = useProjectsStore((state) => state.projects);
  const removeServiceImport = useProjectsStore((state) => state.removeServiceImport);
  const [expanded, setExpanded] = useState(false);
  const [importing, setImporting] = useState(false);
  const [viewing, setViewing] = useState<SharedService | null>(null);
  const [blocked, setBlocked] = useState<{ shared: SharedService; uses: string[] } | null>(null);
  const services = importedServices(project, projects);

  return (
    <li>
      <div className="flex items-center">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          className="flex min-w-0 flex-1 items-center gap-1 rounded px-2 py-1 text-sm font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
        >
          <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", expanded && "rotate-90")} />
          <span className="min-w-0 break-words">Imported Services</span>
        </button>
        <Button variant="ghost" size="icon-xs" aria-label="Import services" onClick={() => setImporting(true)}>
          <Plus className="size-4" />
        </Button>
      </div>

      {expanded && (
        <ul className="ml-3 border-l pl-1">
          {services.length === 0 && <li className="px-2 py-1 text-xs text-muted-foreground">Use + to import services.</li>}
          {services.map((shared) => (
            <li key={`${shared.ref.projectId}:${shared.ref.serviceId}`}>
              <ContextMenu>
                <ContextMenuTrigger asChild>
                  <button
                    type="button"
                    onClick={() => setViewing(shared)}
                    className="flex min-w-0 flex-1 items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                  >
                    <Link2 className="size-3.5 shrink-0 text-muted-foreground" />
                    <span className="min-w-0 break-words">{shared.service.name}</span>
                    <span className="ml-auto min-w-0 text-right text-xs break-words text-muted-foreground">{shared.source.name}</span>
                  </button>
                </ContextMenuTrigger>
                <ContextMenuContent>
                  <ContextMenuItem onSelect={() => setViewing(shared)}>View operations</ContextMenuItem>
                  <ContextMenuItem
                    variant="destructive"
                    onSelect={() => {
                      const uses = removeServiceImport(project.id, shared.ref);
                      if (uses.length > 0) setBlocked({ shared, uses });
                    }}
                  >
                    Remove import
                  </ContextMenuItem>
                </ContextMenuContent>
              </ContextMenu>
            </li>
          ))}
        </ul>
      )}

      {importing && <ImportServicesDialog project={project} onClose={() => setImporting(false)} />}
      {viewing && <OperationsDialog shared={viewing} onClose={() => setViewing(null)} />}
      {blocked && (
        <NoticeDialog title={`Cannot remove ${blocked.shared.service.name}`} description="This project still calls the service. Remove these first:" items={blocked.uses} onClose={() => setBlocked(null)} />
      )}
    </li>
  );
}
