import { Skeleton } from "@/components/ui/skeleton";

/** Split 12-column login skeleton matching LoginPage dimensions. */
export function LoginPageSkeleton() {
  return (
    <div role="status" className="grid min-h-dvh bg-background lg:grid-cols-12">
      <span className="sr-only">Loading sign in...</span>
      <div className="hidden flex-col justify-between border-r border-border bg-[#020202] p-10 lg:col-span-6 lg:flex">
        <div className="flex items-center gap-3">
          <Skeleton className="size-8 rounded-lg bg-white/10" />
          <Skeleton className="h-4 w-40 bg-white/10" />
        </div>
        <div className="max-w-md space-y-3">
          <Skeleton className="h-3 w-28 bg-white/10" />
          <Skeleton className="h-9 w-80 bg-white/10" />
          <Skeleton className="h-4 w-full bg-white/10" />
          <Skeleton className="h-4 w-3/4 bg-white/10" />
          <div className="flex gap-2 pt-2">
            <Skeleton className="h-1.5 w-6 rounded-full bg-white/20" />
            <Skeleton className="h-1.5 w-2 rounded-full bg-white/10" />
            <Skeleton className="h-1.5 w-2 rounded-full bg-white/10" />
          </div>
        </div>
      </div>

      <div className="flex items-center justify-center p-6 lg:col-span-6">
        <div className="w-full max-w-sm space-y-5 rounded-xl border border-border bg-card p-6">
          <div className="flex flex-col items-center gap-2">
            <Skeleton className="size-10 rounded-xl" />
            <Skeleton className="h-5 w-44" />
            <Skeleton className="h-3.5 w-56" />
          </div>
          <div className="space-y-3 pt-2">
            <Skeleton className="h-3.5 w-16" />
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-3.5 w-20" />
            <Skeleton className="h-9 w-full" />
            <Skeleton className="mt-2 h-9 w-full rounded-full" />
          </div>
        </div>
      </div>
    </div>
  );
}

/** 6-card grid skeleton matching ProjectsPage cards. */
export function ProjectsGridSkeleton({ labelled = true }: { labelled?: boolean }) {
  return (
    <div role={labelled ? "status" : undefined} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {labelled && <span className="sr-only">Loading projects...</span>}
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="space-y-4 rounded-xl border border-border bg-card p-5">
          <div className="flex items-start justify-between gap-3">
            <div className="space-y-2">
              <Skeleton className="h-4 w-36" />
              <Skeleton className="h-3 w-24" />
            </div>
            <Skeleton className="size-7 rounded-md" />
          </div>
          <Skeleton className="h-3 w-full" />
          <div className="flex items-center justify-between pt-2">
            <Skeleton className="h-5 w-20 rounded-full" />
            <Skeleton className="h-7 w-16 rounded-full" />
          </div>
        </div>
      ))}
    </div>
  );
}

/** Full-page Projects route skeleton matching header, banner, filters, and grid. */
export function PageShellSkeleton() {
  return (
    <div role="status" className="flex h-dvh flex-col bg-background">
      <span className="sr-only">Loading workspace...</span>
      <header className="h-14 shrink-0 border-b border-border bg-background/85">
        <div className="mx-auto flex h-full max-w-6xl items-center gap-3 px-4 sm:px-6 lg:px-8">
          <Skeleton className="size-7 rounded-lg" />
          <Skeleton className="h-4 w-36" />
          <div className="ml-auto flex items-center gap-2">
            <Skeleton className="size-8 rounded-full" />
            <Skeleton className="size-8 rounded-full" />
          </div>
        </div>
      </header>
      <main className="flex-1 overflow-hidden">
        <div className="mx-auto w-full max-w-6xl space-y-6 px-4 py-6 sm:px-6 lg:px-8">
          <Skeleton className="h-28 w-full rounded-2xl" />
          <div className="flex flex-wrap gap-3">
            <Skeleton className="h-9 w-64" />
            <Skeleton className="h-9 w-72" />
          </div>
          <ProjectsGridSkeleton labelled={false} />
        </div>
      </main>
    </div>
  );
}

/** Document row list skeleton for LibraryPage. */
export function LibraryListSkeleton({ labelled = true }: { labelled?: boolean }) {
  return (
    <div role={labelled ? "status" : undefined} className="grid gap-3">
      {labelled && <span className="sr-only">Reading your library...</span>}
      {Array.from({ length: 4 }, (_, i) => (
        <div key={i} className="flex items-center justify-between gap-4 rounded-xl border border-border bg-card p-4">
          <div className="min-w-0 flex-1 space-y-2">
            <Skeleton className="h-4 w-52" />
            <Skeleton className="h-3 w-36" />
          </div>
          <Skeleton className="h-8 w-24 rounded-md" />
        </div>
      ))}
    </div>
  );
}

/** Full-page Library route skeleton. */
export function LibrarySkeleton() {
  return (
    <div role="status" className="flex h-dvh flex-col bg-background">
      <span className="sr-only">Loading library...</span>
      <header className="h-14 shrink-0 border-b border-border bg-background/85">
        <div className="mx-auto flex h-full max-w-6xl items-center gap-3 px-4 sm:px-6 lg:px-8">
          <Skeleton className="size-7 rounded-lg" />
          <Skeleton className="h-4 w-36" />
          <div className="ml-auto flex items-center gap-2">
            <Skeleton className="size-8 rounded-full" />
            <Skeleton className="size-8 rounded-full" />
          </div>
        </div>
      </header>
      <main className="flex-1 overflow-hidden">
        <div className="mx-auto w-full max-w-4xl space-y-4 px-4 py-8 sm:px-6">
          <Skeleton className="h-4 w-20" />
          <Skeleton className="h-7 w-32" />
          <Skeleton className="h-4 w-80 max-w-full" />
          <div className="flex gap-3 pt-2">
            <Skeleton className="h-8 w-44" />
            <Skeleton className="h-8 w-40" />
          </div>
          <LibraryListSkeleton labelled={false} />
        </div>
      </main>
    </div>
  );
}

/** Center editor canvas skeleton used inside EditorFor and Studio shells. */
export function EditorCanvasSkeleton({ label = "Loading editor..." }: { label?: string }) {
  return (
    <div role="status" className="flex h-full min-h-0 flex-1 flex-col gap-4 p-5">
      {label && <span className="sr-only">{label}</span>}
      <div className="flex items-center justify-between gap-3">
        <Skeleton className="h-5 w-44" />
        <div className="flex gap-2">
          <Skeleton className="h-7 w-20" />
          <Skeleton className="h-7 w-20" />
        </div>
      </div>
      <Skeleton className="min-h-48 w-full flex-1 rounded-xl" />
    </div>
  );
}

/** Full 4-zone IDE studio skeleton matching 48px top bar, 64px Activity Bar, drawers, and canvas. */
export function StudioShellSkeleton({ label = "Loading studio..." }: { label?: string }) {
  return (
    <div role="status" className="flex h-dvh flex-col overflow-hidden bg-background">
      <span className="sr-only">{label}</span>
      <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border bg-card px-3">
        <Skeleton className="size-7 rounded-md" />
        <Skeleton className="h-4 w-32" />
        <Skeleton className="mx-auto hidden h-7 w-56 md:block" />
        <div className="ml-auto flex items-center gap-2">
          <Skeleton className="h-7 w-24 rounded-full" />
          <Skeleton className="size-7 rounded-full" />
          <Skeleton className="size-7 rounded-full" />
        </div>
      </header>
      <div className="flex min-h-0 flex-1 overflow-hidden">
        <aside className="hidden w-16 shrink-0 flex-col items-center gap-3 border-r border-border bg-card py-3 md:flex">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="size-9 rounded-lg" />
          ))}
        </aside>
        <aside className="hidden w-[268px] shrink-0 flex-col gap-3 border-r border-border bg-card p-4 lg:flex">
          <Skeleton className="h-5 w-28" />
          <Skeleton className="h-8 w-full" />
          <div className="grid grid-cols-3 gap-2 pt-2">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton key={i} className="h-16 rounded-lg" />
            ))}
          </div>
        </aside>
        <main className="flex min-w-0 flex-1 flex-col bg-background">
          <EditorCanvasSkeleton label="" />
        </main>
        <aside className="hidden w-[304px] shrink-0 flex-col gap-3 border-l border-border bg-card p-4 lg:flex">
          <Skeleton className="h-5 w-24" />
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-24 w-full" />
          <Skeleton className="h-24 w-full" />
        </aside>
      </div>
    </div>
  );
}

/** Table row skeleton for TableDataEditor. */
export function TableRowsSkeleton() {
  return (
    <div role="status" className="grid gap-2 p-4">
      <span className="sr-only">Loading rows...</span>
      <Skeleton className="h-8 w-full" />
      {Array.from({ length: 5 }, (_, i) => (
        <Skeleton key={i} className="h-7 w-full opacity-80" />
      ))}
    </div>
  );
}

/** Lightweight modal backdrop + skeleton card while a lazy-loaded dialog chunk arrives. */
export function DialogOverlaySkeleton() {
  return (
    <div
      role="status"
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4 backdrop-blur-[1px]"
    >
      <span className="sr-only">Loading dialog...</span>
      <div className="w-full max-w-md space-y-4 rounded-xl border border-border bg-card p-6 shadow-xl">
        <Skeleton className="h-5 w-40" />
        <Skeleton className="h-3.5 w-64" />
        <Skeleton className="h-28 w-full" />
        <div className="flex justify-end gap-2 pt-2">
          <Skeleton className="h-8 w-20 rounded-md" />
          <Skeleton className="h-8 w-24 rounded-md" />
        </div>
      </div>
    </div>
  );
}
