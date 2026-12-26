import { useMemo } from "react";

type Direction = "TD" | "LR" | "RL" | "BT";
type NodeShape = "rect" | "round" | "diamond" | "circle" | "cylinder" | "pill";

interface GraphNode {
  id: string;
  label: string;
  shape: NodeShape;
}

interface GraphEdge {
  from: string;
  to: string;
  label: string;
  dashed: boolean;
  thick: boolean;
}

function parseNodeToken(raw: string): GraphNode {
  const s = raw.trim();
  const patterns: Array<[RegExp, NodeShape]> = [
    [/^([A-Za-z0-9_.-]+)\(\[([^\]]*)\]\)$/, "pill"],
    [/^([A-Za-z0-9_.-]+)\[\(([^)]*)\)\]$/, "cylinder"],
    [/^([A-Za-z0-9_.-]+)\(\(([^)]*)\)\)$/, "circle"],
    [/^([A-Za-z0-9_.-]+)\{([^}]*)\}$/, "diamond"],
    [/^([A-Za-z0-9_.-]+)\(([^)]*)\)$/, "round"],
    [/^([A-Za-z0-9_.-]+)\[([^\]]*)\]$/, "rect"],
  ];
  for (const [re, shape] of patterns) {
    const m = s.match(re);
    if (m) {
      return { id: m[1], label: m[2].replace(/^["']|["']$/g, "") || m[1], shape };
    }
  }
  const idOnly = s.replace(/[^A-Za-z0-9_.:-]/g, "");
  return { id: idOnly || s, label: idOnly || s, shape: "rect" };
}

function parseFlowOrState(lines: string[]): { dir: Direction; nodes: GraphNode[]; edges: GraphEdge[] } {
  let dir: Direction = "TD";
  const first = lines[0]?.trim() ?? "";
  const dirMatch = first.match(/\b(TD|TB|LR|RL|BT)\b/i);
  if (dirMatch) {
    const d = dirMatch[1].toUpperCase();
    dir = d === "TB" ? "TD" : (d as Direction);
  }

  const nodeMap = new Map<string, GraphNode>();
  const ensureNode = (tok: string): string => {
    const parsed = parseNodeToken(tok);
    const prev = nodeMap.get(parsed.id);
    if (!prev || (prev.label === prev.id && parsed.label !== parsed.id)) {
      nodeMap.set(parsed.id, parsed);
    }
    return parsed.id;
  };

  const edges: GraphEdge[] = [];
  for (let i = 1; i < lines.length; i++) {
    const line = lines[i].trim();
    if (!line || line.startsWith("%%") || line.startsWith("subgraph ") || line === "end" || line.startsWith("classDef ") || line.startsWith("style ")) {
      continue;
    }
    const dirStmt = line.match(/^direction\s+(TD|TB|LR|RL|BT)$/i);
    if (dirStmt) {
      const d = dirStmt[1].toUpperCase();
      dir = d === "TB" ? "TD" : (d as Direction);
      continue;
    }

    // Match edge formats: A -->|label| B, A -- label --> B, A -.-> B, A ==> B, A --> B
    const edgeMatch = line.match(
      /^(.+?)\s*(?:--\s+([^->]+?)\s+-->|(-\.->|==>|<-->|-->|---)\|([^|]*)\||(-\.->|==>|<-->|-->|---))\s*(.+)$/,
    );
    if (edgeMatch) {
      const lhs = edgeMatch[1].trim();
      const rhs = edgeMatch[6].trim();
      const op = edgeMatch[3] || edgeMatch[5] || "-->";
      const label = (edgeMatch[2] || edgeMatch[4] || "").trim().replace(/^["']|["']$/g, "");
      const from = ensureNode(lhs);
      const to = ensureNode(rhs);
      edges.push({ from, to, label, dashed: op.includes("."), thick: op.includes("=") });
      continue;
    }

    // Standalone node declaration
    if (/^[A-Za-z0-9_.-]+(\[|\(|\{)/.test(line)) {
      ensureNode(line);
    }
  }
  return { dir, nodes: Array.from(nodeMap.values()), edges };
}

function FlowchartSvg({ lines }: { lines: string[] }) {
  const { dir, nodes, edges } = useMemo(() => parseFlowOrState(lines), [lines]);
  if (nodes.length === 0) {
    return <pre className="overflow-x-auto rounded border border-border bg-muted/40 p-3 text-xs">{lines.join("\n")}</pre>;
  }

  const horizontal = dir === "LR" || dir === "RL";
  const reverse = dir === "RL" || dir === "BT";

  const rank = new Map<string, number>();
  for (const n of nodes) rank.set(n.id, 0);
  for (let pass = 0; pass < nodes.length; pass++) {
    let changed = false;
    for (const e of edges) {
      if (e.from === e.to) continue;
      const nextR = (rank.get(e.from) ?? 0) + 1;
      if (nextR > (rank.get(e.to) ?? 0) && nextR < nodes.length) {
        rank.set(e.to, nextR);
        changed = true;
      }
    }
    if (!changed) break;
  }

  const maxRank = Math.max(0, ...rank.values());
  const layers = new Map<number, GraphNode[]>();
  for (const n of nodes) {
    const r = reverse ? maxRank - (rank.get(n.id) ?? 0) : (rank.get(n.id) ?? 0);
    const arr = layers.get(r) ?? [];
    arr.push(n);
    layers.set(r, arr);
  }

  const nodeW = 156;
  const nodeH = 44;
  const gapX = 56;
  const gapY = 48;
  const pad = 24;

  const maxPerLayer = Math.max(1, ...Array.from(layers.values()).map((a) => a.length));
  const numLayers = maxRank + 1;

  const pos = new Map<string, { x: number; y: number }>();
  for (let r = 0; r < numLayers; r++) {
    const group = layers.get(r) ?? [];
    group.forEach((n, idx) => {
      if (horizontal) {
        const totalH = group.length * nodeH + (group.length - 1) * gapY;
        const maxH = maxPerLayer * nodeH + (maxPerLayer - 1) * gapY;
        const y = pad + (maxH - totalH) / 2 + idx * (nodeH + gapY);
        const x = pad + r * (nodeW + gapX);
        pos.set(n.id, { x, y });
      } else {
        const totalW = group.length * nodeW + (group.length - 1) * gapX;
        const maxW = maxPerLayer * nodeW + (maxPerLayer - 1) * gapX;
        const x = pad + (maxW - totalW) / 2 + idx * (nodeW + gapX);
        const y = pad + r * (nodeH + gapY);
        pos.set(n.id, { x, y });
      }
    });
  }

  const svgW = horizontal ? pad * 2 + numLayers * nodeW + Math.max(0, numLayers - 1) * gapX : pad * 2 + maxPerLayer * nodeW + Math.max(0, maxPerLayer - 1) * gapX;
  const svgH = horizontal ? pad * 2 + maxPerLayer * nodeH + Math.max(0, maxPerLayer - 1) * gapY : pad * 2 + numLayers * nodeH + Math.max(0, numLayers - 1) * gapY;

  return (
    <div className="my-3 overflow-x-auto rounded-lg border border-border bg-card/60 p-3">
      <svg
        role="img"
        aria-label="Mermaid diagram"
        viewBox={`0 0 ${svgW} ${svgH}`}
        className="mx-auto max-w-full"
        style={{ minWidth: Math.min(svgW, 360), height: "auto", maxHeight: 460 }}
      >
        <defs>
          <marker id="mmd-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
            <path d="M 0 1 L 10 5 L 0 9 z" className="fill-muted-foreground" />
          </marker>
        </defs>
        {edges.map((e, idx) => {
          const a = pos.get(e.from);
          const b = pos.get(e.to);
          if (!a || !b) return null;
          const x1 = horizontal ? (reverse ? a.x : a.x + nodeW) : a.x + nodeW / 2;
          const y1 = horizontal ? a.y + nodeH / 2 : (reverse ? a.y : a.y + nodeH);
          const x2 = horizontal ? (reverse ? b.x + nodeW : b.x) : b.x + nodeW / 2;
          const y2 = horizontal ? b.y + nodeH / 2 : (reverse ? b.y + nodeH : b.y);
          const mx = (x1 + x2) / 2;
          const my = (y1 + y2) / 2;
          const d = horizontal
            ? `M ${x1} ${y1} C ${mx} ${y1}, ${mx} ${y2}, ${x2} ${y2}`
            : `M ${x1} ${y1} C ${x1} ${my}, ${x2} ${my}, ${x2} ${y2}`;
          return (
            <g key={`${e.from}-${e.to}-${idx}`}>
              <path
                d={d}
                fill="none"
                className="stroke-muted-foreground"
                strokeWidth={e.thick ? 2.5 : 1.5}
                strokeDasharray={e.dashed ? "5 4" : undefined}
                markerEnd="url(#mmd-arrow)"
              />
              {e.label && (
                <g transform={`translate(${mx}, ${my})`}>
                  <rect x={-Math.min(70, e.label.length * 3.5 + 8)} y={-10} width={Math.min(140, e.label.length * 7 + 16)} height={20} rx={4} className="fill-background stroke-border" />
                  <text textAnchor="middle" dominantBaseline="central" className="fill-foreground text-[10px]">
                    {e.label.slice(0, 22)}
                  </text>
                </g>
              )}
            </g>
          );
        })}
        {nodes.map((n) => {
          const p = pos.get(n.id);
          if (!p) return null;
          const cx = p.x + nodeW / 2;
          const cy = p.y + nodeH / 2;
          const rx = n.shape === "round" || n.shape === "pill" || n.shape === "circle" ? 18 : 6;
          return (
            <g key={n.id}>
              {n.shape === "diamond" ? (
                <polygon
                  points={`${cx},${p.y - 4} ${p.x + nodeW + 4},${cy} ${cx},${p.y + nodeH + 4} ${p.x - 4},${cy}`}
                  className="fill-muted/70 stroke-primary/70"
                  strokeWidth={1.5}
                />
              ) : (
                <rect x={p.x} y={p.y} width={nodeW} height={nodeH} rx={rx} className="fill-muted/70 stroke-primary/70" strokeWidth={1.5} />
              )}
              <text x={cx} y={cy} textAnchor="middle" dominantBaseline="central" className="fill-foreground text-[11px] font-medium">
                {n.label.length > 21 ? `${n.label.slice(0, 19)}…` : n.label}
              </text>
            </g>
          );
        })}
      </svg>
    </div>
  );
}

function SequenceSvg({ lines }: { lines: string[] }) {
  const participants: string[] = [];
  const addP = (name: string) => {
    const clean = name.trim();
    if (clean && !participants.includes(clean)) participants.push(clean);
  };
  const msgs: Array<{ from: string; to: string; label: string; dashed: boolean }> = [];

  for (let i = 1; i < lines.length; i++) {
    const line = lines[i].trim();
    if (!line || line.startsWith("%%")) continue;
    const pMatch = line.match(/^(?:participant|actor)\s+([A-Za-z0-9_.-]+)(?:\s+as\s+(.+))?$/i);
    if (pMatch) {
      addP(pMatch[1]);
      continue;
    }
    const mMatch = line.match(/^([A-Za-z0-9_.-]+)\s*(-->>|->>|-->|->)\s*([A-Za-z0-9_.-]+)\s*:\s*(.*)$/);
    if (mMatch) {
      addP(mMatch[1]);
      addP(mMatch[3]);
      msgs.push({ from: mMatch[1], to: mMatch[3], dashed: mMatch[2].startsWith("--"), label: mMatch[4].trim() });
    }
  }
  if (participants.length === 0) {
    return <pre className="overflow-x-auto rounded border border-border bg-muted/40 p-3 text-xs">{lines.join("\n")}</pre>;
  }

  const colW = 150;
  const padX = 24;
  const boxH = 34;
  const rowH = 42;
  const svgW = padX * 2 + participants.length * colW;
  const svgH = 70 + Math.max(1, msgs.length) * rowH + 30;
  const centerX = (name: string) => padX + participants.indexOf(name) * colW + colW / 2;

  return (
    <div className="my-3 overflow-x-auto rounded-lg border border-border bg-card/60 p-3">
      <svg role="img" aria-label="Mermaid sequence diagram" viewBox={`0 0 ${svgW} ${svgH}`} className="mx-auto max-w-full" style={{ height: "auto" }}>
        <defs>
          <marker id="seq-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
            <path d="M 0 1 L 10 5 L 0 9 z" className="fill-muted-foreground" />
          </marker>
        </defs>
        {participants.map((p) => {
          const cx = centerX(p);
          return (
            <g key={p}>
              <rect x={cx - 56} y={12} width={112} height={boxH} rx={6} className="fill-muted/70 stroke-primary/70" strokeWidth={1.5} />
              <text x={cx} y={12 + boxH / 2} textAnchor="middle" dominantBaseline="central" className="fill-foreground text-[11px] font-medium">
                {p}
              </text>
              <line x1={cx} y1={12 + boxH} x2={cx} y2={svgH - 16} className="stroke-border" strokeDasharray="4 4" />
            </g>
          );
        })}
        {msgs.map((m, idx) => {
          const x1 = centerX(m.from);
          const x2 = centerX(m.to);
          const y = 76 + idx * rowH;
          return (
            <g key={idx}>
              <line x1={x1} y1={y} x2={x2} y2={y} className="stroke-muted-foreground" strokeWidth={1.5} strokeDasharray={m.dashed ? "5 4" : undefined} markerEnd="url(#seq-arrow)" />
              {m.label && (
                <text x={(x1 + x2) / 2} y={y - 8} textAnchor="middle" className="fill-foreground text-[10px]">
                  {m.label.slice(0, 32)}
                </text>
              )}
            </g>
          );
        })}
      </svg>
    </div>
  );
}

export function IdeMermaidView({ code }: { code: string }) {
  const lines = code.replace(/\r\n/g, "\n").split("\n").filter((l) => l.trim() !== "");
  const header = (lines[0] ?? "").trim().toLowerCase();
  if (header.startsWith("flowchart") || header.startsWith("graph") || header.startsWith("statediagram")) {
    return <FlowchartSvg lines={lines} />;
  }
  if (header.startsWith("sequencediagram")) {
    return <SequenceSvg lines={lines} />;
  }
  return (
    <div className="my-3 rounded-lg border border-border bg-muted/30 p-3">
      <div className="mb-1.5 text-[11px] font-medium text-muted-foreground">Mermaid source</div>
      <pre className="overflow-x-auto font-mono text-xs text-foreground">{code}</pre>
    </div>
  );
}
