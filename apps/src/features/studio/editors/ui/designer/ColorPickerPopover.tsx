import { useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { Eye, Pipette, Plus, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import {
  clamp,
  computeContrastInfo,
  formatColorWithAlpha,
  hexToHsb,
  hsbToHex,
  hsbToRgb,
  parseColor,
  rgbToHex,
  rgbToHsb,
} from "./color-utils";

type ColorFormat = "HSB" | "HEX" | "RGB";

const CHECKERBOARD_STYLE = {
  backgroundImage:
    "linear-gradient(45deg, rgba(128,128,128,0.28) 25%, transparent 25%), " +
    "linear-gradient(-45deg, rgba(128,128,128,0.28) 25%, transparent 25%), " +
    "linear-gradient(45deg, transparent 75%, rgba(128,128,128,0.28) 75%), " +
    "linear-gradient(-45deg, transparent 75%, rgba(128,128,128,0.28) 75%)",
  backgroundSize: "8px 8px",
  backgroundPosition: "0 0, 0 4px, 4px -4px, -4px 0",
} as const;

/**
 * Floating Webflow-style color picker popover with 2D saturation/brightness pad, hue & alpha sliders,
 * HSB/HEX/RGB format switcher, WCAG contrast ratio badge, and saved swatches.
 */
export function ColorPickerPopover({
  label,
  value,
  inherited,
  contrastAgainst,
  presets,
  onChange,
  onReset,
}: {
  label: string;
  value: string;
  inherited?: string;
  contrastAgainst?: string;
  presets: readonly string[];
  onChange: (next: string) => void;
  onReset?: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [format, setFormat] = useState<ColorFormat>("HSB");
  const [localSaved, setLocalSaved] = useState<string[]>([]);
  const padRef = useRef<HTMLDivElement>(null);

  const effectiveRaw = value || inherited || "#292D32";
  const parsed = useMemo(() => parseColor(effectiveRaw), [effectiveRaw]);
  const activeHex = useMemo(() => (parsed ? rgbToHex(parsed.r, parsed.g, parsed.b) : "#292d32"), [parsed]);
  const alpha = parsed?.a ?? 100;
  const hsb = useMemo(() => hexToHsb(activeHex), [activeHex]);
  const rgb = useMemo(() => hsbToRgb(hsb.h, hsb.s, hsb.b), [hsb]);
  const pureHueHex = useMemo(() => hsbToHex(hsb.h, 100, 100), [hsb.h]);

  const swatches = useMemo(() => {
    const merged = [...presets, ...localSaved].filter((c) => /^#[0-9a-f]{3,8}$/i.test(c.trim()));
    return [...new Set(merged.map((c) => c.toLowerCase()))].slice(0, 12);
  }, [presets, localSaved]);

  const contrast = useMemo(() => computeContrastInfo(activeHex, contrastAgainst), [activeHex, contrastAgainst]);

  const commitHsb = (h: number, s: number, b: number, nextAlpha = alpha) => {
    onChange(formatColorWithAlpha(hsbToHex(h, s, b), nextAlpha));
  };

  const updateFromPad = (clientX: number, clientY: number) => {
    const rect = padRef.current?.getBoundingClientRect();
    if (!rect || rect.width === 0 || rect.height === 0) return;
    const s = clamp(Math.round(((clientX - rect.left) / rect.width) * 100), 0, 100);
    const b = clamp(Math.round((1 - (clientY - rect.top) / rect.height) * 100), 0, 100);
    commitHsb(hsb.h, s, b);
  };

  const onPadPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    event.currentTarget.setPointerCapture(event.pointerId);
    updateFromPad(event.clientX, event.clientY);
  };

  const onPadPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.buttons === 0 && !event.currentTarget.hasPointerCapture(event.pointerId)) return;
    updateFromPad(event.clientX, event.clientY);
  };

  const pickWithEyeDropper = async () => {
    const EyeDropperCtor = (window as unknown as { EyeDropper?: new () => { open: () => Promise<{ sRGBHex: string }> } }).EyeDropper;
    if (!EyeDropperCtor) return;
    try {
      const result = await new EyeDropperCtor().open();
      if (result.sRGBHex) onChange(result.sRGBHex);
    } catch {
      // User cancelled eyedropper.
    }
  };

  const hasEyeDropper = typeof window !== "undefined" && "EyeDropper" in window;

  return (
    <div className="flex min-w-0 flex-1 items-center gap-1.5">
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <button
            type="button"
            aria-label={`${label} color picker`}
            className="flex h-7 min-w-0 flex-1 items-center gap-2 rounded-md border border-input bg-secondary/60 px-2 text-left text-xs transition-colors hover:border-ring/60 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
          >
            <span
              className="size-3.5 shrink-0 rounded-full border border-border shadow-xs"
              style={{ backgroundColor: value || inherited || "transparent" }}
            />
            <span className="min-w-0 flex-1 truncate font-mono text-[11px] tabular-nums text-foreground">
              {value ? value.toUpperCase() : inherited ? inherited.toUpperCase() : "Inherit"}
            </span>
          </button>
        </PopoverTrigger>
        <PopoverContent align="end" side="left" sideOffset={10} className="w-[248px] border-border bg-popover p-3 text-popover-foreground shadow-xl">
          <div className="grid gap-3">
            {/* 2D Saturation / Brightness canvas */}
            <div
              ref={padRef}
              role="slider"
              aria-label="Color saturation and brightness"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={hsb.s}
              tabIndex={0}
              onPointerDown={onPadPointerDown}
              onPointerMove={onPadPointerMove}
              className="relative h-36 w-full cursor-crosshair overflow-hidden rounded-lg border border-border select-none touch-none"
              style={{ backgroundColor: pureHueHex }}
            >
              <div className="absolute inset-0 bg-gradient-to-r from-white to-transparent" />
              <div className="absolute inset-0 bg-gradient-to-t from-black to-transparent" />
              <span
                className="pointer-events-none absolute size-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-white shadow-[0_0_0_1px_rgba(0,0,0,0.45)]"
                style={{ left: `${hsb.s}%`, top: `${100 - hsb.b}%` }}
              />
            </div>

            {/* Eyedropper + Hue + Opacity sliders */}
            <div className="flex items-center gap-2">
              {hasEyeDropper && (
                <Button
                  type="button"
                  variant="secondary"
                  size="icon-xs"
                  title="Pick color from screen"
                  aria-label="Pick color from screen"
                  onClick={() => void pickWithEyeDropper()}
                  className="size-7 shrink-0"
                >
                  <Pipette className="size-3.5" />
                </Button>
              )}
              <div className="grid flex-1 gap-2">
                <input
                  type="range"
                  aria-label="Hue"
                  min={0}
                  max={359}
                  value={hsb.h}
                  onChange={(e) => commitHsb(Number(e.target.value), hsb.s, hsb.b)}
                  className="h-2.5 w-full cursor-pointer appearance-none rounded-full border border-border/60 accent-white"
                  style={{
                    background:
                      "linear-gradient(to right, #ef4444, #eab308, #22c55e, #06b6d4, #3b82f6, #a855f7, #ef4444)",
                  }}
                />
                <div className="relative flex h-2.5 items-center overflow-hidden rounded-full border border-border/60" style={CHECKERBOARD_STYLE}>
                  <div
                    className="pointer-events-none absolute inset-0"
                    style={{ background: `linear-gradient(to right, transparent, ${activeHex})` }}
                  />
                  <input
                    type="range"
                    aria-label="Opacity"
                    min={0}
                    max={100}
                    value={alpha}
                    onChange={(e) => onChange(formatColorWithAlpha(activeHex, Number(e.target.value)))}
                    className="relative z-10 h-2.5 w-full cursor-pointer appearance-none bg-transparent accent-white"
                  />
                </div>
              </div>
            </div>

            {/* Format selector + numeric inputs */}
            <div className="flex items-center gap-1">
              <Select value={format} onValueChange={(v) => setFormat(v as ColorFormat)}>
                <SelectTrigger size="sm" aria-label="Color format" className="h-7 w-[62px] px-1.5 text-[11px] font-medium">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="HSB">HSB</SelectItem>
                  <SelectItem value="HEX">HEX</SelectItem>
                  <SelectItem value="RGB">RGB</SelectItem>
                </SelectContent>
              </Select>

              {format === "HSB" && (
                <>
                  <Input
                    aria-label="Hue value"
                    type="number"
                    min={0}
                    max={359}
                    value={hsb.h}
                    onChange={(e) => commitHsb(Number(e.target.value) || 0, hsb.s, hsb.b)}
                    className="h-7 px-1 text-center font-mono text-[11px] tabular-nums"
                  />
                  <Input
                    aria-label="Saturation value"
                    type="number"
                    min={0}
                    max={100}
                    value={hsb.s}
                    onChange={(e) => commitHsb(hsb.h, Number(e.target.value) || 0, hsb.b)}
                    className="h-7 px-1 text-center font-mono text-[11px] tabular-nums"
                  />
                  <Input
                    aria-label="Brightness value"
                    type="number"
                    min={0}
                    max={100}
                    value={hsb.b}
                    onChange={(e) => commitHsb(hsb.h, hsb.s, Number(e.target.value) || 0)}
                    className="h-7 px-1 text-center font-mono text-[11px] tabular-nums"
                  />
                </>
              )}

              {format === "RGB" && (
                <>
                  <Input
                    aria-label="Red value"
                    type="number"
                    min={0}
                    max={255}
                    value={rgb.r}
                    onChange={(e) => {
                      const next = rgbToHsb(Number(e.target.value) || 0, rgb.g, rgb.b);
                      commitHsb(next.h, next.s, next.b);
                    }}
                    className="h-7 px-1 text-center font-mono text-[11px] tabular-nums"
                  />
                  <Input
                    aria-label="Green value"
                    type="number"
                    min={0}
                    max={255}
                    value={rgb.g}
                    onChange={(e) => {
                      const next = rgbToHsb(rgb.r, Number(e.target.value) || 0, rgb.b);
                      commitHsb(next.h, next.s, next.b);
                    }}
                    className="h-7 px-1 text-center font-mono text-[11px] tabular-nums"
                  />
                  <Input
                    aria-label="Blue value"
                    type="number"
                    min={0}
                    max={255}
                    value={rgb.b}
                    onChange={(e) => {
                      const next = rgbToHsb(rgb.r, rgb.g, Number(e.target.value) || 0);
                      commitHsb(next.h, next.s, next.b);
                    }}
                    className="h-7 px-1 text-center font-mono text-[11px] tabular-nums"
                  />
                </>
              )}

              {format === "HEX" && (
                <Input
                  aria-label="Hex color"
                  value={activeHex.toUpperCase()}
                  onChange={(e) => {
                    const next = parseColor(e.target.value);
                    if (next) onChange(formatColorWithAlpha(rgbToHex(next.r, next.g, next.b), alpha));
                  }}
                  className="h-7 flex-1 px-1.5 font-mono text-[11px] tabular-nums"
                />
              )}

              <Input
                aria-label="Alpha percentage"
                type="number"
                min={0}
                max={100}
                value={alpha}
                onChange={(e) => onChange(formatColorWithAlpha(activeHex, Number(e.target.value) || 0))}
                className="h-7 w-11 px-1 text-center font-mono text-[11px] tabular-nums"
              />
            </div>

            {/* Contrast ratio indicator */}
            {contrast && (
              <div className="flex items-center justify-between border-t border-border pt-2 text-xs">
                <span className="text-muted-foreground">Contrast ratio</span>
                <span className="flex items-center gap-1.5 font-mono text-[11px] tabular-nums">
                  <span
                    className={
                      contrast.grade === "Fail"
                        ? "font-semibold text-destructive"
                        : "font-semibold text-ring"
                    }
                  >
                    {contrast.grade}
                  </span>
                  <span className="text-foreground">{contrast.ratio.toFixed(2)}</span>
                  <Eye className="size-3.5 text-muted-foreground" aria-hidden="true" />
                </span>
              </div>
            )}

            {/* Saved colors row */}
            <div className="grid gap-1.5 border-t border-border pt-2">
              <div className="flex items-center justify-between">
                <span className="text-xs text-muted-foreground">Saved colors</span>
                <button
                  type="button"
                  title="Save current color"
                  aria-label="Save current color"
                  onClick={() => setLocalSaved((prev) => (prev.includes(activeHex) ? prev : [...prev, activeHex]))}
                  className="grid size-5 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                >
                  <Plus className="size-3" />
                </button>
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                {swatches.map((swatch) => (
                  <button
                    key={swatch}
                    type="button"
                    aria-label={`Use ${swatch}`}
                    title={swatch}
                    onClick={() => onChange(swatch)}
                    className="size-4.5 rounded-full border border-border transition-transform hover:scale-110 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    style={{ backgroundColor: swatch }}
                  />
                ))}
              </div>
            </div>
          </div>
        </PopoverContent>
      </Popover>
      {value && onReset && (
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          title={`Reset ${label}`}
          aria-label={`Reset ${label}`}
          onClick={onReset}
          className="size-7 shrink-0 text-muted-foreground hover:text-foreground"
        >
          <RotateCcw className="size-3" />
        </Button>
      )}
    </div>
  );
}
