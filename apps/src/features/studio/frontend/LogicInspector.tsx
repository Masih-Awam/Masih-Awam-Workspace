import { useState } from "react";
import { Braces, FlaskConical, PanelRightClose, Plus, SlidersHorizontal, Trash2, Variable, Zap } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import { addParameter, NODE_DEFS, removeParameter } from "@/domain/flow";
import { isFlowElement, type FlowElement, type ModelElement, type ParameterGroup, type StructureElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { NodeProperties } from "../shell/NodeProperties";
import { ParameterProperties } from "../shell/ParameterProperties";

type LogicInspectorTab = "node" | "parameters";

const PARAM_GROUPS: readonly { id: ParameterGroup; label: string }[] = [
  { id: "inputs", label: "Inputs" },
  { id: "outputs", label: "Outputs" },
  { id: "locals", label: "Local Variables" },
];

function ActionParametersList({
  project,
  action,
}: {
  project: Project;
  action: FlowElement;
}) {
  const updateElement = useProjectsStore((s) => s.updateElement);
  const selectParameter = useStudioStore((s) => s.selectParameter);

  const handleAdd = (group: ParameterGroup) => {
    let createdId = "";
    updateElement<FlowElement>(project.id, action.id, (current) => {
      const next = addParameter(current, group);
      createdId = next[group][next[group].length - 1]?.id ?? "";
      return next;
    });
    if (createdId) selectParameter(action.id, group, createdId);
  };

  return (
    <div className="divide-y divide-border">
      {PARAM_GROUPS.map(({ id: group, label }) => {
        const list = action[group];
        return (
          <div key={group} className="px-3 py-2.5">
            <div className="mb-1.5 flex items-center justify-between">
              <span className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{label}</span>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={`Add ${label}`}
                onClick={() => handleAdd(group)}
                className="size-6 text-muted-foreground hover:text-foreground"
              >
                <Plus className="size-3.5" />
              </Button>
            </div>
            {list.length === 0 ? (
              <p className="text-[11px] text-muted-foreground/75">None yet.</p>
            ) : (
              <ul className="grid gap-1">
                {list.map((param) => (
                  <li key={param.id} className="flex items-center gap-1 rounded-md border border-border bg-secondary/45 px-2 py-1">
                    <button
                      type="button"
                      onClick={() => selectParameter(action.id, group, param.id)}
                      className="flex min-w-0 flex-1 items-center gap-1.5 text-left text-xs font-medium text-foreground hover:text-ring"
                    >
                      <Variable className="size-3 shrink-0 text-ring" aria-hidden="true" />
                      <span className="truncate">{param.name}</span>
                    </button>
                    <button
                      type="button"
                      aria-label={`Remove ${param.name}`}
                      onClick={() => updateElement<FlowElement>(project.id, action.id, (current) => removeParameter(current, group, param.id))}
                      className="grid size-5 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-destructive"
                    >
                      <Trash2 className="size-3" />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        );
      })}
    </div>
  );
}

/**
 * Right-hand contextual inspector for Frontend Logic (Action Flow nodes, Action parameters,
 * and Structures), styled identically to Interface's DesignerStyleInspector.
 */
export function LogicInspector({
  project,
  activeElement,
  onCollapse,
}: {
  project: Project;
  activeElement: ModelElement | null;
  onCollapse?: () => void;
}) {
  const [tab, setTab] = useState<LogicInspectorTab>("node");
  const selectedNodeId = useStudioStore((s) => s.selectedNodeId);
  const selectedParameter = useStudioStore((s) => s.selectedParameter);
  const renameElement = useProjectsStore((s) => s.renameElement);

  const flowElement = isFlowElement(activeElement) ? activeElement : null;
  const selectedNode = flowElement && selectedNodeId ? flowElement.nodes.find((n) => n.id === selectedNodeId) : undefined;
  const parameterOwner = selectedParameter ? project.elements.find((e) => e.id === selectedParameter.elementId) : undefined;

  const pillTitle = selectedParameter && parameterOwner
    ? (isFlowElement(parameterOwner)
        ? [...parameterOwner.inputs, ...parameterOwner.outputs, ...parameterOwner.locals].find((p) => p.id === selectedParameter.parameterId)?.name
        : undefined) ?? "Parameter"
    : selectedNode
      ? selectedNode.name
      : activeElement?.name ?? "Logic";

  const pillSubtitle = selectedParameter
    ? "Action Parameter"
    : selectedNode
      ? NODE_DEFS[selectedNode.type].label
      : flowElement
        ? `${flowElement.nodes.length} nodes · ${flowElement.edges.length} edges`
        : activeElement?.kind === "structure"
          ? `${(activeElement as StructureElement).attributes.length} fields`
          : "Select an action";

  const activeTab: LogicInspectorTab = !selectedNode && !selectedParameter && flowElement ? tab : tab;
  const HeaderIcon =
    selectedParameter || activeElement?.kind === "structure"
      ? Braces
      : activeElement?.kind === "testSuite"
        ? FlaskConical
        : Zap;

  return (
    <aside aria-label="Logic Inspector" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
      <div className="flex h-11 shrink-0 items-center gap-1.5 border-b border-border px-3">
        <button
          type="button"
          onClick={() => setTab("node")}
          className={cn(
            "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
            activeTab === "node" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <SlidersHorizontal className="size-3.5" />
          {selectedNode ? "Node" : "Inspector"}
        </button>
        {flowElement && (
          <button
            type="button"
            onClick={() => setTab("parameters")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
              activeTab === "parameters" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Braces className="size-3.5" />
            Parameters
          </button>
        )}
        {onCollapse && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            aria-label="Hide Logic Inspector"
            onClick={onCollapse}
            className="ml-auto text-muted-foreground hover:text-foreground"
          >
            <PanelRightClose className="size-3.5" />
          </Button>
        )}
      </div>

      {/* Selected Element Header */}
      <div className="grid gap-1 border-b border-border px-4 py-3">
        <div className="flex min-w-0 items-center gap-1.5">
          <HeaderIcon className="size-3.5 shrink-0 text-ring" aria-hidden="true" />
          <span className="truncate text-xs font-semibold text-foreground">{pillTitle}</span>
        </div>
        <p className="truncate text-[11px] text-muted-foreground">{pillSubtitle}</p>
      </div>

      <ScrollArea className="min-h-0 flex-1 pb-16">
        {activeTab === "parameters" && flowElement ? (
          <ActionParametersList project={project} action={flowElement} />
        ) : selectedParameter && isFlowElement(parameterOwner) ? (
          <ParameterProperties
            project={project}
            action={parameterOwner}
            group={selectedParameter.group}
            parameterId={selectedParameter.parameterId}
          />
        ) : flowElement && selectedNode ? (
          <NodeProperties project={project} action={flowElement} node={selectedNode} />
        ) : flowElement ? (
          <div>
            <div className="grid gap-1.5 border-b border-border px-3 py-2.5">
              <label htmlFor="logic-action-name" className="text-[11px] text-muted-foreground">
                Action Name
              </label>
              <Input
                id="logic-action-name"
                value={flowElement.name}
                onChange={(e) => renameElement(project.id, flowElement.id, e.target.value)}
                className="h-7 bg-secondary/60 text-xs"
              />
            </div>
            <ActionParametersList project={project} action={flowElement} />
          </div>
        ) : activeElement?.kind === "structure" ? (
          <div className="grid gap-2 px-3 py-3 text-xs">
            <label className="grid gap-1 text-[11px] text-muted-foreground">
              <span>Structure Name</span>
              <Input
                value={activeElement.name}
                onChange={(e) => renameElement(project.id, activeElement.id, e.target.value)}
                className="h-7 bg-secondary/60 text-xs text-foreground"
              />
            </label>
            <p className="text-[11px] text-muted-foreground">
              Used in Client Actions, Variables, and Screen state.
            </p>
          </div>
        ) : (
          <p className="px-3 py-6 text-xs text-muted-foreground">Open a Client Action or Structure to inspect it.</p>
        )}
      </ScrollArea>
    </aside>
  );
}
