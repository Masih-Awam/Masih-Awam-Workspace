/**
 * The documents the assistant writes for a person (the research before a plan, later the plan). They are kept in the
 * person's own library on this machine; this is their shape and the rules for turning what the assistant delivers
 * into them.
 */
export type DocumentKind = "research" | "plan";

/** A document as a list shows it: no text. */
export interface DocumentSummary {
  id: string;
  project_id?: string;
  conversation_id?: string;
  message_id?: string;
  kind: DocumentKind;
  name: string;
  title: string;
  mime_type: string;
  /** Length of the text in characters. */
  size: number;
  created_at: string;
  updated_at: string;
}

/** A document with its text (untrusted: an AI that read web pages wrote it) and its structured form as JSON text. */
export interface LibraryDocument extends DocumentSummary {
  content: string;
  data?: string;
}

/** What is sent to save one. */
export interface DocumentInput {
  kind: DocumentKind;
  name: string;
  mime_type: "text/markdown";
  content: string;
  data?: string;
  title?: string;
  project_id?: string;
  conversation_id?: string;
  message_id?: string;
}

/** A file the assistant delivered in a stream: its name, media type and whole text. */
export interface DeliveredFile {
  name: string;
  mimeType: string;
  content: string;
}

/** The saved document a delivered readable file and its data become. */
export type DeliveredDocument = Pick<DocumentInput, "kind" | "name" | "content" | "data">;

const KINDS: readonly DocumentKind[] = ["research", "plan"];

/** The kind a file belongs to from its name (`research.md` and `research.json` are both research), or null. */
export function documentKindOf(name: string): DocumentKind | null {
  const base = name.replace(/\.[^.]+$/, "");
  return KINDS.find((kind) => kind === base) ?? null;
}

/**
 * Pairs what a turn delivered into documents: each readable Markdown file of a known kind, with the JSON file of the
 * same name as its structured data. Anything else (an unknown kind, a JSON with no Markdown) is left out. A file that
 * arrives twice counts once, the later one.
 */
export function pairDeliveredFiles(files: readonly DeliveredFile[]): DeliveredDocument[] {
  const latest = new Map<string, DeliveredFile>();
  for (const file of files) latest.set(file.name, file);
  const out: DeliveredDocument[] = [];
  for (const file of latest.values()) {
    const kind = documentKindOf(file.name);
    if (!kind || file.mimeType !== "text/markdown" || !file.content.trim()) continue;
    const data = latest.get(file.name.replace(/\.[^.]+$/, ".json"));
    out.push({ kind, name: file.name, content: file.content, ...(data && data.mimeType === "application/json" && data.content.trim() ? { data: data.content } : {}) });
  }
  return out;
}

export const KIND_LABEL: Record<DocumentKind, string> = { research: "Research", plan: "Plan" };

/** What the person is told about a document they open: where it is kept and why to read it with care. */
export const KIND_NOTICE: Record<DocumentKind, string> = {
  research: "Kept on this machine. It was written by the assistant from web sources, so check what matters.",
  plan: "Kept on this machine. The assistant wrote this plan from your answers, so check that it is what you want before anything is built.",
};

/**
 * A file name safe to download a document as: the title in lowercase letters, digits and hyphens, then `.md`. A title
 * with nothing usable in it falls back to the kind.
 */
export function downloadName(doc: Pick<DocumentSummary, "kind" | "title">): string {
  const slug = doc.title
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60)
    .replace(/-+$/g, "");
  return `${slug || doc.kind}.md`;
}

/** Groups a conversation's documents by the assistant message that announced them; documents of no message are left out. */
export function groupByMessage(documents: readonly DocumentSummary[]): Record<string, DocumentSummary[]> {
  const out: Record<string, DocumentSummary[]> = {};
  for (const doc of documents) {
    if (!doc.message_id) continue;
    (out[doc.message_id] ??= []).push(doc);
  }
  return out;
}
