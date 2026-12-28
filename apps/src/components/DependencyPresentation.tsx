import type { ReactNode } from "react";
import { ChevronDown, ChevronRight, ExternalLink, RefreshCw, Search, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

export function DependencySummaryCard({
  icon,
  label,
  tone,
  metaLeft,
  metaRight,
  warning,
}: {
  icon?: ReactNode;
  label: ReactNode;
  tone?: "destructive" | "success" | "warning" | "muted";
  metaLeft?: ReactNode;
  metaRight?: ReactNode;
  warning?: ReactNode;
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
    <div className="rounded-md border border-border/70 bg-muted/20 px-2.5 py-2">
      <div className={cn("flex items-center gap-1.5 text-xs font-semibold leading-snug", toneClass)}>
        {icon}
        <span className="min-w-0 break-words">{label}</span>
      </div>
      {(metaLeft || metaRight) && (
        <div className="mt-1 flex items-center justify-between gap-2 text-[10px] text-muted-foreground tabular-nums">
          <span className="truncate">{metaLeft}</span>
          <span className="shrink-0">{metaRight}</span>
        </div>
      )}
      {warning ? (
        <div className="mt-1 flex items-center gap-1 text-[10px] leading-snug text-warning">{warning}</div>
      ) : null}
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
    <div className="relative">
      <Search className="pointer-events-none absolute left-2 top-1/2 size-3 -translate-y-1/2 text-muted-foreground" />
      <Input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        aria-label={ariaLabel}
        className="h-7 pl-7 text-xs"
      />
    </div>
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
  options: ReadonlyArray<{ value: T; label: ReactNode; ariaLabel?: string }>;
  value: T;
  onChange: (value: T) => void;
  ariaLabel?: string;
  layout?: "grid" | "wrap";
  size?: "default" | "compact";
}) {
  const wrapperClass =
    layout === "wrap"
      ? "flex flex-wrap gap-0.5 rounded-md bg-muted/40 p-0.5"
      : "grid grid-cols-3 gap-0.5 rounded-md bg-muted/40 p-0.5";
  const buttonSizeClass =
    size === "compact" ? "rounded px-1.5 py-0.5 text-[10px]" : "rounded px-1.5 py-1 text-[10px]";

  return (
    <div role="group" aria-label={ariaLabel} className={wrapperClass}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          aria-label={option.ariaLabel}
          aria-pressed={value === option.value}
          onClick={() => onChange(option.value)}
          className={cn(
            buttonSizeClass,
            "flex min-w-0 items-center justify-center gap-1 whitespace-nowrap font-medium transition-colors",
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
    <div className="py-1">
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
            <span className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 pl-[18px] text-[10px] text-muted-foreground [&>span:not(:last-child)]:after:ml-1.5 [&>span:not(:last-child)]:after:content-['·']">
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
        <div className="mt-1 ml-3.5 flex flex-col gap-2 border-l border-border pl-2.5 text-[11px]">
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
        : "text-foreground";
  const badgeToneClass =
    tone === "warning"
      ? "bg-warning/15 text-warning"
      : tone === "muted"
        ? "bg-muted text-muted-foreground"
        : "bg-destructive/15 text-destructive";

  return (
    <div className={cn("rounded-md border px-2 py-1.5 text-[10px]", toneClass)}>
      <div className="flex items-start gap-1.5">
        {severity ? (
          <span className={cn("shrink-0 rounded px-1 py-0.5 text-[9px] font-semibold leading-none", badgeToneClass)}>
            {severity}
          </span>
        ) : null}
        <span className={cn("min-w-0 font-medium leading-snug break-words", titleToneClass)}>{title}</span>
      </div>
      {metadata && (
        <div className="mt-1 space-y-0.5 break-words text-muted-foreground">{metadata}</div>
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
    <div className="flex h-10 shrink-0 items-center justify-between border-b border-border px-3">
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
