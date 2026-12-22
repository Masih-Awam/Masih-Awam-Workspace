/** One labelled line of the Properties panel. */
export function Row({
  label,
  stacked = false,
  children,
}: {
  label: string;
  stacked?: boolean;
  children: React.ReactNode;
}) {
  if (stacked) {
    return (
      <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-1.5 border-b border-border/70 px-4 py-3 text-xs">
        <span className="truncate text-[11px] font-medium leading-none text-muted-foreground" title={label}>{label}</span>
        <div className="min-w-0">{children}</div>
      </div>
    );
  }
  return (
    <div className="grid min-w-0 grid-cols-[5.5rem_minmax(0,1fr)] items-center gap-3 border-b border-border/70 px-4 py-2.5 text-xs">
      <span className="truncate text-[11px] font-medium text-muted-foreground" title={label}>
        {label}
      </span>
      <div className="min-w-0">{children}</div>
    </div>
  );
}

export function ReadOnly({ children, mono }: { children: React.ReactNode; mono?: boolean }) {
  return <span className={mono ? "min-w-0 font-mono text-[11px] break-all" : "min-w-0 text-xs break-words"}>{children}</span>;
}
