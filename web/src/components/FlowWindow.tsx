import { useEffect, useState } from "react";
import { ArrowUp, Check, Plus } from "lucide-react";
import { cn } from "@/lib/utils";

const PROMPT = "Build an invoice portal. Customers see their invoices, and finance approves anything over $5,000.";
const TASKS = ["Data model: Customer, Invoice", "Flow: ApproveInvoice", "Screen: InvoiceList"];

type Tok = readonly [string, "k" | "s" | ""];
const CODE: readonly (readonly Tok[])[] = [
  [["import", "k"], [" { invoices } ", ""], ["from", "k"], [' "./data";', "s"]],
  [["import", "k"], [" { requireRole } ", ""], ["from", "k"], [' "./auth";', "s"]],
  [],
  [["export async function", "k"], [" approveInvoice(id: string) {", ""]],
  [["  const", "k"], [" inv = ", ""], ["await", "k"], [" invoices.get(id);", ""]],
  [["  if", "k"], [" (inv.total > 5_000) {", ""]],
  [["    await", "k"], [" requireRole(", ""], ['"finance"', "s"], [");", ""]],
  [["  }", ""]],
  [["  return", "k"], [" invoices.update(id, { status: ", ""], ['"approved"', "s"], [" });", ""]],
  [["}", ""]],
  [],
  [["test", "k"], ['("finance approves invoices over $5,000", async () => {', ""]],
  [["  await", "k"], [' expect(approveInvoice("INV-1043"))', ""]],
  [["    .resolves.toMatchObject({ status: ", ""], ['"approved"', "s"], [" });", ""]],
  [["});", ""]],
];

type FlowNode = {
  kind: string;
  name: string;
  x: number;
  y: number;
  w?: number;
  hot?: boolean;
};
const STEP_MS = 320;
const FLOW_NODES: readonly FlowNode[] = [
  { kind: "Fetch data", name: "GetInvoice", x: 92, y: 64 },
  { kind: "Assign", name: "Status = Approved", x: 92, y: 264 },
  { kind: "Entity action", name: "UpdateInvoice", x: 92, y: 348 },
  { kind: "Server action", name: "CheckRole(Finance)", x: 330, y: 160, hot: true },
];
// Order of appearance along the flow: [node index | "start" | "if" | "end" | "entity"].
const FLOW_EDGES = [
  { d: "M 170 24 L 170 64", tip: [170, 64, "down"], t: 1 },
  { d: "M 170 108 L 170 148", tip: [170, 148, "down"], t: 3 },
  { d: "M 250 182 L 330 182", tip: [330, 182, "right"], t: 5, label: ["True", 282, 172] },
  { d: "M 170 216 L 170 264", tip: [170, 264, "down"], t: 5, label: ["False", 184, 244] },
  { d: "M 408 204 L 408 286 L 248 286", tip: [248, 286, "left"], t: 7 },
  { d: "M 170 308 L 170 348", tip: [170, 348, "down"], t: 8 },
  { d: "M 170 392 L 170 432", tip: [170, 432, "down"], t: 9 },
] as const;

function tipPoints(x: number, y: number, dir: string) {
  if (dir === "down") return `${x - 4},${y - 7} ${x + 4},${y - 7} ${x},${y}`;
  if (dir === "left") return `${x + 7},${y - 4} ${x + 7},${y + 4} ${x},${y}`;
  return `${x - 7},${y - 4} ${x - 7},${y + 4} ${x},${y}`;
}

const ENTITY_FIELDS = [
  ["Id", "Identifier"],
  ["Total", "Currency"],
  ["Status", "Text"],
] as const;

const FILES = ["prompt", "ApproveInvoice (Server Action)", "approve-invoice.ts", "invoice-portal.app"] as const;

function delay(play: boolean, ms: number) {
  return play ? { animationDelay: `${ms}ms` } : undefined;
}

function useTyped(text: string, play: boolean) {
  const [n, setN] = useState(0);
  useEffect(() => {
    if (!play) return;
    let i = 0;
    const id = window.setInterval(() => {
      i += 1;
      setN(i);
      if (i >= text.length) window.clearInterval(id);
    }, 30);
    return () => window.clearInterval(id);
  }, [play, text]);
  return play ? text.slice(0, n) : text;
}

function PromptView({ play }: { play: boolean }) {
  const typed = useTyped(PROMPT, play);
  const typing = play && typed.length < PROMPT.length;
  return (
    <div className="flex h-full flex-col justify-between">
      <div className="rounded-xl border border-line-strong bg-canvas p-4">
        <p className="min-h-[5.5rem] text-[15px] leading-relaxed">
          {typed}
          <span
            className={cn(
              "ml-0.5 inline-block h-4 w-0.5 translate-y-0.5 bg-accent",
              typing ? "" : "a-caret",
            )}
          />
        </p>
        <div className="mt-3 flex items-center justify-between">
          <span className="flex items-center gap-1.5 rounded-md border border-line px-2 py-1 text-xs text-muted">
            <Plus size={12} /> Attach requirements
          </span>
          <span className="flex size-8 items-center justify-center rounded-full bg-ink text-canvas">
            <ArrowUp size={15} />
          </span>
        </div>
      </div>

      <div className="mt-5">
        <p className={cn("mb-2 text-xs text-faint", play && "a-fade")} style={delay(play, 3300)}>
          Planner agent
        </p>
        <ul className="space-y-2">
          {TASKS.map((t, i) => (
            <li
              key={t}
              className={cn("flex items-center gap-2.5 text-sm", play && "a-fade")}
              style={delay(play, 3600 + i * 450)}
            >
              <Check size={14} className="text-accent" />
              {t}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

function ModelView({ play }: { play: boolean }) {
  const at = (t: number) => delay(play, t * STEP_MS);
  const fade = play ? "a-fade" : undefined;
  const stroke = "rgba(255,255,255,0.42)";
  return (
    <div className="flex h-full flex-col">
      <div className="min-h-0 flex-1 overflow-x-auto">
        <svg
          viewBox="43 0 490 460"
          className="h-full min-w-[480px] w-full"
          role="img"
          aria-label="ApproveInvoice server action flow: Start, fetch the invoice, check if the total is over 5,000, require the finance role when true, assign the approved status, update the invoice, end"
        >
          {FLOW_EDGES.map((e) => (
            <g key={e.d}>
              <path
                d={e.d}
                pathLength={1}
                fill="none"
                stroke={stroke}
                strokeWidth={1.5}
                className={play ? "a-draw" : undefined}
                style={{ strokeDasharray: 1, ...at(e.t) }}
              />
              <polygon
                points={tipPoints(e.tip[0], e.tip[1], e.tip[2])}
                fill={stroke}
                className={fade}
                style={at(e.t + 2)}
              />
              {"label" in e && (
                <text
                  x={e.label[1]}
                  y={e.label[2]}
                  fill="#d4d4d8"
                  fontSize={11}
                  className={fade}
                  style={at(e.t + 1)}
                >
                  {e.label[0]}
                </text>
              )}
            </g>
          ))}

          <g className={fade} style={at(0)}>
            <circle cx={170} cy={12} r={12} fill="#0a0a0b" stroke="#f4f4f5" strokeWidth={1.5} />
            <path d="M 166 7 L 175 12 L 166 17 Z" fill="#f4f4f5" />
            <text x={192} y={16} fill="#d4d4d8" fontSize={11}>
              Start
            </text>
          </g>

          {FLOW_NODES.map((n, i) => (
            <g key={n.name} className={fade} style={at([2, 8, 9, 6][i])}>
              <rect
                x={n.x}
                y={n.y}
                width={156}
                height={44}
                rx={7}
                fill="#111113"
                stroke={n.hot ? "#f59e0b" : stroke}
                strokeWidth={1.5}
              />
              <rect x={n.x} y={n.y + 7} width={3} height={30} rx={1.5} fill={n.hot ? "#f59e0b" : "#a1a1aa"} />
              <text x={n.x + 16} y={n.y + 18} fill="#a1a1aa" fontSize={10.5}>
                {n.kind}
              </text>
              <text x={n.x + 16} y={n.y + 34} fill="#f4f4f5" fontSize={12.5} fontWeight={600}>
                {n.name}
              </text>
            </g>
          ))}

          <g className={fade} style={at(4)}>
            <polygon
              points="170,148 250,182 170,216 90,182"
              fill="#111113"
              stroke="#f59e0b"
              strokeWidth={1.5}
              strokeLinejoin="round"
            />
            <text x={170} y={177} fill="#a1a1aa" fontSize={10.5} textAnchor="middle">
              If
            </text>
            <text x={170} y={193} fill="#f4f4f5" fontSize={11} fontWeight={600} textAnchor="middle">
              Total &gt; 5,000
            </text>
          </g>

          <g className={fade} style={at(10)}>
            <circle cx={170} cy={444} r={12} fill="#0a0a0b" stroke="#f4f4f5" strokeWidth={1.5} />
            <rect x={165} y={439} width={10} height={10} rx={1.5} fill="#f4f4f5" />
            <text x={192} y={448} fill="#d4d4d8" fontSize={11}>
              End
            </text>
          </g>

          <g className={fade} style={at(9)}>
            <rect x={300} y={352} width={186} height={92} rx={7} fill="#111113" stroke={stroke} strokeWidth={1.5} />
            <text x={314} y={371} fill="#a1a1aa" fontSize={10.5}>
              Entity
            </text>
            <text x={358} y={371} fill="#f4f4f5" fontSize={12} fontWeight={600}>
              Invoice
            </text>
            <line x1={300} y1={381} x2={486} y2={381} stroke={stroke} />
            {ENTITY_FIELDS.map(([f, t], i) => (
              <g key={f}>
                <text x={314} y={399 + i * 17} fill="#f4f4f5" fontSize={11}>
                  {f}
                </text>
                <text x={472} y={399 + i * 17} fill="#a1a1aa" fontSize={11} textAnchor="end">
                  {t}
                </text>
              </g>
            ))}
          </g>
        </svg>
      </div>
    </div>
  );
}

function CodeView({ play }: { play: boolean }) {
  return (
    <div className="flex h-full flex-col">
      <div className="mb-3 flex gap-1.5 text-xs">
        <span className="rounded-md bg-white/8 px-2.5 py-1 text-ink">approve-invoice.ts</span>
        <span className="rounded-md px-2.5 py-1 text-faint">invoice.ts</span>
        <span className="rounded-md px-2.5 py-1 text-faint">schema.sql</span>
      </div>
      <pre className="flex-1 overflow-x-auto font-mono text-[12.5px] leading-[1.75]">
        {CODE.map((toks, i) => (
          <div
            key={i}
            className={play ? "a-fade" : undefined}
            style={delay(play, i * 200)}
          >
            <span className="mr-4 inline-block w-4 text-right text-faint select-none">{i + 1}</span>
            {toks.map(([t, kind], j) => (
              <span
                key={j}
                className={kind === "k" ? "text-accent" : kind === "s" ? "text-ink" : "text-muted"}
              >
                {t}
              </span>
            ))}
            {" "}
          </div>
        ))}
      </pre>
      <p className={cn("mt-2 text-xs text-faint", play && "a-fade")} style={delay(play, 3900)}>
        Generated from the model. Code and tests.
      </p>
    </div>
  );
}

const LOG = [
  ["Build", "2.1s"],
  ["Test", "14 passed"],
  ["Deploy", "invoice-portal.app"],
] as const;

function ServeView({ play }: { play: boolean }) {
  const [approved, setApproved] = useState(!play);
  useEffect(() => {
    if (!play) return;
    const id = window.setTimeout(() => setApproved(true), 3600);
    return () => window.clearTimeout(id);
  }, [play]);
  return (
    <div className="flex h-full flex-col gap-4">
      <ul className="space-y-1.5 font-mono text-xs">
        {LOG.map(([s, v], i) => (
          <li
            key={s}
            className={cn("flex items-center gap-2.5", play && "a-fade")}
            style={delay(play, i * 600)}
          >
            <Check size={13} className="text-accent" />
            <span className="w-14">{s}</span>
            <span className="text-faint">{v}</span>
          </li>
        ))}
      </ul>

      <div
        className={cn("overflow-hidden rounded-lg border border-line bg-canvas", play && "a-fade")}
        style={delay(play, 1900)}
      >
        <div className="flex items-center gap-2 border-b border-line px-3 py-2 font-mono text-[11px] text-faint">
          invoice-portal.app
          <span className="ml-auto flex items-center gap-1.5 text-accent">
            <span className="size-1.5 rounded-full bg-accent motion-safe:animate-pulse" />
            Live
          </span>
        </div>
        <div className="p-4">
          <p className="mb-3 text-sm font-semibold">Invoices</p>
          {(
            [
              ["INV-1042", "$1,280", "Approved"],
              ["INV-1043", "$7,450", approved ? "Approved" : "Needs finance"],
              ["INV-1044", "$320", "Approved"],
              ["INV-1045", "$2,150", "Approved"],
              ["INV-1046", "$890", "Approved"],
            ] as const
          ).map(([id, amt, st]) => (
            <div
              key={id}
              className="flex items-center justify-between border-t border-line py-2.5 text-xs"
            >
              <span className="font-mono">{id}</span>
              <span className="text-muted">{amt}</span>
              <span
                className={cn(
                  "rounded px-2 py-0.5 transition-colors duration-500",
                  st === "Approved" ? "bg-accent/15 text-accent" : "bg-white/8 text-muted",
                )}
              >
                {st}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

export function FlowWindow({ step, play }: { step: number; play: boolean }) {
  const View = [PromptView, ModelView, CodeView, ServeView][step];
  return (
    <div className="flex h-full flex-col overflow-hidden rounded-xl border border-line-strong bg-surface shadow-2xl shadow-black/60">
      <div className="flex items-center gap-2 border-b border-line bg-surface-2 px-4 py-2.5">
        <span className="size-2.5 rounded-full bg-white/15" />
        <span className="size-2.5 rounded-full bg-white/15" />
        <span className="size-2.5 rounded-full bg-white/15" />
        <span className="ml-3 font-mono text-xs text-faint">{FILES[step]}</span>
      </div>
      <div className="min-h-0 flex-1 p-5">
        <View play={play} key={play ? "play" : "static"} />
      </div>
    </div>
  );
}
