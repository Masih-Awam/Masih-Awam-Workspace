import { useState, type CSSProperties, type ReactNode } from "react";
import { AlertCircle, AlertTriangle, CheckCircle2, ChevronLeft, ChevronRight, GripHorizontal, GripVertical, Info, Loader2, MoreHorizontal, Search, X } from "lucide-react";
import { buttonVariants, cn, parseChartData, parseStringList, stripAxisClasses, toastVariants } from "./ui-utils";

export function ChartRuntime({
  props,
  className,
  listData,
}: {
  props: Record<string, string>;
  className: string;
  listData?: unknown[];
}) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const labelKey = props.labelField || "label";
  const valueKey = props.valueField || "value";
  const pts =
    listData && listData.length > 0 && typeof listData[0] === "object" && listData[0] !== null
      ? listData.map((item, idx) => {
          const obj = item as Record<string, unknown>;
          return { label: String(obj[labelKey] ?? idx + 1), value: Number(obj[valueKey]) || 0 };
        })
      : parseChartData(props.data);
  const absMax = Math.max(1, ...pts.map((p) => Math.abs(p.value)));
  const minVal = Math.min(0, ...pts.map((p) => p.value));
  const maxVal = Math.max(1, ...pts.map((p) => p.value));
  const span = Math.max(1, maxVal - minVal);
  const hasNegative = pts.some((p) => p.value < 0);
  const totalVal = Math.max(1, pts.reduce((sum, p) => sum + Math.max(0, p.value), 0));
  const chartType = props.chartType || "bar";
  const hovered = hoverIdx !== null ? pts[hoverIdx] : undefined;
  const sliceFills = ["fill-primary", "fill-primary/80", "fill-primary/60", "fill-primary/40", "fill-primary/25"];

  return (
    <div data-slot="card" data-chart-type={chartType} className={cn("flex flex-col gap-3 rounded-lg border border-border bg-card p-4 text-card-foreground shadow-xs", className)}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-semibold">{props.title || "Monthly Revenue"}</span>
        <div className="flex items-center gap-2">
          {hasNegative && chartType === "bar" && (
            <span className="flex items-center gap-2 text-[11px] text-muted-foreground">
              <span className="inline-flex items-center gap-1"><span className="size-2 rounded-xs bg-primary" />+</span>
              <span className="inline-flex items-center gap-1"><span className="size-2 rounded-xs bg-destructive" />-</span>
            </span>
          )}
          {hovered && (
            <span className="rounded bg-muted px-2 py-0.5 text-xs font-medium tabular-nums text-foreground">
              {hovered.label}: {hovered.value}
            </span>
          )}
        </div>
      </div>
      {chartType === "pie" || chartType === "donut" ? (
        <div className="flex items-center justify-center gap-6 py-1">
          <svg viewBox="0 0 120 120" className="size-32 shrink-0">
            {pts.reduce<{ acc: number; nodes: ReactNode[] }>(
              (state, pt, idx) => {
                const frac = Math.max(0, pt.value) / totalVal;
                const startAngle = state.acc * Math.PI * 2 - Math.PI / 2;
                const endAngle = (state.acc + frac) * Math.PI * 2 - Math.PI / 2;
                const largeArc = frac > 0.5 ? 1 : 0;
                const rOuter = 54;
                const rInner = chartType === "donut" ? 30 : 0;
                const x1 = 60 + rOuter * Math.cos(startAngle);
                const y1 = 60 + rOuter * Math.sin(startAngle);
                const x2 = 60 + rOuter * Math.cos(endAngle);
                const y2 = 60 + rOuter * Math.sin(endAngle);
                const d =
                  rInner > 0
                    ? `M ${60 + rInner * Math.cos(startAngle)} ${60 + rInner * Math.sin(startAngle)} L ${x1} ${y1} A ${rOuter} ${rOuter} 0 ${largeArc} 1 ${x2} ${y2} L ${60 + rInner * Math.cos(endAngle)} ${60 + rInner * Math.sin(endAngle)} A ${rInner} ${rInner} 0 ${largeArc} 0 ${60 + rInner * Math.cos(startAngle)} ${60 + rInner * Math.sin(startAngle)} Z`
                    : `M 60 60 L ${x1} ${y1} A ${rOuter} ${rOuter} 0 ${largeArc} 1 ${x2} ${y2} Z`;
                state.nodes.push(
                  <path
                    key={`${pt.label}-${idx}`}
                    d={d}
                    className={cn("cursor-pointer stroke-background stroke-1 transition-opacity hover:opacity-80", sliceFills[idx % sliceFills.length])}
                    onMouseEnter={() => setHoverIdx(idx)}
                    onMouseLeave={() => setHoverIdx(null)}
                  />,
                );
                return { acc: state.acc + frac, nodes: state.nodes };
              },
              { acc: 0, nodes: [] },
            ).nodes}
          </svg>
          <div className="grid gap-1 text-xs">
            {pts.map((pt, idx) => (
              <div key={`${pt.label}-${idx}`} className="flex items-center gap-2">
                <span className={cn("size-2.5 rounded-xs", sliceFills[idx % sliceFills.length].replace("fill-", "bg-"))} />
                <span className="text-muted-foreground">{pt.label}</span>
                <span className="font-medium tabular-nums text-foreground">{pt.value}</span>
              </div>
            ))}
          </div>
        </div>
      ) : chartType === "bar" ? (
        <div className="relative flex h-40 items-end gap-2.5 border-b border-border/80 pt-5">
          <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 top-5 bottom-6 flex flex-col justify-between">
            <span className="border-b border-dashed border-border/50" />
            <span className="border-b border-dashed border-border/50" />
          </div>
          {pts.map((pt, idx) => {
            const pct = Math.max(8, Math.round((Math.abs(pt.value) / absMax) * 100));
            const neg = pt.value < 0;
            return (
              <div
                key={`${pt.label}-${idx}`}
                onMouseEnter={() => setHoverIdx(idx)}
                onMouseLeave={() => setHoverIdx(null)}
                className="relative z-10 flex flex-1 flex-col items-center gap-1"
              >
                <span className={cn("text-[11px] font-medium tabular-nums", neg ? "text-destructive" : "text-foreground")}>{pt.value.toLocaleString()}</span>
                <div className="flex w-full shrink-0 items-end justify-center" style={{ height: "96px" }}>
                  <div
                    className="w-full max-w-10 rounded-t-md transition-opacity hover:opacity-85"
                    style={{ height: `${pct}%`, backgroundColor: neg ? "var(--destructive)" : "var(--primary)" }}
                  />
                </div>
                <span className="truncate text-[11px] text-muted-foreground">{pt.label}</span>
              </div>
            );
          })}
        </div>
      ) : (
        <div className="grid gap-1">
          <svg viewBox="0 0 300 100" className="h-28 w-full overflow-visible">
            <line x1="10" y1="25" x2="290" y2="25" className="stroke-border/60" strokeDasharray="2 3" />
            <line x1="10" y1="58" x2="290" y2="58" className="stroke-border/60" strokeDasharray="2 3" />
            {(() => {
              const coords = pts.map((pt, idx) => {
                const x = pts.length <= 1 ? 150 : (idx / (pts.length - 1)) * 280 + 10;
                const y = 88 - ((pt.value - minVal) / span) * 72;
                return { x, y, pt, idx };
              });
              const linePoints = coords.map((c) => `${c.x},${c.y}`).join(" ");
              const areaPoints = `10,95 ${linePoints} 290,95`;
              return (
                <>
                  {chartType === "area" && <polygon points={areaPoints} className="fill-primary/20" />}
                  <polyline points={linePoints} className="fill-none stroke-primary" strokeWidth={2.5} strokeLinejoin="round" />
                  {coords.map((c) => (
                    <circle
                      key={c.idx}
                      cx={c.x}
                      cy={c.y}
                      r={hoverIdx === c.idx ? 5 : 3.5}
                      className="cursor-pointer fill-primary"
                      onMouseEnter={() => setHoverIdx(c.idx)}
                      onMouseLeave={() => setHoverIdx(null)}
                    />
                  ))}
                </>
              );
            })()}
          </svg>
          <div className="flex justify-between px-1 text-[11px] text-muted-foreground">
            {pts.map((pt, idx) => (
              <span key={`${pt.label}-${idx}`}>{pt.label}</span>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

export function CommandRuntime({
  props,
  className,
  isEdit = false,
  onAction,
}: {
  props: Record<string, string>;
  className: string;
  isEdit?: boolean;
  onAction?: () => void;
}) {
  const [query, setQuery] = useState("");
  const items = parseStringList(props.items, ["Calendar", "Search Emoji", "Calculator", "Profile", "Billing"]);
  const filtered = items.filter((item) => item.toLowerCase().includes(query.toLowerCase()));
  return (
    <div data-slot="card" className={cn("flex w-full flex-col overflow-hidden rounded-lg border border-border bg-popover text-popover-foreground shadow-md", className)}>
      <div className="flex items-center gap-2 border-b border-border px-3 py-2">
        <Search className="size-4 shrink-0 text-muted-foreground" />
        <input
          type="text"
          data-slot="input"
          readOnly={isEdit}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={props.placeholder || "Type a command or search..."}
          className="h-6 w-full bg-transparent text-sm text-foreground placeholder:text-muted-foreground outline-none"
        />
      </div>
      <div className="grid gap-0.5 p-2 text-sm">
        <div className="px-2 py-1 text-xs font-medium text-muted-foreground">Suggestions</div>
        {filtered.length === 0 ? (
          <div className="px-2 py-3 text-center text-xs text-muted-foreground">No results found.</div>
        ) : (
          filtered.map((item) => (
            <button
              key={item}
              type="button"
              disabled={isEdit}
              onClick={() => onAction?.()}
              className="rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent hover:text-accent-foreground"
            >
              {item}
            </button>
          ))
        )}
      </div>
    </div>
  );
}

export function CarouselRuntime({
  props,
  className,
  isEdit = false,
  children,
  hasChildren,
}: {
  props: Record<string, string>;
  className: string;
  isEdit?: boolean;
  children: ReactNode;
  hasChildren: boolean;
}) {
  const [slide, setSlide] = useState(0);
  const slides = ["Slide 1", "Slide 2", "Slide 3", "Slide 4"];
  const vertical = props.orientation === "vertical";
  const loop = props.loop !== "false";
  const showDots = props.showDots === "true";
  const atStart = !loop && slide <= 0;
  const atEnd = !loop && slide >= slides.length - 1;
  return (
    <div data-slot="card" data-loop={loop ? "true" : "false"} className={cn("flex flex-col gap-2 rounded-lg border border-border bg-card p-4 text-card-foreground", className)}>
      <div className={cn("flex items-center gap-2", vertical && "flex-col")}>
        <button
          type="button"
          data-slot="button"
          data-variant="outline"
          disabled={isEdit || atStart}
          onClick={() => setSlide((s) => (loop ? (s - 1 + slides.length) % slides.length : Math.max(0, s - 1)))}
          className={buttonVariants({ variant: "outline", size: "icon" })}
          aria-label="Previous slide"
        >
          <ChevronLeft className="size-4" />
        </button>
        <div className="flex-1 overflow-hidden">
          {hasChildren ? (
            <div className="grid gap-3">{children}</div>
          ) : (
            <div className="grid grid-cols-3 gap-3">
              {[0, 1, 2].map((offset) => {
                const idx = (slide + offset) % slides.length;
                return (
                  <div key={idx} className="flex aspect-square items-center justify-center rounded-md border border-border bg-muted/40 text-sm font-semibold">
                    {slides[idx]}
                  </div>
                );
              })}
            </div>
          )}
        </div>
        <button
          type="button"
          data-slot="button"
          data-variant="outline"
          disabled={isEdit || atEnd}
          onClick={() => setSlide((s) => (loop ? (s + 1) % slides.length : Math.min(slides.length - 1, s + 1)))}
          className={buttonVariants({ variant: "outline", size: "icon" })}
          aria-label="Next slide"
        >
          <ChevronRight className="size-4" />
        </button>
      </div>
      {showDots && (
        <div className="flex items-center justify-center gap-1.5 pt-1" data-slot="carousel-dots">
          {slides.map((_, idx) => (
            <button
              key={idx}
              type="button"
              disabled={isEdit}
              aria-label={`Go to slide ${idx + 1}`}
              onClick={() => setSlide(idx)}
              className={cn("size-2 rounded-full transition-colors", idx === slide ? "bg-primary" : "bg-muted-foreground/30")}
            />
          ))}
        </div>
      )}
    </div>
  );
}

export function PaginationRuntime({
  props,
  className,
  isEdit = false,
  currentValue,
  onSelectPage,
}: {
  props: Record<string, string>;
  className: string;
  isEdit?: boolean;
  currentValue?: string;
  onSelectPage: (page: number) => void;
}) {
  const total = Math.max(1, Number(props.totalPages ?? 5) || 5);
  const [localPage, setLocalPage] = useState(Math.max(1, Number(props.page ?? 1) || 1));
  const active = Math.min(total, Math.max(1, Number(currentValue || localPage) || 1));
  const btnSize = props.size === "sm" ? "sm" : "default";
  const go = (p: number) => {
    if (isEdit) return;
    const clamped = Math.min(total, Math.max(1, p));
    setLocalPage(clamped);
    onSelectPage(clamped);
  };
  const pages: Array<number | "ellipsis-left" | "ellipsis-right"> = (() => {
    if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1);
    const out: Array<number | "ellipsis-left" | "ellipsis-right"> = [1];
    if (active > 3) out.push("ellipsis-left");
    const start = Math.max(2, active - 1);
    const end = Math.min(total - 1, active + 1);
    for (let p = start; p <= end; p++) out.push(p);
    if (active < total - 2) out.push("ellipsis-right");
    out.push(total);
    return out;
  })();
  return (
    <nav aria-label="Pagination" data-size={btnSize} className={cn("flex w-full items-center justify-center gap-1", className)}>
      <button type="button" data-slot="button" data-variant="ghost" disabled={isEdit || active <= 1} onClick={() => go(active - 1)} className={buttonVariants({ variant: "ghost", size: btnSize })}>
        <ChevronLeft className="size-4" /> Previous
      </button>
      {pages.map((entry) =>
        typeof entry === "number" ? (
          <button key={entry} type="button" data-slot="button" data-variant={entry === active ? "outline" : "ghost"} disabled={isEdit} onClick={() => go(entry)} className={buttonVariants({ variant: entry === active ? "outline" : "ghost", size: btnSize })}>
            {entry}
          </button>
        ) : (
          <span key={entry} aria-hidden="true" data-slot="pagination-ellipsis" className="inline-flex size-9 items-center justify-center text-muted-foreground">
            <MoreHorizontal className="size-4" />
          </span>
        ),
      )}
      <button type="button" data-slot="button" data-variant="ghost" disabled={isEdit || active >= total} onClick={() => go(active + 1)} className={buttonVariants({ variant: "ghost", size: btnSize })}>
        Next <ChevronRight className="size-4" />
      </button>
    </nav>
  );
}

export function ResizableRuntime({
  props,
  className,
  isEdit = false,
  children,
  hasChildren,
}: {
  props: Record<string, string>;
  className: string;
  isEdit?: boolean;
  children: ReactNode;
  hasChildren: boolean;
}) {
  const [pct, setPct] = useState(50);
  const vertical = props.orientation === "vertical";
  const withHandle = props.withHandle !== "false";
  if (hasChildren) {
    return (
      <div
        data-slot="card"
        data-orientation={vertical ? "vertical" : "horizontal"}
        className={
          vertical
            ? cn(stripAxisClasses(className), "flex w-full flex-col divide-y divide-border overflow-hidden [&>*]:border-r-0")
            : className
        }
      >
        {children}
      </div>
    );
  }
  return (
    <div
      data-slot="card"
      data-orientation={vertical ? "vertical" : "horizontal"}
      className={cn(
        "flex w-full overflow-hidden rounded-lg border border-border bg-card text-card-foreground",
        vertical ? "h-56 flex-col" : "min-h-36 flex-row",
        className,
      )}
    >
      <div className="flex items-center justify-center p-4 text-sm font-semibold" style={vertical ? { height: `${pct}%` } : { width: `${pct}%` }}>
        One ({pct}%)
      </div>
      <button
        type="button"
        disabled={isEdit}
        aria-label="Resize panels"
        onClick={() => setPct((p) => (p >= 70 ? 30 : p + 10))}
        className={
          vertical
            ? "flex h-2 w-full cursor-row-resize items-center justify-center border-y border-border bg-muted/50 hover:bg-accent"
            : "flex w-2 cursor-col-resize items-center justify-center border-x border-border bg-muted/50 hover:bg-accent"
        }
      >
        {withHandle && (vertical ? <GripHorizontal className="size-3 text-muted-foreground" /> : <GripVertical className="size-3 text-muted-foreground" />)}
      </button>
      <div className="flex flex-1 items-center justify-center p-4 text-sm font-semibold">
        Two ({100 - pct}%)
      </div>
    </div>
  );
}

export function ToastRuntime({
  props,
  className,
  isEdit = false,
  onAction,
}: {
  props: Record<string, string>;
  className: string;
  isEdit?: boolean;
  onAction?: () => void;
}) {
  const [dismissed, setDismissed] = useState(false);
  if (!isEdit && dismissed) return null;
  const variant = (props.variant || "default") as "default" | "success" | "info" | "warning" | "error" | "loading";
  const position = props.position || "bottom-right";
  const dismissible = props.dismissible !== "false";
  const icon =
    variant === "success" ? (
      <CheckCircle2 className="size-4 shrink-0" />
    ) : variant === "info" ? (
      <Info className="size-4 shrink-0" />
    ) : variant === "warning" ? (
      <AlertTriangle className="size-4 shrink-0" />
    ) : variant === "error" ? (
      <AlertCircle className="size-4 shrink-0" />
    ) : variant === "loading" ? (
      <Loader2 className="size-4 shrink-0 animate-spin" />
    ) : null;

  return (
    <div
      data-slot="popover"
      role="status"
      data-variant={variant}
      data-position={position}
      className={cn(toastVariants({ variant }), className)}
    >
      <div className="flex items-start gap-2.5">
        {icon && <span className="mt-0.5">{icon}</span>}
        <div className="grid gap-0.5">
          <div className="font-semibold">{props.title || "Event has been created"}</div>
          <div className="text-xs text-muted-foreground">{props.description || "Sunday, December 03, 2023 at 9:00 AM"}</div>
        </div>
      </div>
      <div className="flex items-center gap-1.5">
        <button type="button" data-slot="button" data-variant="outline" className={buttonVariants({ variant: "outline", size: "sm" })} onClick={() => !isEdit && onAction?.()}>
          {props.triggerLabel || "Undo"}
        </button>
        {dismissible && !isEdit && (
          <button type="button" aria-label="Dismiss notification" onClick={() => setDismissed(true)} className="rounded p-1 opacity-70 hover:opacity-100">
            <X className="size-3.5" />
          </button>
        )}
      </div>
    </div>
  );
}

export function RuntimeLazyImage({
  domId,
  motion,
  style,
  src,
  alt,
  eager,
  className,
}: {
  domId?: string;
  motion?: string;
  style?: CSSProperties;
  src: string;
  alt: string;
  eager?: boolean;
  className: string;
}) {
  const [loadedSrc, setLoadedSrc] = useState("");
  const loaded = Boolean(src) && loadedSrc === src;

  const hasObjectFit = /\bobject-(?:contain|cover|fill|none|scale-down)\b/.test(className);
  return (
    <span
      id={domId || undefined}
      data-motion={motion || undefined}
      style={style}
      className={cn("relative inline-block overflow-hidden", className)}
    >
      {!loaded && (
        <span aria-hidden="true" data-slot="image-skeleton" className="pointer-events-none absolute inset-0 animate-pulse bg-muted" />
      )}
      <img
        key={src}
        src={src}
        alt={alt}
        loading={eager ? "eager" : "lazy"}
        decoding="async"
        onLoad={() => setLoadedSrc(src)}
        onError={() => setLoadedSrc(src)}
        className={cn(
          "block h-full w-full transition-opacity duration-300",
          hasObjectFit ? "" : "object-cover",
          loaded ? "opacity-100" : "opacity-0",
        )}
      />
    </span>
  );
}
