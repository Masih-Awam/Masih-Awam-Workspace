import { useCallback, useEffect, useMemo, useState } from "react";
import { ArrowLeft, Download, FileText, Loader2, Trash2 } from "lucide-react";
import { Link } from "react-router-dom";
import { deleteDocument, getDocument, listDocuments } from "@/adapters/documents-api";
import { BrandMark } from "@/components/BrandMark";
import { ThemeToggle } from "@/components/theme-toggle";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { UserMenu } from "@/components/user-menu";
import { KIND_LABEL, type DocumentSummary } from "@/domain/documents";
import { type KindFilter, NO_PROJECT, projectLabel, projectOptions, sizeLabel, visibleDocuments } from "@/domain/library";
import { useProjectsStore } from "@/store/projects-store";
import { DocumentViewer } from "./DocumentViewer";
import { downloadDocument } from "./download";

const KINDS: { id: KindFilter; label: string }[] = [
  { id: "all", label: "All" },
  { id: "research", label: "Research" },
  { id: "plan", label: "Plans" },
];

type Loaded = { documents: DocumentSummary[] } | { error: string };

/** The person's own library: every research and plan the assistant wrote, kept on this machine. */
export function LibraryPage() {
  const projects = useProjectsStore((s) => s.projects);
  const loadProjects = useProjectsStore((s) => s.load);
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [kind, setKind] = useState<KindFilter>("all");
  const [project, setProject] = useState("all");
  const [opened, setOpened] = useState<DocumentSummary | null>(null);
  const [asking, setAsking] = useState<DocumentSummary | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const read = useCallback(
    () =>
      listDocuments()
        .then((documents): Loaded => ({ documents }))
        .catch((e: unknown): Loaded => ({ error: e instanceof Error ? e.message : "The library could not be read." })),
    [],
  );

  useEffect(() => {
    void loadProjects();
    let current = true;
    void read().then((result) => current && setLoaded(result));
    return () => {
      current = false;
    };
  }, [loadProjects, read]);

  const retry = () => {
    setLoaded(null);
    void read().then(setLoaded);
  };

  const names = useMemo(() => new Map(projects.map((p) => [p.id, p.name])), [projects]);
  const documents = useMemo(() => (loaded && "documents" in loaded ? loaded.documents : []), [loaded]);
  const shown = useMemo(() => visibleDocuments(documents, { kind, project }), [documents, kind, project]);
  const options = useMemo(() => projectOptions(documents, names), [documents, names]);
  const hasUnowned = documents.some((d) => !d.project_id);

  const download = async (doc: DocumentSummary) => {
    setNotice(null);
    try {
      downloadDocument(doc, (await getDocument(doc.id)).content);
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "The document could not be downloaded.");
    }
  };

  return (
    <div className="flex h-screen flex-col bg-background">
      <header className="sticky top-0 z-30 h-14 shrink-0 border-b border-border bg-background/85 backdrop-blur-xl">
        <div className="mx-auto flex h-full max-w-6xl items-center gap-3 px-4 sm:px-6 lg:px-8">
          <BrandMark className="size-7 text-foreground" />
          <span className="font-medium tracking-[-0.02em]">Masih Awam Workspace</span>
          <div className="ml-auto flex items-center gap-2">
            <ThemeToggle />
            <UserMenu />
          </div>
        </div>
      </header>

      <main className="flex-1 overflow-y-auto">
        <div className="mx-auto min-h-full w-full max-w-4xl border-x border-border/60 px-4 py-8 sm:px-6">
          <Link to="/projects" className="mb-4 inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground">
            <ArrowLeft className="size-4" /> Projects
          </Link>
          <h1 className="text-xl font-medium tracking-[-0.03em] sm:text-2xl">Library</h1>
          <p className="mt-1 mb-6 text-sm text-muted-foreground">
            The research and plans the assistant wrote for you. They are kept only on this machine, never on the assistant's server.
          </p>

          <div className="mb-4 flex flex-wrap items-center gap-3">
            <div role="group" aria-label="Kind" className="inline-flex rounded-md border p-0.5">
              {KINDS.map((k) => (
                <Button key={k.id} size="sm" variant={kind === k.id ? "secondary" : "ghost"} aria-pressed={kind === k.id} onClick={() => setKind(k.id)}>
                  {k.label}
                </Button>
              ))}
            </div>
            <label className="flex items-center gap-2 text-sm text-muted-foreground">
              Project
              <select
                value={project}
                onChange={(e) => setProject(e.target.value)}
                className="h-8 rounded-md border bg-background px-2 text-sm text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden"
              >
                <option value="all">All projects</option>
                {options.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.label}
                  </option>
                ))}
                {hasUnowned && <option value={NO_PROJECT}>No project</option>}
              </select>
            </label>
          </div>

          {notice && (
            <p role="alert" className="mb-3 text-sm text-destructive">
              {notice}
            </p>
          )}

          {loaded === null ? (
            <p className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Reading your library…
            </p>
          ) : "error" in loaded ? (
            <div role="alert" className="grid gap-2 text-sm">
              <p className="text-destructive">{loaded.error}</p>
              <div>
                <Button variant="outline" size="sm" onClick={retry}>
                  Try again
                </Button>
              </div>
            </div>
          ) : shown.length === 0 ? (
            <div className="workspace-dot-grid rounded-2xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
              {documents.length === 0
                ? "Nothing here yet. When the assistant researches a request in plan mode, the research is kept here."
                : "No document matches these filters."}
            </div>
          ) : (
            <ul className="grid gap-2.5">
              {shown.map((doc) => (
                <li key={doc.id} className="workspace-tile flex flex-wrap items-center gap-3 rounded-xl p-3.5 transition-colors hover:border-ring/40">
                  <FileText className="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <button type="button" onClick={() => setOpened(doc)} className="min-w-0 flex-1 text-left focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden">
                    <span className="block truncate font-medium tracking-[-0.01em]">{doc.title}</span>
                    <span className="block truncate font-mono text-[11px] text-muted-foreground tabular-nums">
                      {projectLabel(doc, names)} · {new Date(doc.updated_at).toLocaleString()} · {sizeLabel(doc.size)}
                    </span>
                  </button>
                  <Badge variant="secondary">{KIND_LABEL[doc.kind]}</Badge>
                  <Button variant="outline" size="icon-sm" aria-label={`Download ${doc.title}`} onClick={() => void download(doc)}>
                    <Download className="size-4" />
                  </Button>
                  <Button variant="outline" size="icon-sm" aria-label={`Delete ${doc.title}`} onClick={() => setAsking(doc)}>
                    <Trash2 className="size-4" />
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </main>

      {opened && <DocumentViewer summary={opened} onClose={() => setOpened(null)} />}
      {asking && (
        <ConfirmDelete
          title={asking.title}
          onClose={() => setAsking(null)}
          onConfirm={async () => {
            await deleteDocument(asking.id);
            setAsking(null);
            setLoaded((l) => (l && "documents" in l ? { documents: l.documents.filter((d) => d.id !== asking.id) } : l));
          }}
        />
      )}
    </div>
  );
}

function ConfirmDelete({ title, onClose, onConfirm }: { title: string; onClose: () => void; onConfirm: () => Promise<void> }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const confirm = async () => {
    setBusy(true);
    setError(null);
    try {
      await onConfirm();
    } catch (e) {
      setError(e instanceof Error ? e.message : "The document could not be deleted.");
      setBusy(false);
    }
  };
  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Delete this document?</DialogTitle>
          <DialogDescription>
            “{title}” is removed from this machine. The chat message that announced it stays, but its button no longer opens anything. It cannot be undone.
          </DialogDescription>
        </DialogHeader>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={onClose}>
            Cancel
          </Button>
          <Button variant="destructive" disabled={busy} onClick={() => void confirm()}>
            {busy && <Loader2 className="size-4 animate-spin" />} Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
