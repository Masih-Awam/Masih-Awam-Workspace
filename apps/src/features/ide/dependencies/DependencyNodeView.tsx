import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { Boxes, Package, ShieldAlert, TriangleAlert } from "lucide-react";
import {
  ecosystemLabel,
  nodeLabel,
  normalizeSeverity,
  severityLabel,
  type DependencyNode,
  type DependencySeverity,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";

export type DependencyFlowNodeData = {
  node: DependencyNode;
  inCycle: boolean;
  severity: DependencySeverity | null;
  dimmed: boolean;
  highlighted: boolean;
} & Record<string, unknown>;

export type DependencyFlowNode = Node<DependencyFlowNodeData, "dependency">;

export function DependencyNodeView({ data, selected }: NodeProps<DependencyFlowNode>) {
  const selectNode = useDependencyStore((s) => s.selectNode);
  const { node, inCycle, severity, dimmed, highlighted } = data;
  const isRoot = node.category === "root";
  const Icon = isRoot ? Boxes : node.status !== "resolved" ? TriangleAlert : Package;
  const label = `${nodeLabel(node)}, ${isRoot ? "root" : node.direct ? "direct dependency" : "transitive dependency"}, ${node.status}`;
  return (
    <div
      role="button"
      tabIndex={0}
      aria-label={label}
      title={`${nodeLabel(node)} · ${node.rootId}${node.declaredRange ? ` · declared ${node.declaredRange}` : ""}`}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          e.stopPropagation();
          selectNode(node.instanceId);
        }
      }}
      className={cn(
        "flex min-h-[52px] w-[184px] cursor-pointer flex-col justify-center rounded-md border bg-card px-2.5 py-1.5 text-left shadow-xs transition-[border-color,background-color,opacity] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        selected || highlighted ? "border-ring bg-accent/60" : "border-border hover:border-ring/50",
        dimmed && "opacity-40",
      )}
    >
      <Handle type="target" position={Position.Left} isConnectable={false} className="!h-1 !w-1 !border-0 !bg-transparent !opacity-0" />
      <div className="flex min-w-0 items-center gap-1.5">
        <Icon className={cn("size-3.5 shrink-0", node.status !== "resolved" ? "text-warning" : "text-muted-foreground")} />
        <span className="truncate text-xs font-medium text-foreground">{isRoot ? node.name : node.name}</span>
        {inCycle ? (
          <span className="ml-auto shrink-0 rounded border border-border px-1 text-[9px] leading-4 text-muted-foreground" title="Cycle component">
            Cycle
          </span>
        ) : null}
      </div>
      <div className="mt-0.5 flex min-w-0 items-center gap-1.5 text-[10px] leading-tight text-muted-foreground">
        <span className="truncate font-mono">
          {isRoot ? "Root" : node.version || "Unresolved"}
        </span>
        <span className="ml-auto shrink-0">{isRoot ? ecosystemLabel(node.ecosystem) : node.scope || "unknown"}</span>
      </div>
      {severity ? (
        <span
          className={cn(
            "mt-0.5 inline-flex items-center gap-1 text-[10px] leading-tight",
            severity === "critical" || severity === "high"
              ? "text-destructive"
              : severity === "moderate" || severity === "low"
                ? "text-warning"
                : "text-muted-foreground",
          )}
        >
          <ShieldAlert className="size-3" />
          {severityLabel(normalizeSeverity(severity))}
        </span>
      ) : null}
      <Handle type="source" position={Position.Right} isConnectable={false} className="!h-1 !w-1 !border-0 !bg-transparent !opacity-0" />
    </div>
  );
}
