import type { DocumentKind, DocumentSummary } from "./documents";

export type KindFilter = "all" | DocumentKind;

export interface LibraryFilter {
  kind: KindFilter;
  /** A project id, "all", or "none" for documents that belong to no project. */
  project: string;
}

export const NO_PROJECT = "none";

/** The documents a filter lets through, newest first (the server already sends them so; this keeps it true locally). */
export function visibleDocuments(documents: readonly DocumentSummary[], filter: LibraryFilter): DocumentSummary[] {
  return documents
    .filter((d) => filter.kind === "all" || d.kind === filter.kind)
    .filter((d) => filter.project === "all" || (filter.project === NO_PROJECT ? !d.project_id : d.project_id === filter.project))
    .slice()
    .sort((a, b) => b.updated_at.localeCompare(a.updated_at) || a.id.localeCompare(b.id));
}

/** The projects the documents belong to, for the filter: a known project by its name, a deleted one as such. */
export function projectOptions(
  documents: readonly DocumentSummary[],
  names: ReadonlyMap<string, string>,
): { id: string; label: string }[] {
  const ids = [...new Set(documents.map((d) => d.project_id).filter((id): id is string => Boolean(id)))];
  return ids.map((id) => ({ id, label: names.get(id) ?? "Deleted project" })).sort((a, b) => a.label.localeCompare(b.label) || a.id.localeCompare(b.id));
}

/** Where a document came from, in words. */
export function projectLabel(doc: Pick<DocumentSummary, "project_id">, names: ReadonlyMap<string, string>): string {
  return doc.project_id ? (names.get(doc.project_id) ?? "Deleted project") : "No project";
}

/** "12 KB" for a size given in characters; the library shows it so a person knows what a download weighs. */
export function sizeLabel(chars: number): string {
  if (chars < 1000) return `${chars} characters`;
  return `${Math.round(chars / 1000)} K characters`;
}
