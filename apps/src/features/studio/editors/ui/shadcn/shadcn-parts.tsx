import { useState, type ReactNode } from "react";
import { ArrowUpDown, Calendar as CalendarIcon, Check, ChevronLeft, ChevronRight, ChevronsUpDown } from "lucide-react";
import { Checkbox, Popover } from "radix-ui";
import { cn } from "@/lib/utils";
import { buttonVariants, parseStringList, parseTableRows } from "./shadcn-utils";
import { TABLE_VARIANT_CSS } from "@/domain/table-variant";

const DAYS = ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"];

function formatIsoDate(year: number, monthIndex: number, day: number): string {
  const m = String(monthIndex + 1).padStart(2, "0");
  const d = String(day).padStart(2, "0");
  return `${year}-${m}-${d}`;
}

export function CalendarGrid({
  selectedIso,
  onSelectIso,
  mode = "single",
  disabled = false,
}: {
  selectedIso: string;
  onSelectIso: (iso: string) => void;
  mode?: "single" | "range" | "multiple";
  disabled?: boolean;
}) {
  const now = new Date();
  const [monthOffset, setMonthOffset] = useState(0);
  const baseDate = new Date(now.getFullYear(), now.getMonth() + monthOffset, 1);
  const year = baseDate.getFullYear();
  const monthIndex = baseDate.getMonth();
  const monthLabel = baseDate.toLocaleDateString("en-US", { month: "long", year: "numeric" });
  const daysInMonth = new Date(year, monthIndex + 1, 0).getDate();
  const startDay = baseDate.getDay();
  const cells: (number | null)[] = [...Array.from({ length: startDay }, () => null), ...Array.from({ length: daysInMonth }, (_, i) => i + 1)];

  const [rangeStart, rangeEnd] = mode === "range" ? selectedIso.split("..") : ["", ""];
  const multiSet = mode === "multiple" ? new Set(selectedIso.split(",").filter(Boolean)) : null;

  return (
    <div className={cn("w-64 select-none", disabled && "pointer-events-none opacity-50")} data-mode={mode}>
      <div className="mb-2 flex items-center justify-between">
        <button
          type="button"
          disabled={disabled}
          onClick={() => setMonthOffset((m) => m - 1)}
          className="inline-flex size-7 items-center justify-center rounded-md border border-border bg-background hover:bg-accent disabled:cursor-not-allowed"
          aria-label="Previous month"
        >
          <ChevronLeft className="size-4" />
        </button>
        <span className="text-sm font-medium">{monthLabel}</span>
        <button
          type="button"
          disabled={disabled}
          onClick={() => setMonthOffset((m) => m + 1)}
          className="inline-flex size-7 items-center justify-center rounded-md border border-border bg-background hover:bg-accent disabled:cursor-not-allowed"
          aria-label="Next month"
        >
          <ChevronRight className="size-4" />
        </button>
      </div>
      <div className="grid grid-cols-7 gap-1 text-center text-[11px] font-medium text-muted-foreground">
        {DAYS.map((d) => (
          <div key={d} className="py-1">
            {d}
          </div>
        ))}
      </div>
      <div className="mt-1 grid grid-cols-7 gap-1 text-center text-xs">
        {cells.map((day, idx) => {
          if (day === null) return <div key={`e-${idx}`} />;
          const iso = formatIsoDate(year, monthIndex, day);
          const isSelected =
            mode === "multiple"
              ? multiSet?.has(iso) ?? false
              : mode === "range"
                ? iso === rangeStart || iso === rangeEnd
                : iso === selectedIso;
          const isInRange = Boolean(mode === "range" && rangeStart && rangeEnd && iso > rangeStart && iso < rangeEnd);
          return (
            <button
              key={day}
              type="button"
              disabled={disabled}
              aria-pressed={isSelected || undefined}
              onClick={() => onSelectIso(iso)}
              className={cn(
                "flex size-8 items-center justify-center rounded-md transition-colors disabled:cursor-not-allowed",
                isSelected
                  ? "bg-primary font-medium text-primary-foreground"
                  : isInRange
                    ? "bg-primary/15 text-foreground"
                    : "hover:bg-accent hover:text-accent-foreground",
              )}
            >
              {day}
            </button>
          );
        })}
      </div>
    </div>
  );
}

export function CalendarWidget({
  domEditProps,
  className,
  isEdit,
  mode = "single",
  disabled = false,
  currentValue,
  onSelectDate,
}: {
  domEditProps: Record<string, unknown>;
  className: string;
  isEdit: boolean;
  mode?: "single" | "range" | "multiple";
  disabled?: boolean;
  currentValue?: string;
  onSelectDate: (iso: string) => void;
}) {
  const [localIso, setLocalIso] = useState(() => {
    const d = new Date();
    return formatIsoDate(d.getFullYear(), d.getMonth(), d.getDate());
  });
  const selectedIso = currentValue || localIso;
  const handleSelect = (iso: string) => {
    if (isEdit || disabled) return;
    let next = iso;
    if (mode === "range") {
      const [start, end] = selectedIso.split("..");
      if (!start || end) next = iso;
      else next = iso < start ? `${iso}..${start}` : `${start}..${iso}`;
    } else if (mode === "multiple") {
      const set = new Set(selectedIso.split(",").filter(Boolean));
      if (set.has(iso)) set.delete(iso);
      else set.add(iso);
      next = [...set].sort().join(",");
    }
    setLocalIso(next);
    onSelectDate(next);
  };
  return (
    <div {...domEditProps} data-slot="card" data-mode={mode} data-disabled={disabled ? "true" : undefined} className={cn("inline-block rounded-md border border-border bg-card p-3 text-card-foreground shadow-xs", className)}>
      <CalendarGrid selectedIso={selectedIso} mode={mode} disabled={disabled} onSelectIso={handleSelect} />
    </div>
  );
}

export function DatePickerWidget({
  domEditProps,
  className,
  isEdit,
  disabled,
  invalid,
  placeholder,
  portalContainer,
  currentValue,
  onSelectDate,
}: {
  domEditProps: Record<string, unknown>;
  className: string;
  isEdit: boolean;
  disabled?: boolean;
  invalid?: boolean;
  placeholder: string;
  portalContainer: HTMLElement | null;
  currentValue?: string;
  onSelectDate: (iso: string) => void;
}) {
  const [localIso, setLocalIso] = useState<string>("");
  const [open, setOpen] = useState(false);
  const activeIso = currentValue || localIso;
  const isDisabled = isEdit || disabled;
  return (
    <div {...domEditProps} className="w-full">
      <Popover.Root open={isDisabled ? false : open} onOpenChange={setOpen}>
        <Popover.Trigger asChild disabled={isDisabled}>
          <button
            type="button"
            data-slot="select-trigger"
            disabled={disabled}
            aria-invalid={invalid || undefined}
            className={cn(
              "flex h-9 w-full items-center justify-start gap-2 rounded-md border border-input bg-background px-3 py-1 text-left text-sm shadow-xs",
              activeIso ? "text-foreground" : "text-muted-foreground",
              invalid && "border-destructive focus-visible:ring-destructive/30",
              disabled && "cursor-not-allowed opacity-50",
              className,
            )}
          >
            <CalendarIcon className="size-4 text-muted-foreground" />
            <span>{activeIso || placeholder}</span>
          </button>
        </Popover.Trigger>
        <Popover.Portal container={portalContainer ?? undefined}>
          <Popover.Content data-slot="popover" align="start" className="z-50 rounded-md border border-border bg-popover p-3 text-popover-foreground shadow-md">
            <CalendarGrid
              selectedIso={activeIso}
              onSelectIso={(iso) => {
                setLocalIso(iso);
                onSelectDate(iso);
                setOpen(false);
              }}
            />
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
    </div>
  );
}

export function ComboboxWidget({
  domEditProps,
  className,
  isEdit,
  disabled,
  invalid,
  size = "default",
  placeholder,
  options,
  selected,
  portalContainer,
  onSelect,
}: {
  domEditProps: Record<string, unknown>;
  className: string;
  isEdit: boolean;
  disabled?: boolean;
  invalid?: boolean;
  size?: "default" | "sm";
  placeholder: string;
  options: { value: string; label: string }[];
  selected: string | undefined;
  portalContainer: HTMLElement | null;
  onSelect: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [localValue, setLocalValue] = useState("");
  const activeLabel = selected ?? options.find((o) => o.value === localValue)?.label;
  const filtered = options.filter((o) => o.label.toLowerCase().includes(query.toLowerCase()));
  const isDisabled = isEdit || disabled;
  return (
    <div {...domEditProps} className="w-full">
      <Popover.Root open={isDisabled ? false : open} onOpenChange={setOpen}>
        <Popover.Trigger asChild disabled={isDisabled}>
          <button
            type="button"
            data-slot="select-trigger"
            disabled={disabled}
            aria-invalid={invalid || undefined}
            className={cn(
              "flex w-full items-center justify-between rounded-md border border-input bg-background px-3 py-1 text-foreground shadow-xs",
              size === "sm" ? "h-8 text-xs" : "h-9 text-sm",
              invalid && "border-destructive focus-visible:ring-destructive/30",
              disabled && "cursor-not-allowed opacity-50",
              className,
            )}
          >
            <span className={activeLabel ? "text-foreground" : "text-muted-foreground"}>{activeLabel ?? placeholder}</span>
            <ChevronsUpDown className="size-4 opacity-50" />
          </button>
        </Popover.Trigger>
        <Popover.Portal container={portalContainer ?? undefined}>
          <Popover.Content data-slot="popover" align="start" className="z-50 w-60 rounded-md border border-border bg-popover p-2 text-popover-foreground shadow-md">
            <input
              type="text" data-slot="input"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search..."
              className="mb-2 h-8 w-full rounded-sm border border-input bg-background px-2 text-xs outline-none"
            />
            <div className="grid gap-0.5">
              {filtered.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  onClick={() => {
                    setLocalValue(opt.value);
                    onSelect(opt.value);
                    setOpen(false);
                  }}
                  className="flex w-full items-center justify-between rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent hover:text-accent-foreground"
                >
                  <span>{opt.label}</span>
                  {activeLabel === opt.label && <Check className="size-3.5" />}
                </button>
              ))}
            </div>
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
    </div>
  );
}

export function InputOtpWidget({
  domEditProps,
  className,
  isEdit,
  disabled,
  invalid,
  length,
  value,
  onChange,
}: {
  domEditProps: Record<string, unknown>;
  className: string;
  isEdit: boolean;
  disabled?: boolean;
  invalid?: boolean;
  length: number;
  value: string;
  onChange: (next: string) => void;
}) {
  const [localVal, setLocalVal] = useState(value);
  const current = (isEdit ? value : localVal).slice(0, length);

  const update = (next: string) => {
    const clean = next.slice(0, length);
    setLocalVal(clean);
    onChange(clean);
  };

  return (
    <div {...domEditProps} className={cn("inline-flex items-center gap-1.5", disabled && "opacity-50", className)}>
      {Array.from({ length }, (_, i) => (
        <input
          key={i}
          data-slot="input"
          type="text"
          inputMode="numeric"
          maxLength={1}
          readOnly={isEdit}
          disabled={disabled}
          aria-invalid={invalid || undefined}
          tabIndex={isEdit ? -1 : 0}
          aria-label={`Digit ${i + 1}`}
          value={current[i] ?? ""}
          onPaste={(e) => {
            if (isEdit || disabled) return;
            e.preventDefault();
            const pasted = e.clipboardData.getData("text").replace(/\s+/g, "");
            if (pasted) update(pasted);
          }}
          onChange={(e) => {
            if (isEdit || disabled) return;
            const ch = e.target.value.slice(-1);
            const arr = Array.from({ length }, (_, idx) => current[idx] ?? "");
            arr[i] = ch;
            update(arr.join(""));
            if (ch && e.currentTarget.nextElementSibling instanceof HTMLInputElement) {
              e.currentTarget.nextElementSibling.focus();
            }
          }}
          onKeyDown={(e) => {
            if (isEdit || disabled) return;
            if (e.key === "Backspace" && !current[i] && e.currentTarget.previousElementSibling instanceof HTMLInputElement) {
              e.currentTarget.previousElementSibling.focus();
            }
          }}
          className={cn(
            "flex size-9 items-center justify-center rounded-md border border-input bg-background text-center font-mono text-sm font-medium text-foreground shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed",
            invalid && "border-destructive focus-visible:border-destructive focus-visible:ring-destructive/30",
          )}
        />
      ))}
    </div>
  );
}

function humanizeColumnHeader(col: string, labels: Record<string, string>): string {
  if (labels[col]) return labels[col];
  if (col.includes(" ")) return col;
  return col.replace(/[_-]+/g, " ").replace(/([a-z0-9])([A-Z])/g, "$1 $2").replace(/\b\w/g, (ch) => ch.toUpperCase());
}

function renderTableCell(colKey: string, value: string): ReactNode {
  const key = colKey.toLowerCase();
  if (key === "status" || key === "state") {
    const norm = value.trim().toLowerCase();
    const tone = /^(disetujui|cocok|selesai|active|paid|approved|success|online|matched)$/.test(norm)
      ? { pill: "bg-emerald-500/12 text-emerald-700 dark:text-emerald-300 border-emerald-500/25", dot: "bg-emerald-500" }
      : /^(menunggu|pending|selisih|review|warning|hold)$/.test(norm)
        ? { pill: "bg-amber-500/12 text-amber-700 dark:text-amber-300 border-amber-500/25", dot: "bg-amber-500" }
        : /^(berjalan|in progress|processing|open|draft)$/.test(norm)
          ? { pill: "bg-primary/12 text-primary border-primary/25", dot: "bg-primary" }
          : /^(ditolak|failed|error|rejected|batal|cancelled)$/.test(norm)
            ? { pill: "bg-destructive/12 text-destructive border-destructive/25", dot: "bg-destructive" }
            : { pill: "bg-muted text-muted-foreground border-border", dot: "bg-muted-foreground" };
    return (
      <span className={cn("inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium", tone.pill)}>
        <span className={cn("size-1.5 rounded-full", tone.dot)} />
        <span>{value}</span>
      </span>
    );
  }
  return value;
}

export function TableWidget({
  slug,
  props,
  className,
  domEditProps,
  isEdit,
  listData,
}: {
  slug: string;
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  listData?: unknown[];
}) {
  const [filter, setFilter] = useState("");
  const [sortCol, setSortCol] = useState<number | null>(null);
  const [sortAsc, setSortAsc] = useState(true);
  const [selectedRows, setSelectedRows] = useState<Set<number>>(() => new Set());
  const [pageIdx, setPageIdx] = useState(0);

  let cols = parseStringList(props.columns, ["Invoice", "Status", "Method", "Amount"]);
  let columnLabels: Record<string, string> = {};
  if (props.columnLabels?.trim()) {
    try {
      const parsed = JSON.parse(props.columnLabels);
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) columnLabels = parsed as Record<string, string>;
    } catch {
      columnLabels = {};
    }
  }
  let rows = props.rows?.trim() === "[]" ? [] : parseTableRows(props.rows);
  if (listData !== undefined) {
    if (listData.length === 0) {
      rows = [];
    } else if (typeof listData[0] === "object" && listData[0] !== null) {
      const availableKeys = Object.keys(listData[0] as Record<string, unknown>);
      const requested = props.columns?.trim() ? parseStringList(props.columns, []) : [];
      const matched = requested.filter((req) =>
        availableKeys.some((k) => k === req || k.toLowerCase() === req.toLowerCase()),
      );
      const keys =
        matched.length > 0
          ? matched.map(
              (req) => availableKeys.find((k) => k === req || k.toLowerCase() === req.toLowerCase()) ?? req,
            )
          : availableKeys;
      if (keys.length > 0) {
        cols = matched.length > 0 ? matched : keys;
        rows = listData.map((row) => keys.map((k) => String((row as Record<string, unknown>)[k] ?? "")));
      }
    }
  }

  const filtered = filter.trim() ? rows.filter((r) => r.some((c) => c.toLowerCase().includes(filter.toLowerCase()))) : rows;
  const sorted =
    sortCol === null
      ? filtered
      : [...filtered].sort((a, b) => {
          const cmp = (a[sortCol] ?? "").localeCompare(b[sortCol] ?? "", undefined, { numeric: true });
          return sortAsc ? cmp : -cmp;
        });

  const pageSize = 5;
  const totalPages = Math.max(1, Math.ceil(sorted.length / pageSize));
  const safePage = Math.min(pageIdx, totalPages - 1);
  const pageRows = slug === "data-table" ? sorted.slice(safePage * pageSize, (safePage + 1) * pageSize) : sorted;
  const allSelected = pageRows.length > 0 && pageRows.every((_, idx) => selectedRows.has(safePage * pageSize + idx));
  const density = props.density === "compact" ? "compact" : props.density === "comfortable" ? "comfortable" : "default";
  const isLoading = props.loading === "true";
  const cellPad = density === "compact" ? "px-3 py-1.5 text-xs" : density === "comfortable" ? "px-5 py-3.5" : "px-4 py-2.5";
  const headPad = density === "compact" ? "h-8 px-3 text-xs" : density === "comfortable" ? "h-12 px-5" : "h-10 px-4";
  const colSpan = cols.length + (slug === "data-table" ? 1 : 0);

  return (
    <div
      {...domEditProps}
      data-slot="table-wrapper"
      data-density={density}
      data-table-style={props.tableStyle || "classic"}
      data-sticky-header={props.stickyHeader === "true" ? "true" : undefined}
      className={cn("w-full overflow-hidden rounded-lg border border-border bg-card text-sm text-card-foreground shadow-sm", className)}
    >
      <style data-ma-table-variant-css="1">{TABLE_VARIANT_CSS}</style>
      {slug === "data-table" && (
        <div className="flex items-center justify-between border-b border-border px-3 py-2">
          <input
            type="text"
            data-slot="input"
            readOnly={isEdit}
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value);
              setPageIdx(0);
            }}
            placeholder={props.placeholder || "Filter invoices..."}
            className="h-8 w-56 rounded-md border border-input bg-background px-2.5 text-xs outline-none"
          />
          <span className="text-xs text-muted-foreground">{sorted.length} rows</span>
        </div>
      )}
      <div className="w-full overflow-x-auto">
        <table data-slot="table" className="w-full caption-bottom text-sm">
          <thead className="border-b border-border bg-muted/50">
            <tr>
              {slug === "data-table" && (
                <th className="w-10 px-3">
                  <Checkbox.Root
                    data-slot="checkbox"
                    checked={allSelected}
                    disabled={isEdit}
                    onCheckedChange={(checked) => {
                      const next = new Set(selectedRows);
                      pageRows.forEach((_, idx) => {
                        const globalIdx = safePage * pageSize + idx;
                        if (checked === true) next.add(globalIdx);
                        else next.delete(globalIdx);
                      });
                      setSelectedRows(next);
                    }}
                    aria-label="Select all rows"
                    className="flex size-4 items-center justify-center rounded-[4px] border border-input bg-background data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground"
                  >
                    <Checkbox.Indicator>
                      <Check className="size-3" />
                    </Checkbox.Indicator>
                  </Checkbox.Root>
                </th>
              )}
              {cols.map((col, colIdx) => (
                <th key={col} className={cn("whitespace-nowrap text-left align-middle font-medium text-muted-foreground", headPad)}>
                  {slug === "data-table" ? (
                    <button
                      type="button"
                      disabled={isEdit}
                      onClick={() => {
                        if (sortCol === colIdx) setSortAsc(!sortAsc);
                        else {
                          setSortCol(colIdx);
                          setSortAsc(true);
                        }
                      }}
                      className="inline-flex items-center gap-1 hover:text-foreground"
                    >
                      <span>{humanizeColumnHeader(col, columnLabels)}</span>
                      <ArrowUpDown className="size-3" />
                    </button>
                  ) : (
                    humanizeColumnHeader(col, columnLabels)
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {isLoading ? (
              Array.from({ length: 3 }, (_, rIdx) => (
                <tr key={`skeleton-${rIdx}`}>
                  {slug === "data-table" && (
                    <td className="px-3 py-2.5">
                      <div className="size-4 animate-pulse rounded bg-muted" />
                    </td>
                  )}
                  {cols.map((col) => (
                    <td key={col} className={cn("align-middle", cellPad)}>
                      <div className="h-3.5 w-3/4 animate-pulse rounded bg-muted" />
                    </td>
                  ))}
                </tr>
              ))
            ) : pageRows.length === 0 ? (
              <tr>
                <td colSpan={colSpan} className="px-4 py-8 text-center text-sm text-muted-foreground">
                  {props.emptyMessage || "No results."}
                </td>
              </tr>
            ) : (
              pageRows.map((row, idx) => {
                const globalIdx = safePage * pageSize + idx;
                const isRowSelected = selectedRows.has(globalIdx);
                return (
                  <tr key={globalIdx} className={cn("hover:bg-muted/50", isRowSelected && "bg-muted/50")}>
                    {slug === "data-table" && (
                      <td className="px-3 py-2.5 align-middle">
                        <Checkbox.Root
                          data-slot="checkbox"
                          checked={isRowSelected}
                          disabled={isEdit}
                          onCheckedChange={(checked) => {
                            const next = new Set(selectedRows);
                            if (checked === true) next.add(globalIdx);
                            else next.delete(globalIdx);
                            setSelectedRows(next);
                          }}
                          aria-label={`Select row ${globalIdx + 1}`}
                          className="flex size-4 items-center justify-center rounded-[4px] border border-input bg-background data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground"
                        >
                          <Checkbox.Indicator>
                            <Check className="size-3" />
                          </Checkbox.Indicator>
                        </Checkbox.Root>
                      </td>
                    )}
                    {row.map((cell, cIdx) => (
                      <td key={cIdx} className={cn("whitespace-nowrap align-middle tabular-nums", cellPad)}>
                        {renderTableCell(cols[cIdx] ?? "", cell)}
                      </td>
                    ))}
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
      {slug === "data-table" && (
        <div className="flex items-center justify-between border-t border-border px-3 py-2 text-xs text-muted-foreground">
          <span>
            {selectedRows.size} of {sorted.length} row(s) selected.
          </span>
          <div className="flex items-center gap-1">
            <button
              type="button" data-slot="button" data-variant="outline"
              disabled={isEdit || safePage === 0}
              onClick={() => setPageIdx((p) => Math.max(0, p - 1))}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              Previous
            </button>
            <button
              type="button" data-slot="button" data-variant="outline"
              disabled={isEdit || safePage >= totalPages - 1}
              onClick={() => setPageIdx((p) => Math.min(totalPages - 1, p + 1))}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              Next
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
