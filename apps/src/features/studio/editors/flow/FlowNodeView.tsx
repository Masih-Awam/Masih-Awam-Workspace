import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { NODE_DEFS, NODE_WIDTH, nodeHeight, nodeWidth } from "@/domain/flow";
import type { NodeType } from "@/domain/model";
import { cn } from "@/lib/utils";
import { NODE_ICONS, NODE_SHAPES, nodeStroke, nodeTint, type NodeShape } from "./node-style";

type FlowNodeData = {
  type: NodeType;
  name: string;
  detail: string;
  invalid: boolean;
  flipped: boolean;
  /** The exits from left to right, with what each is called. */
  ports: { id: string; label: string }[];
};

export type FlowCanvasNode = Node<FlowNodeData, "flow">;

const HANDLE_STYLE = { width: 9, height: 9, background: "var(--card)", border: "1.5px solid var(--muted-foreground)" } as const;
const I = 1.5;

/**
 * Where an exit's label sits, as style for a label placed under the node's box. With two exits the labels stay inside
 * the box, one against each side, so a long one never runs past the edge or into the other. With any other number
 * each is centered under its connection point.
 */
function labelPlace(index: number, count: number): { left?: string; right?: string; transform?: string } {
  if (count === 2) return index === 0 ? { left: "4px" } : { right: "4px" };
  return { left: `${((index + 1) / (count + 1)) * 100}%`, transform: "translateX(-50%)" };
}

/** The outline of a flowchart symbol, drawn to fill a width by height box. */
function outline(shape: NodeShape, w: number, h: number) {
  switch (shape) {
    case "terminator":
      return <rect x={I} y={I} width={w - 2 * I} height={h - 2 * I} rx={(h - 2 * I) / 2} />;
    case "decision":
      return <polygon points={`${w / 2},${I} ${w - I},${h / 2} ${w / 2},${h - I} ${I},${h / 2}`} strokeLinejoin="round" />;
    case "process":
      return <rect x={I} y={I} width={w - 2 * I} height={h - 2 * I} rx={3} />;
    case "predefined":
      return (
        <>
          <rect x={I} y={I} width={w - 2 * I} height={h - 2 * I} rx={3} />
          <path d={`M12,${I} V${h - I} M${w - 12},${I} V${h - I}`} fill="none" />
        </>
      );
    case "preparation":
      return <polygon points={`${16},${I} ${w - 16},${I} ${w - I},${h / 2} ${w - 16},${h - I} ${16},${h - I} ${I},${h / 2}`} strokeLinejoin="round" />;
    case "io":
      return <polygon points={`${20},${I} ${w - I},${I} ${w - 20},${h - I} ${I},${h - I}`} strokeLinejoin="round" />;
    case "database": {
      const ry = 8;
      const rx = (w - 2 * I) / 2;
      return (
        <>
          <path d={`M${I},${ry + I} A${rx},${ry} 0 0 1 ${w - I},${ry + I} V${h - ry - I} A${rx},${ry} 0 0 1 ${I},${h - ry - I} Z`} />
          <path d={`M${I},${ry + I} A${rx},${ry} 0 0 0 ${w - I},${ry + I}`} fill="none" />
        </>
      );
    }
    case "annotation":
      return null;
  }
}

/**
 * A flowchart node, drawn as the standard symbol for what it does: a pill to start, stop or raise, a diamond to
 * decide, a rectangle to assign, a double-sided rectangle to run another action, a cylinder for a table, a
 * parallelogram to call out, and a hexagon to loop or prepare. Each is centered in a fixed column, so the lines
 * between them run straight.
 */
export function FlowNodeView({ data, selected }: NodeProps<FlowCanvasNode>) {
  const def = NODE_DEFS[data.type];
  const Icon = NODE_ICONS[data.type];
  const shape = NODE_SHAPES[data.type];
  const terminal = data.type === "start" || data.type === "end";
  // A hexagon holds a service's address, so it is wider than the column it is centered in.
  const width = nodeWidth(data.type);
  const height = nodeHeight(data.type);
  const ports = data.ports;

  // The connection points stay out of sight so the arrowheads show, and appear to drag a line from or to.
  const dot = cn("transition-opacity group-hover:opacity-100", selected ? "opacity-100" : "opacity-0");
  const handles = (
    <>
      {def.hasInput && <Handle type="target" position={Position.Top} style={HANDLE_STYLE} className={dot} />}
      {ports.map(({ id: port }, index) => (
        <Handle
          key={port}
          id={port}
          type="source"
          isConnectable={data.type !== "exceptionHandler"}
          position={Position.Bottom}
          className={dot}
          style={{ ...HANDLE_STYLE, left: `${((index + 1) / (ports.length + 1)) * 100}%` }}
        />
      ))}
      {ports.map(({ id: port, label }, index) =>
        label ? (
          <span key={`label-${port}`} className={cn("pointer-events-none absolute top-full mt-1.5 text-[10px] font-medium whitespace-nowrap text-muted-foreground", ports.length > 2 && "max-w-24 truncate", dot)} style={labelPlace(index, ports.length)}>
            {label}
          </span>
        ) : null,
      )}
    </>
  );

  let body;
  if (shape === "annotation") {
    body = (
      <div
        className={cn(
          "relative w-[168px] border-y border-l-[3px] border-amber-500/70 bg-amber-500/10 px-2.5 py-2 text-xs text-foreground italic",
          selected && "ring-2 ring-ring",
        )}
      >
        <div className="break-words whitespace-pre-wrap">{data.detail || data.name}</div>
      </div>
    );
  } else {
    body = (
      <div className="relative" style={{ width, height }} title={data.name}>
        <svg viewBox={`0 0 ${width} ${height}`} className={cn("absolute inset-0 size-full overflow-visible", selected && "drop-shadow-[0_0_5px_var(--ring)]")} aria-hidden="true">
          <g className={cn("fill-card", selected ? "[stroke-width:2.5]" : "[stroke-width:1.75]", data.invalid ? "stroke-destructive" : nodeStroke(data.type, def.group))}>
            {outline(shape, width, height)}
          </g>
        </svg>
        <div
          className={cn(
            "absolute inset-0 flex items-center",
            shape === "decision" && "justify-center px-9 text-center",
            terminal && "justify-center text-xs font-semibold",
            !terminal && shape !== "decision" && "gap-2 px-3",
            (shape === "preparation" || shape === "io") && "pr-6 pl-6",
            shape === "predefined" && "px-4",
            shape === "database" && "pt-2",
          )}
        >
          {terminal ? (
            <span className={data.type === "start" ? "text-success" : "text-foreground"}>{def.label}</span>
          ) : shape === "decision" ? (
            <span className="line-clamp-2 text-[11px] leading-tight font-medium break-words">{data.detail || "Condition?"}</span>
          ) : (
            <>
              <span className={cn("grid size-7 shrink-0 place-items-center rounded-md", nodeTint(data.type, def.group))}>
                <Icon className="size-4" aria-hidden="true" />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[13px] leading-tight font-medium">{data.name || "(unnamed)"}</span>
                <span className="block truncate text-[11px] leading-tight text-muted-foreground" title={data.detail || def.label}>
                  {data.detail || def.label}
                </span>
              </span>
            </>
          )}
        </div>
        {handles}
      </div>
    );
  }

  return (
    <div className="group flex justify-center" style={{ width: NODE_WIDTH }}>
      {body}
    </div>
  );
}
