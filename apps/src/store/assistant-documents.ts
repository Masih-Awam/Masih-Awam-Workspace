import * as documentsApi from "@/adapters/documents-api";
import type { AssistantEvent } from "@/domain/assistant";
import { type DeliveredFile, type DocumentSummary, pairDeliveredFiles } from "@/domain/documents";

/** The slice of the assistant store the sink writes to. */
interface Sink {
  getConversationId: () => string | null;
  getProjectId: () => string | undefined;
  /** Remember the saved documents of a message, so the chat can offer to open them. */
  remember: (messageId: string, documents: DocumentSummary[]) => void;
  fail: (message: string) => void;
}

/** What the person is told when a delivered document could not be kept; `what` is the kind ("research", "plan") or "document". */
const saveFailure = (error: unknown, what: string): string =>
  error instanceof documentsApi.DocumentApiError && error.code === "library_full"
    ? `The ${what} could not be saved: your library is full. Delete a document from the library and ask again.`
    : `The ${what} could not be saved to your library. It is gone from this chat, so ask again.`;

/**
 * Collects the files the assistant delivers during one turn and, when the turn ends, keeps them in the person's own
 * library on this machine. Nothing is stored by the assistant service. A failure to save is told, never silent.
 */
export function documentSink(sink: Sink) {
  const files: DeliveredFile[] = [];
  return {
    /** Takes a stream event; returns true when it was a delivered file. */
    add(event: AssistantEvent): boolean {
      if (event.type !== "document") return false;
      files.push({ name: event.name, mimeType: event.mimeType, content: event.content });
      return true;
    },
    /** The turn is done: save what was delivered, for the assistant message that announced it. */
    async save(messageId: string | undefined): Promise<void> {
      const documents = pairDeliveredFiles(files.splice(0));
      if (documents.length === 0) return;
      const conversationId = sink.getConversationId() ?? undefined;
      const projectId = sink.getProjectId();
      const saved: DocumentSummary[] = [];
      try {
        for (const doc of documents) {
          saved.push(
            await documentsApi.saveDocument({
              ...doc,
              mime_type: "text/markdown",
              ...(conversationId ? { conversation_id: conversationId } : {}),
              ...(messageId ? { message_id: messageId } : {}),
              ...(projectId ? { project_id: projectId } : {}),
            }),
          );
        }
      } catch (error) {
        sink.fail(saveFailure(error, documents.every((d) => d.kind === documents[0]!.kind) ? documents[0]!.kind : "document"));
      }
      if (saved.length > 0 && messageId) sink.remember(messageId, saved);
    },
  };
}
