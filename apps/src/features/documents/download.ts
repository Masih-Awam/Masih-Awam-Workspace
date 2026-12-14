import { downloadName, type DocumentSummary } from "@/domain/documents";

/** Hands the person a document as a Markdown file: a local Blob, nothing is sent anywhere. */
export function downloadDocument(doc: Pick<DocumentSummary, "kind" | "title">, content: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: "text/markdown;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = downloadName(doc);
  link.rel = "noopener";
  document.body.appendChild(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
