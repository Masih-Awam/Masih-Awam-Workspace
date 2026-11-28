import { Input } from "@/components/ui/input";
import { ELEMENT_LABELS } from "@/domain/model";
import { kindLabel, type Project } from "@/domain/project";
import { frameworkLabel, stackLabel } from "@/domain/stacks";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { connectionSummary } from "@/domain/database";
import { DatabaseDialog } from "./DatabaseDialog";
import { NodeProperties } from "./NodeProperties";

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
      <span className="text-muted-foreground">{label}</span>
      {children}
    </div>
  );
}

function ReadOnly({ children, mono }: { children: React.ReactNode; mono?: boolean }) {
  return <span className={mono ? "truncate font-mono text-xs" : "truncate"}>{children}</span>;
}

export function PropertiesPanel({ project, onCollapse }: { project: Project; onCollapse: () => void }) {
  const selectedId = useStudioStore((state) => state.selectedId);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const renameProject = useProjectsStore((state) => state.renameProject);
  const setDatabase = useProjectsStore((state) => state.setDatabase);
  const [editingDatabase, setEditingDatabase] = useState(false);
  const activeId = useStudioStore((state) => state.activeId);
  const selectedNodeId = useStudioStore((state) => state.selectedNodeId);
  const element = project.elements.find((entry) => entry.id === selectedId) ?? null;
  const activeElement = project.elements.find((entry) => entry.id === activeId);
  const node =
    activeElement?.kind === "serverAction" && selectedNodeId
      ? activeElement.nodes.find((entry) => entry.id === selectedNodeId)
      : undefined;

  return (
    <section aria-label="Properties" className="flex h-full min-h-0 flex-col">
      <div className="flex items-center border-b py-1 pr-1 pl-3">
        <h2 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Properties</h2>
        <Button variant="ghost" size="icon-xs" className="ml-auto" aria-label="Hide Properties" onClick={onCollapse}>
          <ChevronDown className="size-4" />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-x-hidden overflow-y-auto">
        {activeElement?.kind === "serverAction" && node ? (
          <NodeProperties project={project} action={activeElement} node={node} />
        ) : element ? (
          <>
            <Row label="Name">
              <Input
                aria-label="Name"
                className="h-7"
                value={element.name}
                onChange={(e) => renameElement(project.id, element.id, e.target.value)}
              />
            </Row>
            <Row label="Type">
              <ReadOnly>{ELEMENT_LABELS[element.kind]}</ReadOnly>
            </Row>
            {element.kind === "entity" && (
              <Row label="Is Static">
                <ReadOnly>{element.isStatic ? "Yes" : "No"}</ReadOnly>
              </Row>
            )}
            <Row label="Id">
              <ReadOnly mono>{element.id}</ReadOnly>
            </Row>
          </>
        ) : (
          <>
            <Row label="Name">
              <Input
                aria-label="Project name"
                className="h-7"
                value={project.name}
                onChange={(e) => renameProject(project.id, e.target.value)}
              />
            </Row>
            <Row label="Type">
              <ReadOnly>{kindLabel(project.kind)}</ReadOnly>
            </Row>
            <Row label="Stack">
              <ReadOnly>{stackLabel(project.stackId)}</ReadOnly>
            </Row>
            {frameworkLabel(project.stackId, project.frameworkId) && (
              <Row label="Framework">
                <ReadOnly>{frameworkLabel(project.stackId, project.frameworkId)}</ReadOnly>
              </Row>
            )}
            {project.kind !== "frontend" && (
              <Row label="Database">
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate text-xs" title={project.database ? connectionSummary(project.database) : undefined}>
                    {project.database ? connectionSummary(project.database) : "Not configured"}
                  </span>
                  <Button variant="outline" size="xs" onClick={() => setEditingDatabase(true)}>
                    {project.database ? "Edit" : "Set up"}
                  </Button>
                </div>
              </Row>
            )}
          </>
        )}
      </div>
      {editingDatabase && (
        <DatabaseDialog
          initial={project.database}
          onClose={() => setEditingDatabase(false)}
          onSave={(database) => {
            setDatabase(project.id, database);
            setEditingDatabase(false);
          }}
        />
      )}
    </section>
  );
}
