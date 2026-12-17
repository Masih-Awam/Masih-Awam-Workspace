import { useRef, useState, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { RotateCcw } from "lucide-react";
import type { BlockStyle, StyleSides, Viewport } from "@/domain/model";
import { responsiveSides, setResponsiveSides } from "@/domain/ui-styles";
import { cn } from "@/lib/utils";

type Side = "top" | "right" | "bottom" | "left";
type Area = "margin" | "padding";
type LinkMode = "single" | "axis" | "all";

function formatDisplayValue(raw: string | undefined): string {
  if (!raw) return "0";
  const trimmed = raw.trim();
  const pxMatch = /^(-?[\d.]+)px$/i.exec(trimmed);
  if (pxMatch) return pxMatch[1];
  return trimmed;
}

function normalizeSpacingInput(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  if (/^-?\d+(\.\d+)?$/.test(trimmed)) return `${trimmed}px`;
  return trimmed;
}

function parseNumericAndUnit(raw: string | undefined): { num: number; unit: string } {
  const current = raw?.trim() || "0px";
  const match = /^(-?[\d.]+)([a-z%]*)$/i.exec(current);
  if (!match) return { num: 0, unit: "px" };
  return { num: Number(match[1]) || 0, unit: match[2] || "px" };
}

function stepNumericValue(raw: string | undefined, delta: number, nonNegative: boolean): string {
  const { num, unit } = parseNumericAndUnit(raw);
  const next = nonNegative ? Math.max(0, num + delta) : num + delta;
  return `${next}${unit}`;
}

function SpacingSlot({
  area,
  side,
  value,
  isOverridden,
  className,
  onCommit,
}: {
  area: Area;
  side: Side;
  value: string | undefined;
  isOverridden: boolean;
  className?: string;
  onCommit: (next: string) => void;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const dragRef = useRef<{ startX: number; startNum: number; unit: string; moved: boolean } | null>(null);
  const wasDraggedRef = useRef(false);
  const nonNegative = area === "padding";

  const startEdit = () => {
    setDraft(formatDisplayValue(value));
    setEditing(true);
  };

  const commit = () => {
    setEditing(false);
    const normalized = normalizeSpacingInput(draft);
    if (normalized !== (value ?? "")) {
      onCommit(normalized);
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Enter") {
      event.preventDefault();
      commit();
    } else if (event.key === "Escape") {
      event.preventDefault();
      setEditing(false);
    } else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
      event.preventDefault();
      const step = event.shiftKey ? 10 : 1;
      const delta = event.key === "ArrowUp" ? step : -step;
      const next = stepNumericValue(normalizeSpacingInput(draft) || value, delta, nonNegative);
      setDraft(formatDisplayValue(next));
      onCommit(next);
    }
  };

  const onPointerDown = (event: ReactPointerEvent<HTMLButtonElement>) => {
    if (event.button !== 0) return;
    wasDraggedRef.current = false;
    const { num, unit } = parseNumericAndUnit(value);
    dragRef.current = { startX: event.clientX, startNum: num, unit, moved: false };
    event.currentTarget.setPointerCapture?.(event.pointerId);
  };

  const onPointerMove = (event: ReactPointerEvent<HTMLButtonElement>) => {
    const drag = dragRef.current;
    if (!drag) return;
    const dx = event.clientX - drag.startX;
    if (!drag.moved && Math.abs(dx) < 4) return;
    drag.moved = true;
    wasDraggedRef.current = true;
    const step = event.shiftKey ? 5 : 1;
    const delta = Math.round(dx / 2) * step;
    const nextNum = nonNegative ? Math.max(0, drag.startNum + delta) : drag.startNum + delta;
    onCommit(`${nextNum}${drag.unit}`);
  };

  const onPointerUp = (event: ReactPointerEvent<HTMLButtonElement>) => {
    dragRef.current = null;
    if (event.currentTarget.hasPointerCapture?.(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
  };

  if (editing) {
    return (
      <input
        autoFocus
        aria-label={`${area} ${side}`}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={onKeyDown}
        className={cn(
          "h-5 w-11 rounded border border-ring bg-background px-1 text-center font-mono text-[11px] tabular-nums text-foreground outline-none",
          className,
        )}
      />
    );
  }

  return (
    <button
      type="button"
      aria-label={`${area} ${side}`}
      title={`Click to edit or drag horizontally to scrub ${area} ${side} (${value || "0px"})`}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onClick={() => {
        if (wasDraggedRef.current) {
          wasDraggedRef.current = false;
          return;
        }
        startEdit();
      }}
      className={cn(
        "min-w-7 cursor-ew-resize rounded px-1 py-0.5 text-center font-mono text-[11px] tabular-nums transition-colors hover:bg-ring/15 hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
        isOverridden ? "font-semibold text-ring" : "text-foreground/85",
        className,
      )}
    >
      {formatDisplayValue(value)}
    </button>
  );
}

/**
 * Interactive Webflow-style CSS Box Model diagram for Margin (outer) and Padding (inner),
 * supporting Single, Axis (X·Y), and All-sides linking plus horizontal drag-scrubbing.
 */
export function SpacingBoxModel({
  style,
  defaultStyle,
  viewport,
  onChange,
}: {
  style: BlockStyle;
  defaultStyle: BlockStyle;
  viewport: Viewport;
  onChange: (next: BlockStyle) => void;
}) {
  const [linkMode, setLinkMode] = useState<LinkMode>("single");
  const effectiveMargin = { ...responsiveSides(defaultStyle.margin, viewport), ...responsiveSides(style.margin, viewport) };
  const effectivePadding = { ...responsiveSides(defaultStyle.padding, viewport), ...responsiveSides(style.padding, viewport) };
  const localMargin = style.margin?.[viewport] ?? {};
  const localPadding = style.padding?.[viewport] ?? {};

  const hasOverrides = Object.keys(localMargin).length > 0 || Object.keys(localPadding).length > 0;

  const setSide = (area: Area, side: Side, next: string) => {
    let patch: StyleSides;
    if (linkMode === "all") {
      patch = { top: next, right: next, bottom: next, left: next };
    } else if (linkMode === "axis") {
      patch = side === "left" || side === "right" ? { left: next, right: next } : { top: next, bottom: next };
    } else {
      patch = { [side]: next };
    }
    onChange({
      ...style,
      [area]: setResponsiveSides(style[area], viewport, patch),
    });
  };

  const resetAll = () => {
    onChange({
      ...style,
      margin: setResponsiveSides(style.margin, viewport, { top: "", right: "", bottom: "", left: "" }),
      padding: setResponsiveSides(style.padding, viewport, { top: "", right: "", bottom: "", left: "" }),
    });
  };

  return (
    <div className="relative select-none">
      {/* Link Mode & Reset bar */}
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <div role="group" aria-label="Spacing link mode" className="inline-flex rounded border border-border bg-secondary/50 p-0.5 text-[10px]">
          {(
            [
              { id: "single", short: "1", label: "Edit single side" },
              { id: "axis", short: "X·Y", label: "Link opposite sides" },
              { id: "all", short: "All", label: "Link all sides" },
            ] as const
          ).map((opt) => {
            const active = linkMode === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                aria-label={opt.label}
                aria-pressed={active}
                title={opt.label}
                onClick={() => setLinkMode(opt.id)}
                className={cn(
                  "rounded px-1.5 py-0.5 font-medium transition-colors",
                  active ? "bg-ring text-white dark:text-[#020202]" : "text-muted-foreground hover:text-foreground",
                )}
              >
                {opt.short}
              </button>
            );
          })}
        </div>
        {hasOverrides && (
          <button
            type="button"
            onClick={resetAll}
            title="Reset spacing overrides"
            aria-label="Reset spacing"
            className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            <RotateCcw className="size-2.5" /> Reset
          </button>
        )}
      </div>

      {/* Outer Margin Layer */}
      <div className="relative rounded-lg border border-border bg-secondary/75 p-2.5 shadow-[inset_0_1px_0_rgba(255,255,255,0.03)]">
        <span className="pointer-events-none absolute top-2 left-2.5 text-[10px] font-medium text-muted-foreground">
          Margin
        </span>

        <div className="flex justify-center pb-2">
          <SpacingSlot
            area="margin"
            side="top"
            value={effectiveMargin.top}
            isOverridden={localMargin.top !== undefined}
            onCommit={(v) => setSide("margin", "top", v)}
          />
        </div>

        <div className="flex items-center gap-2">
          <SpacingSlot
            area="margin"
            side="left"
            value={effectiveMargin.left}
            isOverridden={localMargin.left !== undefined}
            onCommit={(v) => setSide("margin", "left", v)}
          />

          {/* Inner Padding Layer */}
          <div className="relative flex-1 rounded-md border border-border bg-card/95 p-2.5">
            <span className="pointer-events-none absolute top-1.5 left-2.5 text-[10px] font-medium text-muted-foreground">
              Padding
            </span>

            <div className="flex justify-center pb-1.5">
              <SpacingSlot
                area="padding"
                side="top"
                value={effectivePadding.top}
                isOverridden={localPadding.top !== undefined}
                onCommit={(v) => setSide("padding", "top", v)}
              />
            </div>

            <div className="flex items-center justify-between gap-1.5">
              <SpacingSlot
                area="padding"
                side="left"
                value={effectivePadding.left}
                isOverridden={localPadding.left !== undefined}
                onCommit={(v) => setSide("padding", "left", v)}
              />
              <div
                aria-hidden="true"
                className="h-3.5 flex-1 rounded-xs border border-border/80 bg-secondary/60"
              />
              <SpacingSlot
                area="padding"
                side="right"
                value={effectivePadding.right}
                isOverridden={localPadding.right !== undefined}
                onCommit={(v) => setSide("padding", "right", v)}
              />
            </div>

            <div className="flex justify-center pt-1.5">
              <SpacingSlot
                area="padding"
                side="bottom"
                value={effectivePadding.bottom}
                isOverridden={localPadding.bottom !== undefined}
                onCommit={(v) => setSide("padding", "bottom", v)}
              />
            </div>
          </div>

          <SpacingSlot
            area="margin"
            side="right"
            value={effectiveMargin.right}
            isOverridden={localMargin.right !== undefined}
            onCommit={(v) => setSide("margin", "right", v)}
          />
        </div>

        <div className="flex justify-center pt-1.5">
          <SpacingSlot
            area="margin"
            side="bottom"
            value={effectiveMargin.bottom}
            isOverridden={localMargin.bottom !== undefined}
            onCommit={(v) => setSide("margin", "bottom", v)}
          />
        </div>
      </div>
    </div>
  );
}
