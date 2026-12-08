import { useState, type ReactNode } from "react";
import { ChevronLeft, ChevronRight, GripHorizontal, GripVertical, Search, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { buttonVariants, parseChartData, parseStringList, stripAxisClasses } from "./shadcn-utils";

export function ChartWidget({
  props,
  className,
  domEditProps,
  listData,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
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
  const maxVal = Math.max(1, ...pts.map((p) => p.value));
  const chartType = props.chartType || "bar";
  const hovered = hoverIdx !== null ? pts[hoverIdx] : undefined;

  return (
    <div {...domEditProps} className={cn("flex flex-col gap-3 rounded-lg border border-border bg-card p-4 text-card-foreground shadow-xs", className)}>
      <div className="flex items-center justify-between">
        <span className="text-sm font-semibold">{props.title || "Monthly Revenue"}</span>
        {hovered && (
          <span className="rounded bg-muted px-2 py-0.5 text-xs font-medium text-foreground">
            {hovered.label}: {hovered.value}
          </span>
        )}
      </div>
      {chartType === "bar" ? (
        <div className="flex h-36 items-end gap-2 pt-2">
          {pts.map((pt, idx) => (
            <div
              key={`${pt.label}-${idx}`}
              onMouseEnter={() => setHoverIdx(idx)}
              onMouseLeave={() => setHoverIdx(null)}
              className="flex flex-1 flex-col items-center gap-1.5"
            >
              <div className="flex h-28 w-full items-end">
                <div className="w-full rounded-t-sm bg-primary transition-opacity hover:opacity-80" style={{ height: `${Math.round((pt.value / maxVal) * 100)}%` }} />
              </div>
              <span className="text-[11px] text-muted-foreground">{pt.label}</span>
            </div>
          ))}
        </div>
      ) : (
        <div className="grid gap-1">
          <svg viewBox="0 0 300 100" className="h-28 w-full overflow-visible">
            {(() => {
              const coords = pts.map((pt, idx) => {
                const x = pts.length <= 1 ? 150 : (idx / (pts.length - 1)) * 280 + 10;
                const y = 90 - (pt.value / maxVal) * 75;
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

export function CommandWidget({
  props,
  className,
  domEditProps,
  isEdit,
  onAction,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  onAction?: () => void;
}) {
  const [query, setQuery] = useState("");
  const items = parseStringList(props.items, ["Calendar", "Search Emoji", "Calculator", "Profile", "Billing"]);
  const filtered = items.filter((item) => item.toLowerCase().includes(query.toLowerCase()));
  return (
    <div {...domEditProps} className={cn("flex w-full flex-col overflow-hidden rounded-lg border border-border bg-popover text-popover-foreground shadow-md", className)}>
      <div className="flex items-center gap-2 border-b border-border px-3 py-2">
        <Search className="size-4 shrink-0 text-muted-foreground" />
        <input
          type="text"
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

export function CarouselWidget({
  props,
  className,
  domEditProps,
  isEdit,
  children,
  hasChildren,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  children: ReactNode;
  hasChildren: boolean;
}) {
  const [slide, setSlide] = useState(0);
  const slides = ["Slide 1", "Slide 2", "Slide 3", "Slide 4"];
  const vertical = props.orientation === "vertical";
  return (
    <div {...domEditProps} className={cn("flex items-center gap-2 rounded-lg border border-border bg-card p-4 text-card-foreground", vertical && "flex-col", className)}>
      <button
        type="button"
        disabled={isEdit}
        onClick={() => setSlide((s) => (s - 1 + slides.length) % slides.length)}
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
        disabled={isEdit}
        onClick={() => setSlide((s) => (s + 1) % slides.length)}
        className={buttonVariants({ variant: "outline", size: "icon" })}
        aria-label="Next slide"
      >
        <ChevronRight className="size-4" />
      </button>
    </div>
  );
}

export function PaginationWidget({
  props,
  className,
  domEditProps,
  isEdit,
  currentValue,
  onSelectPage,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  currentValue?: string;
  onSelectPage: (page: number) => void;
}) {
  const total = Math.max(1, Number(props.totalPages ?? 5) || 5);
  const [localPage, setLocalPage] = useState(Math.max(1, Number(props.page ?? 1) || 1));
  const active = Math.min(total, Math.max(1, Number(currentValue || localPage) || 1));
  const go = (p: number) => {
    if (isEdit) return;
    const clamped = Math.min(total, Math.max(1, p));
    setLocalPage(clamped);
    onSelectPage(clamped);
  };
  return (
    <nav {...domEditProps} aria-label="Pagination" className={cn("flex w-full items-center justify-center gap-1", className)}>
      <button type="button" disabled={isEdit || active <= 1} onClick={() => go(active - 1)} className={buttonVariants({ variant: "ghost", size: "sm" })}>
        <ChevronLeft className="size-4" /> Previous
      </button>
      {Array.from({ length: total }, (_, i) => i + 1).map((p) => (
        <button key={p} type="button" disabled={isEdit} onClick={() => go(p)} className={buttonVariants({ variant: p === active ? "outline" : "ghost", size: "sm" })}>
          {p}
        </button>
      ))}
      <button type="button" disabled={isEdit || active >= total} onClick={() => go(active + 1)} className={buttonVariants({ variant: "ghost", size: "sm" })}>
        Next <ChevronRight className="size-4" />
      </button>
    </nav>
  );
}

export function ResizableWidget({
  props,
  className,
  domEditProps,
  isEdit,
  children,
  hasChildren,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  children: ReactNode;
  hasChildren: boolean;
}) {
  const [pct, setPct] = useState(50);
  const vertical = props.orientation === "vertical";
  if (hasChildren) {
    return (
      <div
        {...domEditProps}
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
      {...domEditProps}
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
        {vertical ? <GripHorizontal className="size-3 text-muted-foreground" /> : <GripVertical className="size-3 text-muted-foreground" />}
      </button>
      <div className="flex flex-1 items-center justify-center p-4 text-sm font-semibold">
        Two ({100 - pct}%)
      </div>
    </div>
  );
}

export function ToastWidget({
  props,
  className,
  domEditProps,
  isEdit,
  onAction,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  onAction?: () => void;
}) {
  const [dismissed, setDismissed] = useState(false);
  if (!isEdit && dismissed) return null;
  return (
    <div {...domEditProps} className={cn("flex items-center justify-between gap-4 rounded-lg border border-border bg-background px-4 py-3 text-sm text-foreground shadow-md", className)}>
      <div className="grid gap-0.5">
        <div className="font-semibold">{props.title || "Event has been created"}</div>
        <div className="text-xs text-muted-foreground">{props.description || "Sunday, December 03, 2023 at 9:00 AM"}</div>
      </div>
      <div className="flex items-center gap-1.5">
        <button type="button" className={buttonVariants({ variant: "outline", size: "sm" })} onClick={() => !isEdit && onAction?.()}>
          {props.triggerLabel || "Undo"}
        </button>
        {!isEdit && (
          <button type="button" aria-label="Dismiss notification" onClick={() => setDismissed(true)} className="rounded p-1 opacity-70 hover:opacity-100">
            <X className="size-3.5" />
          </button>
        )}
      </div>
    </div>
  );
}
