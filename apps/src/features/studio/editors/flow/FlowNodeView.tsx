import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { NODE_DEFS, PORT_LABELS } from "@/domain/flow";
import type { NodeType } from "@/domain/model";
import { cn } from "@/lib/utils";

type FlowNodeData = {
  type: NodeType;
  name: string;
  detail: string;
  invalid: boolean;
};

export type FlowCanvasNode = Node<FlowNodeData, "flow">;

export function FlowNodeView({ data, selected }: NodeProps<FlowCanvasNode>) {
  const def = NODE_DEFS[data.type];
  const terminal = data.type === "start" || data.type === "end";
  return (
    <div
      className={cn(
        "w-[180px] border bg-card px-3 py-1.5 text-center text-card-foreground shadow-sm",
        terminal ? "rounded-full" : "rounded-md",
        data.type === "comment" && "border-dashed bg-muted",
        selected && "ring-2 ring-ring",
        data.invalid && "border-destructive",
      )}
    >
      {def.hasInput && <Handle type="target" position={Position.Top} />}
      <div className="text-sm font-medium break-words">{data.name || "(unnamed)"}</div>
      <div className="text-[11px] break-words text-muted-foreground">
        {data.detail || (terminal || data.type === "comment" ? "" : def.label)}
      </div>
      {def.ports.map((port, index) => (
        <Handle
          key={port}
          id={port}
          type="source"
          position={Position.Bottom}
          style={{ left: `${((index + 1) / (def.ports.length + 1)) * 100}%` }}
        >
          {PORT_LABELS[port] && (
            <span className="pointer-events-none absolute top-2 left-1/2 -translate-x-1/2 text-[10px] text-muted-foreground">
              {PORT_LABELS[port]}
            </span>
          )}
        </Handle>
      ))}
    </div>
  );
}
