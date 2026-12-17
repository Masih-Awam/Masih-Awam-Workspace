import { useStepProgress } from "@/lib/useStepProgress";

const EDGES = [
  { d: "M 185 40 L 185 72", hot: false, order: 1 },
  { d: "M 185 124 L 185 156", hot: false, order: 2 },
  {
    d: "M 267 194 C 306 194, 314 194, 352 194",
    hot: true,
    order: 3,
    pill: { text: "Yes", x: 310, y: 194, hot: true },
  },
  {
    d: "M 185 232 C 185 256, 185 268, 185 288",
    hot: false,
    order: 4,
    pill: { text: "No", x: 185, y: 258, hot: false },
  },
  {
    d: "M 434 222 C 434 282, 342 315, 272 315",
    hot: true,
    order: 4,
  },
  { d: "M 185 342 L 185 370", hot: false, order: 5 },
  { d: "M 185 424 L 185 452", hot: false, order: 7 },
] as const;

const PROCESS_NODES = [
  {
    tag: "LOAD",
    name: "GetInvoice",
    x: 100,
    y: 72,
    w: 170,
    h: 52,
    order: 1,
  },
  {
    tag: "APPROVAL",
    name: "RequireFinance",
    x: 352,
    y: 166,
    w: 164,
    h: 56,
    order: 3,
  },
  {
    tag: "UPDATE",
    name: "Status = Approved",
    x: 100,
    y: 288,
    w: 172,
    h: 54,
    order: 4,
  },
  {
    tag: "SAVE",
    name: "UpdateInvoice",
    x: 100,
    y: 370,
    w: 170,
    h: 54,
    order: 5,
  },
] as const;

const TABLE_FIELDS = [
  ["Invoice ID", "Unique ID"],
  ["Amount", "Currency"],
  ["Status", "Approval state"],
] as const;

const EXECUTION_LABELS = [
  "Running: Start · Submitted",
  "Running: Load GetInvoice",
  "Checking: Amount > $5,000",
  "Branching: Yes → RequireFinance",
  "Updating: Status = Approved",
  "Saving: UpdateInvoice",
  "Syncing: Invoice table",
  "Completed · Saved to Invoice",
] as const;

function nodeOpacity(order: number, step: number) {
  return step >= order ? 1 : 0.36;
}

export function ModernFlowchart({ play }: { play: boolean }) {
  const step = useStepProgress(7, 540, play);

  return (
    <div className="dot-grid-bg flex h-full flex-col justify-between overflow-x-auto rounded-2xl border border-white/[0.08] bg-canvas/70 p-2">
      <svg
        viewBox="48 0 492 492"
        className="min-h-0 flex-1 min-w-[460px] w-full"
        role="img"
        aria-label="ApproveInvoice visual workflow: Start, load invoice, check if amount is over 5,000, require Finance approval when yes, update status to approved, save record, end"
      >
        <defs>
          <marker
            id="arrow-muted"
            viewBox="0 0 10 10"
            refX="8"
            refY="5"
            markerWidth="5.5"
            markerHeight="5.5"
            orient="auto-start-reverse"
          >
            <path d="M 1 2 L 8 5 L 1 8 z" fill="#879891" />
          </marker>
          <marker
            id="arrow-mint"
            viewBox="0 0 10 10"
            refX="8"
            refY="5"
            markerWidth="5.5"
            markerHeight="5.5"
            orient="auto-start-reverse"
          >
            <path d="M 1 2 L 8 5 L 1 8 z" fill="#75E3B7" />
          </marker>
          <linearGradient id="node-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#0E1915" />
            <stop offset="100%" stopColor="#060B09" />
          </linearGradient>
          <linearGradient id="node-active-fill" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="#14382A" />
            <stop offset="100%" stopColor="#081611" />
          </linearGradient>
        </defs>

        {/* Smooth Bezier Edges */}
        {EDGES.map((edge) => {
          const reached = step >= edge.order;
          const active = reached && edge.hot;
          return (
            <g
              key={edge.d}
              style={{
                opacity: reached ? 1 : 0.28,
                transition: "opacity 320ms ease-out",
              }}
            >
              <path
                d={edge.d}
                fill="none"
                stroke={active ? "#75E3B7" : "rgba(166,180,174,0.55)"}
                strokeWidth={active ? 1.85 : 1.5}
                markerEnd={active ? "url(#arrow-mint)" : "url(#arrow-muted)"}
              />
              {active && (
                <path
                  d={edge.d}
                  fill="none"
                  stroke="#DDFCC5"
                  strokeOpacity={0.6}
                  strokeWidth={1.6}
                  strokeDasharray="4 8"
                  className={play ? "a-flow-dash" : undefined}
                />
              )}
              {"pill" in edge && (
                <g>
                  <rect
                    x={edge.pill.x - 19}
                    y={edge.pill.y - 10}
                    width={38}
                    height={20}
                    rx={10}
                    fill={edge.pill.hot && reached ? "#0D2B20" : "#0B1210"}
                    stroke={
                      edge.pill.hot && reached
                        ? "#75E3B7"
                        : "rgba(255,255,255,0.16)"
                    }
                    strokeWidth={1}
                  />
                  <text
                    x={edge.pill.x}
                    y={edge.pill.y + 3.5}
                    fill={edge.pill.hot && reached ? "#DDFCC5" : "#A6B4AE"}
                    fontSize={10}
                    fontWeight={600}
                    textAnchor="middle"
                  >
                    {edge.pill.text}
                  </text>
                </g>
              )}
            </g>
          );
        })}

        {/* Dashed relation line from UpdateInvoice -> Invoice Table */}
        <path
          d="M 270 397 C 304 397, 304 397, 336 397"
          fill="none"
          stroke={step >= 6 ? "#75E3B7" : "rgba(117,227,183,0.28)"}
          strokeWidth={step >= 6 ? 1.6 : 1.2}
          strokeDasharray="4 4"
          className={play && step >= 6 ? "a-flow-dash" : undefined}
        />

        {/* Start Terminator Pill */}
        <g style={{ opacity: 1 }}>
          <rect
            x={116}
            y={8}
            width={138}
            height={32}
            rx={16}
            fill={step === 0 ? "url(#node-active-fill)" : "url(#node-fill)"}
            stroke={step === 0 ? "#DDFCC5" : "rgba(117,227,183,0.5)"}
            strokeWidth={1.35}
          />
          <circle cx={134} cy={24} r={7} fill="#75E3B7" fillOpacity={0.22} />
          <path d="M 132 20.5 L 138 24 L 132 27.5 Z" fill="#75E3B7" />
          <text x={148} y={28} fill="#FFFFFF" fontSize={11.5} fontWeight={500}>
            Start · Submitted
          </text>
        </g>

        {/* Modern Process & Approval Nodes */}
        {PROCESS_NODES.map((n) => {
          const isCurrent = step === n.order;
          const isDone = step > n.order;
          return (
            <g
              key={n.name}
              style={{
                opacity: nodeOpacity(n.order, step),
                transition: "opacity 320ms ease-out",
              }}
            >
              <rect
                x={n.x}
                y={n.y}
                width={n.w}
                height={n.h}
                rx={12}
                fill={isCurrent ? "url(#node-active-fill)" : "url(#node-fill)"}
                stroke={
                  isCurrent
                    ? "#DDFCC5"
                    : isDone
                      ? "#75E3B7"
                      : "rgba(255,255,255,0.16)"
                }
                strokeWidth={isCurrent ? 1.65 : 1.3}
              />
              <circle
                cx={n.x + n.w / 2}
                cy={n.y}
                r={3}
                fill={step >= n.order ? "#75E3B7" : "#879891"}
              />
              <circle
                cx={n.x + n.w / 2}
                cy={n.y + n.h}
                r={3}
                fill={step >= n.order ? "#75E3B7" : "#879891"}
              />
              {isCurrent && (
                <circle cx={n.x + n.w - 14} cy={n.y + 15} r={3.5} fill="#DDFCC5" />
              )}
              <text
                x={n.x + 14}
                y={n.y + 19}
                fill={step >= n.order ? "#75E3B7" : "#879891"}
                fontSize={9.5}
                fontWeight={600}
                letterSpacing={0.8}
              >
                {n.tag}
              </text>
              <text
                x={n.x + 14}
                y={n.y + 39}
                fill="#FFFFFF"
                fontSize={12.5}
                fontWeight={600}
              >
                {n.name}
              </text>
            </g>
          );
        })}

        {/* Modernized Decision Diamond */}
        <g
          style={{
            opacity: nodeOpacity(2, step),
            transition: "opacity 320ms ease-out",
          }}
        >
          <polygon
            points="185,156 267,194 185,232 103,194"
            fill={step === 2 ? "url(#node-active-fill)" : "url(#node-fill)"}
            stroke={step === 2 ? "#DDFCC5" : "#75E3B7"}
            strokeWidth={step === 2 ? 1.8 : 1.45}
            strokeLinejoin="round"
          />
          <text
            x={185}
            y={189}
            fill="#75E3B7"
            fontSize={9.5}
            fontWeight={600}
            textAnchor="middle"
            letterSpacing={0.7}
          >
            CHECK
          </text>
          <text
            x={185}
            y={205}
            fill="#FFFFFF"
            fontSize={11.5}
            fontWeight={600}
            textAnchor="middle"
          >
            Amount &gt; $5,000
          </text>
        </g>

        {/* End Terminator Pill */}
        <g
          style={{
            opacity: nodeOpacity(7, step),
            transition: "opacity 320ms ease-out",
          }}
        >
          <rect
            x={124}
            y={452}
            width={122}
            height={30}
            rx={15}
            fill={step >= 7 ? "#113A2A" : "#0D2B20"}
            stroke={step >= 7 ? "#DDFCC5" : "rgba(117,227,183,0.45)"}
            strokeWidth={1.35}
          />
          <circle cx={142} cy={467} r={4} fill="#DDFCC5" />
          <text x={154} y={471} fill="#DDFCC5" fontSize={11.5} fontWeight={600}>
            Done · Saved
          </text>
        </g>

        {/* Connected Shared Data Table Card */}
        <g
          style={{
            opacity: nodeOpacity(6, step),
            transition: "opacity 320ms ease-out",
          }}
        >
          <rect
            x={336}
            y={352}
            width={186}
            height={102}
            rx={12}
            fill={step === 6 ? "url(#node-active-fill)" : "url(#node-fill)"}
            stroke={step >= 6 ? "#75E3B7" : "rgba(255,255,255,0.16)"}
            strokeWidth={step === 6 ? 1.65 : 1.25}
          />
          <text
            x={350}
            y={372}
            fill="#75E3B7"
            fontSize={9.5}
            fontWeight={600}
            letterSpacing={0.7}
          >
            TABLE
          </text>
          <text x={392} y={372} fill="#FFFFFF" fontSize={12} fontWeight={600}>
            Invoice
          </text>
          <line
            x1={336}
            y1={382}
            x2={522}
            y2={382}
            stroke="rgba(255,255,255,0.1)"
          />
          {TABLE_FIELDS.map(([f, t], i) => (
            <g key={f}>
              <text x={350} y={401 + i * 18} fill="#FFFFFF" fontSize={11}>
                {f}
              </text>
              <text
                x={508}
                y={401 + i * 18}
                fill={step >= 6 && i === 2 ? "#DDFCC5" : "#A6B4AE"}
                fontSize={10.5}
                textAnchor="end"
              >
                {t}
              </text>
            </g>
          ))}
        </g>
      </svg>

      {/* Live execution status strip */}
      <div className="mt-1 flex items-center justify-between border-t border-white/[0.06] px-3 pt-2 text-[11px]">
        <span className="font-mono text-mint">{EXECUTION_LABELS[step]}</span>
        <span className="font-mono text-faint tabular-nums">
          {step} / 7
        </span>
      </div>
    </div>
  );
}
