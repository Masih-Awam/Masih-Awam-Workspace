import type { ReactNode } from "react";
import { ChevronDown, ChevronRight, ExternalLink, RefreshCw, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

export function DependencySummaryCard({
  icon,
  label,
  tone,
  metaLeft,
  metaRight,
  wrapLabel = false,
}: {
  icon?: ReactNode;
  label: ReactNode;
  tone?: "destructive" | "success" | "warning" | "muted";
  metaLeft?: ReactNode;
  metaRight?: ReactNode;
  wrapLabel?: boolean;
}) {
  const toneClass =
    tone === "destructive"
      ? "text-destructive"
      : tone === "success"
        ? "text-success"
        : tone === "warning"
          ? "text-warning"
          : tone === "muted"
            ? "text-muted-foreground"
            : "";

  return (
    <div className="flex flex-col gap-1.5 rounded-lg border border-border/80 bg-muted/25 px-2.5 py-2">
      <div className="flex items-center justify-between gap-2">
        {icon ? (
          <span
            className={cn(
              "inline-flex gap-1.5 text-xs font-semibold",
              wrapLabel ? "min-w-0 items-start whitespace-normal break-words" : "items-center whitespace-nowrap",
              toneClass,
            )}
          >
            {icon}
            {wrapLabel ? <span className="min-w-0 break-words">{label}</span> : label}
          </span>
        ) : (
          <span className="text-xs text-muted-foreground">{label}</span>
        )}
      </div>
      {(metaLeft || metaRight) && (
        <div className="flex items-center justify-between gap-2 text-[11px] text-muted-foreground tabular-nums">
          <span className="whitespace-nowrap">{metaLeft}</span>
          <span className="whitespace-nowrap">{metaRight}</span>
        </div>
      )}
    </div>
  );
}

export function DependencySearchInput({
  value,
  onChange,
  placeholder,
  ariaLabel,
}: {
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
  ariaLabel?: string;
}) {
  return (
    <Input
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
      aria-label={ariaLabel}
      className="h-7 text-xs"
    />
  );
}

export function DependencySegmentedFilters<T extends string>({
  options,
  value,
  onChange,
  ariaLabel,
  layout = "grid",
  size = "default",
}: {
  options: ReadonlyArray<{ value: T; label: ReactNode }>;
  value: T;
  onChange: (value: T) => void;
  ariaLabel?: string;
  layout?: "grid" | "wrap";
  size?: "default" | "compact";
}) {
  const wrapperClass =
    layout === "wrap"
      ? "flex flex-wrap gap-0.5 rounded-md bg-muted/40 p-0.5"
      : "grid grid-cols-3 gap-1 rounded-md bg-muted/40 p-0.5";
  const buttonSizeClass =
    size === "compact" ? "rounded px-1.5 py-0.5 text-[10px]" : "rounded px-2 py-1 text-[11px]";

  return (
    <div role="group" aria-label={ariaLabel} className={wrapperClass}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-pressed={value === option.value}
          onClick={() => onChange(option.value)}
          className={cn(
            buttonSizeClass,
            "font-medium capitalize transition-colors",
            value === option.value
              ? "bg-background text-foreground shadow-xs"
              : "text-muted-foreground hover:text-foreground",
          )}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

export function DependencyPackageRow({
  name,
  title,
  expanded,
  onToggle,
  badges,
  trailing,
  meta,
  children,
}: {
  name: string;
  title?: string;
  expanded: boolean;
  onToggle: () => void;
  badges?: ReactNode;
  trailing?: ReactNode;
  meta?: ReactNode;
  children?: ReactNode;
}) {
  const chevron = expanded ? (
    <ChevronDown className="size-3 shrink-0 text-muted-foreground" />
  ) : (
    <ChevronRight className="size-3 shrink-0 text-muted-foreground" />
  );
  const nameAndBadges = (
    <>
      <span className="truncate font-mono text-[11px] font-medium">{name}</span>
      {badges}
    </>
  );

  return (
    <div className="py-1.5">
      <button
        type="button"
        title={title}
        aria-expanded={expanded}
        onClick={onToggle}
        className="flex w-full items-center justify-between gap-2 rounded px-1.5 py-1 text-left hover:bg-accent/50"
      >
        {meta ? (
          <span className="flex min-w-0 flex-col gap-0.5">
            <span className="flex min-w-0 items-center gap-1.5">
              {chevron}
              {nameAndBadges}
            </span>
            <span className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 pl-[18px] text-[10px] text-muted-foreground">
              {meta}
            </span>
          </span>
        ) : (
          <div className="flex min-w-0 items-center gap-1.5">
            {chevron}
            {nameAndBadges}
          </div>
        )}
        <div className="flex shrink-0 items-center gap-1.5">{trailing}</div>
      </button>
      {expanded && (
        <div className="mt-1.5 ml-4 flex flex-col gap-2 border-l border-border pl-2.5 text-[11px]">
          {children}
        </div>
      )}
    </div>
  );
}

export function DependencyVulnerabilityCard({
  severity,
  title,
  metadata,
  link,
  tone = "destructive",
  children,
}: {
  severity?: string;
  title: ReactNode;
  metadata?: ReactNode;
  link?: { href: string; label: string };
  tone?: "destructive" | "warning" | "muted";
  children?: ReactNode;
}) {
  const toneClass =
    tone === "warning"
      ? "border-warning/30 bg-warning/10"
      : tone === "muted"
        ? "border-border bg-muted/30"
        : "border-destructive/30 bg-destructive/10";
  const titleToneClass =
    tone === "warning"
      ? "text-warning"
      : tone === "muted"
        ? "text-muted-foreground"
        : "text-destructive";

  return (
    <div className={cn("rounded border p-1.5 text-[10px]", toneClass)}>
      <div className={cn("font-semibold break-words", titleToneClass)}>
        {severity ? `[${severity}] ` : null}
        {title}
      </div>
      {metadata && (
        <div className="mt-0.5 space-y-0.5 break-words text-muted-foreground">{metadata}</div>
      )}
      {link && (
        <a
          href={link.href}
          target="_blank"
          rel="noopener noreferrer"
          className="mt-1 inline-flex items-center gap-1 text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
        >
          <ExternalLink className="size-3" />
          {link.label}
        </a>
      )}
      {children}
    </div>
  );
}

export function DependencyRelationshipSection({
  label,
  items,
  emptyText,
  loading,
  loadingText = "Loading...",
}: {
  label: string;
  items: Array<{ key: string; label: ReactNode; title?: string; onClick?: () => void }>;
  emptyText: ReactNode;
  loading?: boolean;
  loadingText?: string;
}) {
  const chipClass =
    "max-w-full truncate rounded border border-border bg-muted/40 px-1.5 py-0.5 font-mono text-[10px] hover:border-primary";

  return (
    <div>
      <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
        {label} ({items.length})
      </div>
      {loading ? (
        <span className="text-[10px] text-muted-foreground">{loadingText}</span>
      ) : items.length === 0 ? (
        <span className="text-[10px] text-muted-foreground">{emptyText}</span>
      ) : (
        <div className="flex flex-wrap gap-1">
          {items.map((item) =>
            item.onClick ? (
              <button
                key={item.key}
                type="button"
                title={item.title}
                onClick={item.onClick}
                className={chipClass}
              >
                {item.label}
              </button>
            ) : (
              <span key={item.key} title={item.title} className={chipClass}>
                {item.label}
              </span>
            ),
          )}
        </div>
      )}
    </div>
  );
}

export function DependencyPanelHeader({
  icon,
  title,
  onRefresh,
  refreshing,
  refreshLabel = "Refresh dependency graph",
  onClose,
  closeLabel = "Close dependency drawer",
}: {
  icon: ReactNode;
  title: string;
  onRefresh: () => void;
  refreshing: boolean;
  refreshLabel?: string;
  onClose?: () => void;
  closeLabel?: string;
}) {
  const iconButtonClass =
    "grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground disabled:opacity-50";

  return (
    <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-3">
      <div className="flex items-center gap-2">
        {icon}
        <span className="text-xs font-semibold">{title}</span>
      </div>
      <div className="flex items-center gap-1">
        <button
          type="button"
          aria-label={refreshLabel}
          onClick={onRefresh}
          disabled={refreshing}
          className={iconButtonClass}
        >
          <RefreshCw className={cn("size-3.5", refreshing && "animate-spin")} />
        </button>
        {onClose && (
          <button
            type="button"
            aria-label={closeLabel}
            onClick={onClose}
            className={iconButtonClass}
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>
    </div>
  );
}
