/** One labelled line of the Properties panel. */
export function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
      <span className="text-muted-foreground">{label}</span>
      {children}
    </div>
  );
}

export function ReadOnly({ children, mono }: { children: React.ReactNode; mono?: boolean }) {
  return <span className={mono ? "min-w-0 text-sm break-all" : "min-w-0 text-sm break-words"}>{children}</span>;
}
