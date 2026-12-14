import { useState } from "react";
import { FileText } from "lucide-react";
import { KIND_LABEL } from "@/domain/documents";
import { useAssistantStore } from "@/store/assistant-store";
import { DocumentViewer } from "./DocumentViewer";
import { PlanBuildPanel } from "./PlanBuildPanel";

/** Under an assistant message that announced documents: one button per document, to open it from the chat. */
export function MessageDocuments({ messageId }: { messageId: string }) {
  const documents = useAssistantStore((s) => s.documentsByMessage[messageId]);
  const [openId, setOpenId] = useState<string | null>(null);
  if (!documents || documents.length === 0) return null;
  const open = documents.find((d) => d.id === openId);
  return (
    <>
      <div className="mt-2 flex flex-wrap gap-1.5 border-t pt-2">
        {documents.map((doc) => (
          <button
            key={doc.id}
            type="button"
            onClick={() => setOpenId(doc.id)}
            className="inline-flex max-w-full items-center gap-1.5 rounded-md border bg-background px-2 py-1 text-xs font-medium hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-hidden"
          >
            <FileText className="size-3.5 shrink-0 text-muted-foreground" />
            <span className="truncate">
              Open {KIND_LABEL[doc.kind].toLowerCase()}: {doc.title}
            </span>
          </button>
        ))}
      </div>
      {documents.filter((d) => d.kind === "plan" && d.name === "plan.md").map((d) => (
        <PlanBuildPanel key={d.id} doc={d} />
      ))}
      {open && <DocumentViewer summary={open} onClose={() => setOpenId(null)} />}
    </>
  );
}
