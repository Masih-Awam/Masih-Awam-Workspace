import { problemDetail } from "@/domain/assistant";
import type { DocumentInput, DocumentKind, DocumentSummary, LibraryDocument } from "@/domain/documents";

const JSON_HEADERS = { "Content-Type": "application/json" };

/** A failed library call, carrying the server's problem code so callers can tell "library full" from a real failure. */
export class DocumentApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "DocumentApiError";
  }
}

async function failure(response: Response): Promise<DocumentApiError> {
  const body: unknown = await response.json().catch(() => null);
  const code = body && typeof body === "object" ? String((body as Record<string, unknown>).code ?? "") : "";
  return new DocumentApiError(response.status, code, problemDetail(body));
}

export interface DocumentFilter {
  project?: string;
  conversation?: string;
  kind?: DocumentKind;
}

/** The person's documents, newest first, without their text. */
export async function listDocuments(filter: DocumentFilter = {}): Promise<DocumentSummary[]> {
  const query = new URLSearchParams();
  if (filter.project) query.set("project", filter.project);
  if (filter.conversation) query.set("conversation", filter.conversation);
  if (filter.kind) query.set("kind", filter.kind);
  const qs = query.toString();
  const response = await fetch(`/api/v1/documents${qs ? `?${qs}` : ""}`, { cache: "no-store" });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as DocumentSummary[];
}

export async function getDocument(id: string): Promise<LibraryDocument> {
  const response = await fetch(`/api/v1/documents/${encodeURIComponent(id)}`, { cache: "no-store" });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as LibraryDocument;
}

/** Keeps a document; the same conversation, message, kind and name replaces the earlier one. */
export async function saveDocument(input: DocumentInput): Promise<LibraryDocument> {
  const response = await fetch("/api/v1/documents", { method: "PUT", headers: JSON_HEADERS, body: JSON.stringify(input) });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as LibraryDocument;
}

/** Removes a document from this machine for good. A document that is already gone is not an error. */
export async function deleteDocument(id: string): Promise<void> {
  const response = await fetch(`/api/v1/documents/${encodeURIComponent(id)}`, { method: "DELETE", headers: JSON_HEADERS });
  if (!response.ok && response.status !== 404) throw await failure(response);
}
