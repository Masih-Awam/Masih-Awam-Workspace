import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { Plus } from "lucide-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { NODE_DEFS } from "@/domain/flow";
import type { NodeType } from "@/domain/model";
import {
  readApproval,
  readWait,
  formatWorkflowDuration,
  workflowUnitSeconds,
  type WorkflowDirection,
} from "@/domain/workflows";
import { cn } from "@/lib/utils";
import { NODE_ICONS, nodeTint } from "../flow/node-style";

export interface WorkflowPortInfo {
  id: string;
  label: string;
  connected: boolean;
}

export type WorkflowNodeData = {
  type: NodeType;
  name: string;
  detail: string;
  props: Record<string, string>;
  invalid: boolean;
  direction: WorkflowDirection;
  ports: WorkflowPortInfo[];
  roleName?: string;
  inputNames?: string[];
  onQuickAdd: (fromNodeId: string, port: string, nextType: NodeType) => void;
};

export type WorkflowCanvasNode = Node<WorkflowNodeData, "workflow">;

const HANDLE_STYLE = {
  width: 9,
  height: 9,
  background: "var(--card)",
  border: "1.5px solid var(--muted-foreground)",
} as const;

const QUICK_ADD_TYPES: readonly NodeType[] = [
  "humanApproval",
  "runServerAction",
  "wait",
  "if",
  "switch",
  "assign",
  "startWorkflow",
  "log",
  "end",
];

function accentBarClass(type: NodeType): string {
  switch (type) {
    case "start":
      return "bg-emerald-500";
    case "end":
      return "bg-zinc-500";
    case "humanApproval":
      return "bg-violet-500";
    case "wait":
      return "bg-sky-500";
    case "runServerAction":
    case "startWorkflow":
      return "bg-teal-500";
    case "if":
    case "switch":
    case "forEach":
      return "bg-sky-500";
    case "assign":
      return "bg-emerald-500";
    default:
      return "bg-zinc-400";
  }
}

function typeBadgeLabel(data: WorkflowNodeData): string {
  switch (data.type) {
    case "start":
      return "Trigger";
    case "humanApproval":
      return "Approval";
    case "wait":
      return readWait(data.props).mode === "event" ? "Event" : "Delay";
    case "runServerAction":
      return "Action";
    case "startWorkflow":
      return "Sub-workflow";
    default:
      return NODE_DEFS[data.type].label;
  }
}

function outcomeTextStyle(portId: string): string {
  switch (portId) {
    case "approved":
    case "received":
      return "text-emerald-600 dark:text-emerald-400";
    case "rejected":
      return "text-rose-600 dark:text-rose-400";
    case "timeout":
      return "text-amber-600 dark:text-amber-400";
    case "true":
      return "text-sky-600 dark:text-sky-400";
    default:
      return "text-muted-foreground";
  }
}

/**
 * K2 / OutSystems-style rounded process card with inline test-outcome switcher and quick-add (+) exits.
 */
export function WorkflowNodeView({ id, data, selected }: NodeProps<WorkflowCanvasNode>) {
  const def = NODE_DEFS[data.type];
  const Icon = NODE_ICONS[data.type];
  const isHorizontal = data.direction === "horizontal";
  const targetPos = isHorizontal ? Position.Left : Position.Top;
  const sourcePos = isHorizontal ? Position.Right : Position.Bottom;

  if (data.type === "comment") {
    return (
      <div
        className={cn(
          "relative w-[220px] rounded-lg border border-amber-500/40 border-l-[3px] border-l-amber-500 bg-amber-500/10 px-3 py-2.5 text-xs text-foreground italic",
          selected && "ring-2 ring-ring",
        )}
      >
        <div className="break-words whitespace-pre-wrap">{data.detail || data.name || "Note"}</div>
      </div>
    );
  }

  if (data.type === "end") {
    return (
      <div
        className={cn(
          "relative flex w-[116px] items-center justify-center gap-2 rounded-full border bg-card px-4 py-2 text-xs font-semibold transition-colors duration-150",
          data.invalid ? "border-destructive" : "border-border",
          selected && "ring-2 ring-ring",
        )}
      >
        <Handle type="target" position={targetPos} style={HANDLE_STYLE} />
        <Icon className="size-3.5 text-muted-foreground" aria-hidden="true" />
        <span>{data.name || "End"}</span>
      </div>
    );
  }

  const approvalSettings = data.type === "humanApproval" ? readApproval(data.props) : null;
  const waitSettings = data.type === "wait" ? readWait(data.props) : null;

  const renderBody = () => {
    if (data.type === "start") {
      const inputs = data.inputNames ?? [];
      return (
        <div className="flex flex-wrap gap-1">
          {inputs.length > 0 ? (
            inputs.map((name) => (
              <span
                key={name}
                className="rounded border border-border bg-muted/60 px-1.5 py-0.5 font-mono text-[10px] text-foreground"
              >
                {name}
              </span>
            ))
          ) : (
            <span className="text-[11px] text-muted-foreground">Manual / Handler trigger</span>
          )}
        </div>
      );
    }

    if (data.type === "humanApproval" && approvalSettings) {
      return (
        <div className="flex flex-wrap items-center gap-1.5">
          <span
            className={cn(
              "max-w-full truncate rounded border px-1.5 py-0.5 text-[10px] font-medium",
              data.roleName
                ? "border-violet-500/30 bg-violet-500/10 text-violet-700 dark:text-violet-300"
                : "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300",
            )}
            title={data.roleName ? `Role: ${data.roleName}` : "No role"}
          >
            {data.roleName ? `Role: ${data.roleName}` : "No role"}
          </span>
          {approvalSettings.useTimeout && Number.isInteger(approvalSettings.timeout) && approvalSettings.timeout >= 1 && (
            <span className="max-w-full truncate rounded border border-border bg-muted/60 px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
              {formatWorkflowDuration(approvalSettings.timeout * workflowUnitSeconds(approvalSettings.timeoutUnit))} SLA
            </span>
          )}
        </div>
      );
    }

    if (data.type === "wait" && waitSettings) {
      return (
        <div
          className="min-w-0 truncate text-[11px] text-muted-foreground"
          title={data.detail || (waitSettings.mode === "duration" ? "Configure duration" : "Configure event")}
        >
          {data.detail || (waitSettings.mode === "duration" ? "Configure duration" : "Configure event")}
        </div>
      );
    }

    return (
      <div className="min-w-0 truncate text-[11px] text-muted-foreground" title={data.detail || def.label}>
        {data.detail || `Configure ${def.label.toLowerCase()}...`}
      </div>
    );
  };

  return (
    <div
      className={cn(
        "relative w-[248px] overflow-visible rounded-xl border bg-card transition-colors duration-150",
        data.invalid ? "border-destructive" : "border-border",
        selected && "ring-2 ring-ring",
      )}
    >
      {def.hasInput && <Handle type="target" position={targetPos} style={HANDLE_STYLE} />}

      <div className={cn("overflow-hidden rounded-xl", isHorizontal && data.ports.length > 0 && "flex items-stretch")}>
        <div
          className={cn(
            "absolute",
            isHorizontal ? "inset-y-0 left-0 w-[3px] rounded-l-xl" : "inset-x-0 top-0 h-[3px] rounded-t-xl",
            accentBarClass(data.type),
          )}
        />

        <div className={cn("grid grid-cols-[minmax(0,1fr)] gap-2 px-3 pt-3 pb-2.5", isHorizontal && "min-w-0 flex-1")}>
          <div className="flex min-w-0 items-center gap-2">
            <span className={cn("grid size-7 shrink-0 place-items-center rounded-lg", nodeTint(data.type, def.group))}>
              <Icon className="size-4" aria-hidden="true" />
            </span>
            <div className="min-w-0 flex-1">
              <div className="truncate text-[13px] leading-tight font-semibold text-foreground" title={data.name || "(unnamed)"}>
                {data.name || "(unnamed)"}
              </div>
            </div>
            <span className="shrink-0 rounded border border-border bg-muted/50 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
              {typeBadgeLabel(data)}
            </span>
          </div>

          {renderBody()}
        </div>

        {isHorizontal && data.ports.length > 0 && (
          <div className="flex shrink-0 flex-col items-end justify-around gap-1 border-l border-border/70 px-2.5 py-2">
            {data.ports.map((port) => (
              <div key={port.id} className="flex items-center gap-1">
                {port.label && (
                  <span className={cn("text-[11px] font-medium whitespace-nowrap", outcomeTextStyle(port.id))}>
                    {port.label}
                  </span>
                )}
                {!port.connected && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <button
                        type="button"
                        onClick={(e) => e.stopPropagation()}
                        className="nodrag nopan inline-flex size-5 items-center justify-center rounded-full border border-dashed border-muted-foreground/50 bg-background text-muted-foreground transition-colors duration-150 hover:border-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        title={`Add step after ${port.label || "this step"}`}
                        aria-label={`Add step after ${port.label || port.id}`}
                      >
                        <Plus className="size-3" />
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start" className="w-44">
                      {QUICK_ADD_TYPES.map((nextType) => {
                        const NextIcon = NODE_ICONS[nextType];
                        const nextDef = NODE_DEFS[nextType];
                        return (
                          <DropdownMenuItem
                            key={nextType}
                            onClick={(e) => {
                              e.stopPropagation();
                              data.onQuickAdd(id, port.id, nextType);
                            }}
                          >
                            <NextIcon className="size-3.5 text-muted-foreground" />
                            <span>{nextDef.label}</span>
                          </DropdownMenuItem>
                        );
                      })}
                    </DropdownMenuContent>
                  </DropdownMenu>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      {!isHorizontal && data.ports.length > 0 && (
        <div className="flex items-center justify-around gap-1 border-t border-border/70 px-2 py-1.5">
          {data.ports.map((port) => (
            <div key={port.id} className="flex items-center gap-1">
              {port.label && (
                <span className={cn("text-[11px] font-medium whitespace-nowrap", outcomeTextStyle(port.id))}>
                  {port.label}
                </span>
              )}
              {!port.connected && (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <button
                      type="button"
                      onClick={(e) => e.stopPropagation()}
                      className="nodrag nopan inline-flex size-5 items-center justify-center rounded-full border border-dashed border-muted-foreground/50 bg-background text-muted-foreground transition-colors duration-150 hover:border-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      title={`Add step after ${port.label || "this step"}`}
                      aria-label={`Add step after ${port.label || port.id}`}
                    >
                      <Plus className="size-3" />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" className="w-44">
                    {QUICK_ADD_TYPES.map((nextType) => {
                      const NextIcon = NODE_ICONS[nextType];
                      const nextDef = NODE_DEFS[nextType];
                      return (
                        <DropdownMenuItem
                          key={nextType}
                          onClick={(e) => {
                            e.stopPropagation();
                            data.onQuickAdd(id, port.id, nextType);
                          }}
                        >
                          <NextIcon className="size-3.5 text-muted-foreground" />
                          <span>{nextDef.label}</span>
                        </DropdownMenuItem>
                      );
                    })}
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </div>
          ))}
        </div>
      )}

      {data.ports.map((port, index) => {
        const pct = ((index + 1) / (data.ports.length + 1)) * 100;
        const handleStyle = isHorizontal
          ? { ...HANDLE_STYLE, top: `${pct}%` }
          : { ...HANDLE_STYLE, left: `${pct}%` };
        return <Handle key={port.id} id={port.id} type="source" position={sourcePos} style={handleStyle} />;
      })}
    </div>
  );
}
