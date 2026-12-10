import { useEffect, useState } from "react";
import { Download, Loader2 } from "lucide-react";
import { getDocument } from "@/adapters/documents-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { KIND_LABEL, type DocumentSummary, type LibraryDocument } from "@/domain/documents";
import { MarkdownText } from "@/features/assistant/MarkdownText";
import { downloadDocument } from "./download";

type Loaded = { id: string; doc: LibraryDocument } | { id: string; error: string };

/**
 * Opens one document to read. Its text came from an AI that read web pages, so it is drawn by the same renderer the
 * chat uses: no raw HTML, links only to http(s) and opened with `noopener noreferrer`.
 */
export function DocumentViewer({ summary, onClose }: { summary: DocumentSummary; onClose: () => void }) {
  const [loaded, setLoaded] = useState<Loaded | null>(null);

  useEffect(() => {
    let current = true;
    getDocument(summary.id)
      .then((doc) => current && setLoaded({ id: summary.id, doc }))
      .catch((e: unknown) => current && setLoaded({ id: summary.id, error: e instanceof Error ? e.message : "The document could not be opened." }));
    return () => {
      current = false;
    };
  }, [summary.id]);

  const state = loaded?.id === summary.id ? loaded : null;
  const doc = state && "doc" in state ? state.doc : null;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex max-h-[85vh] flex-col gap-3 sm:max-w-3xl">
        <DialogHeader>
          <div className="flex items-center gap-2">
            <Badge variant="secondary">{KIND_LABEL[summary.kind]}</Badge>
            <span className="text-xs text-muted-foreground">{new Date(summary.updated_at).toLocaleString()}</span>
          </div>
          <DialogTitle>{summary.title}</DialogTitle>
          <DialogDescription>Kept on this machine. It was written by the assistant from web sources, so check what matters.</DialogDescription>
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-y-auto rounded-md border bg-card p-4">
          {doc ? (
            <MarkdownText text={doc.content} />
          ) : state && "error" in state ? (
            <p role="alert" className="text-sm text-destructive">
              {state.error}
            </p>
          ) : (
            <p className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Opening…
            </p>
          )}
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={!doc} onClick={() => doc && downloadDocument(summary, doc.content)}>
            <Download className="size-4" /> Download .md
          </Button>
          <Button onClick={onClose}>Close</Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
