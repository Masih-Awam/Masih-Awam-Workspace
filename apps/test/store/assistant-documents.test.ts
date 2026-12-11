import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";
import type { DocumentInput, LibraryDocument } from "../../src/domain/documents";

const saveDocument = vi.fn<(input: DocumentInput) => Promise<LibraryDocument>>();
vi.mock("@/adapters/documents-api", () => ({
  DocumentApiError: class DocumentApiError extends Error {
    constructor(
      readonly status: number,
      readonly code: string,
      message: string,
    ) {
      super(message);
    }
  },
  saveDocument: (input: DocumentInput) => saveDocument(input),
}));

const { documentSink } = await import("../../src/store/assistant-documents");
const { DocumentApiError } = await import("@/adapters/documents-api");

const file = (name: string, mimeType: string, content: string): AssistantEvent => ({ type: "document", name, mimeType, content });

function setup() {
  const remembered: [string, unknown[]][] = [];
  const failures: string[] = [];
  const sink = documentSink({
    getConversationId: () => "conv-1",
    getProjectId: () => "proj-1",
    remember: (id, docs) => remembered.push([id, docs]),
    fail: (m) => failures.push(m),
  });
  return { sink, remembered, failures };
}

beforeEach(() => {
  saveDocument.mockReset();
  saveDocument.mockImplementation((input) => Promise.resolve({ id: "d1", kind: input.kind, name: input.name, title: "T", mime_type: "text/markdown", size: input.content.length, created_at: "x", updated_at: "x", content: input.content }));
});

describe("the document sink", () => {
  it("ignores events that are not delivered files", () => {
    const { sink } = setup();
    expect(sink.add({ type: "status", label: "x" })).toBe(false);
    expect(sink.add(file("research.md", "text/markdown", "# T"))).toBe(true);
  });

  it("saves the delivered research once the turn is done, for the message that announced it", async () => {
    const { sink, remembered, failures } = setup();
    sink.add(file("research.md", "text/markdown", "# Research: Shop\n\n1. A finding."));
    sink.add(file("research.json", "application/json", '{"version":2}'));
    await sink.save("msg-9");
    expect(saveDocument).toHaveBeenCalledTimes(1);
    expect(saveDocument).toHaveBeenCalledWith({
      kind: "research",
      name: "research.md",
      content: "# Research: Shop\n\n1. A finding.",
      data: '{"version":2}',
      mime_type: "text/markdown",
      conversation_id: "conv-1",
      message_id: "msg-9",
      project_id: "proj-1",
    });
    expect(remembered).toHaveLength(1);
    expect(remembered[0]![0]).toBe("msg-9");
    expect(failures).toEqual([]);
  });

  it("does nothing, and asks nothing of the library, when the turn delivered no file", async () => {
    const { sink, remembered } = setup();
    await sink.save("msg-1");
    expect(saveDocument).not.toHaveBeenCalled();
    expect(remembered).toEqual([]);
  });

  it("does not save the same delivery twice", async () => {
    const { sink } = setup();
    sink.add(file("research.md", "text/markdown", "# T"));
    await sink.save("m1");
    await sink.save("m1");
    expect(saveDocument).toHaveBeenCalledTimes(1);
  });

  it("says plainly when the library is full, and when saving fails for another reason", async () => {
    const full = setup();
    full.sink.add(file("research.md", "text/markdown", "# T"));
    saveDocument.mockRejectedValueOnce(new DocumentApiError(409, "library_full", "full"));
    await full.sink.save("m1");
    expect(full.failures[0]).toMatch(/library is full.*Delete a document/);
    expect(full.remembered).toEqual([]);

    const broken = setup();
    broken.sink.add(file("research.md", "text/markdown", "# T"));
    saveDocument.mockRejectedValueOnce(new Error("network"));
    await broken.sink.save("m1");
    expect(broken.failures[0]).toMatch(/could not be saved to your library/);
  });

  it("saves a delivered plan as a plan document, with its structured data, for the message that announced it", async () => {
    const { sink, remembered, failures } = setup();
    sink.add(file("plan.md", "text/markdown", "# Implementation plan: Shop\n\n**Screen 1 of 2: Catalog**"));
    sink.add(file("plan.json", "application/json", '{"version":1,"plan":{"screens":[]}}'));
    await sink.save("msg-10");
    expect(saveDocument).toHaveBeenCalledTimes(1);
    expect(saveDocument).toHaveBeenCalledWith({
      kind: "plan",
      name: "plan.md",
      content: "# Implementation plan: Shop\n\n**Screen 1 of 2: Catalog**",
      data: '{"version":1,"plan":{"screens":[]}}',
      mime_type: "text/markdown",
      conversation_id: "conv-1",
      message_id: "msg-10",
      project_id: "proj-1",
    });
    expect(failures).toEqual([]);
    expect(remembered).toHaveLength(1);
    expect(remembered[0]![0]).toBe("msg-10");
  });

  it("names a plan, not research, when a plan could not be saved", async () => {
    const { sink, failures } = setup();
    saveDocument.mockRejectedValueOnce(new DocumentApiError(409, "library_full", "full"));
    sink.add(file("plan.md", "text/markdown", "# Plan"));
    await sink.save("msg-11");
    expect(failures).toEqual(["The plan could not be saved: your library is full. Delete a document from the library and ask again."]);
    saveDocument.mockRejectedValueOnce(new Error("offline"));
    sink.add(file("research.md", "text/markdown", "# Research"));
    await sink.save("msg-12");
    expect(failures[1]).toBe("The research could not be saved to your library. It is gone from this chat, so ask again.");
  });
});
