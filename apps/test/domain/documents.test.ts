import { describe, expect, it } from "vitest";
import { documentKindOf, downloadName, groupByMessage, KIND_NOTICE, pairDeliveredFiles, type DeliveredFile } from "../../src/domain/documents";

const md = (name: string, content = "# Title\n\ntext"): DeliveredFile => ({ name, mimeType: "text/markdown", content });
const json = (name: string, content = '{"version":2}'): DeliveredFile => ({ name, mimeType: "application/json", content });

describe("document kinds", () => {
  it("knows research and plan from the file name, and nothing else", () => {
    expect(documentKindOf("research.md")).toBe("research");
    expect(documentKindOf("research.json")).toBe("research");
    expect(documentKindOf("plan.md")).toBe("plan");
    expect(documentKindOf("notes.md")).toBeNull();
    expect(documentKindOf("research")).toBe("research");
    expect(documentKindOf("../research.md")).toBeNull();
  });
});

describe("pairing what a turn delivered", () => {
  it("makes one document of the readable file, with the JSON of the same name as its data", () => {
    expect(pairDeliveredFiles([md("research.md"), json("research.json")])).toEqual([
      { kind: "research", name: "research.md", content: "# Title\n\ntext", data: '{"version":2}' },
    ]);
  });

  it("does not depend on the order the files arrive in", () => {
    expect(pairDeliveredFiles([json("research.json"), md("research.md")])).toHaveLength(1);
    expect(pairDeliveredFiles([json("research.json"), md("research.md")])[0]).toMatchObject({ data: '{"version":2}' });
  });

  it("keeps a readable file that has no data, and drops data that has no readable file", () => {
    expect(pairDeliveredFiles([md("research.md")])).toEqual([{ kind: "research", name: "research.md", content: "# Title\n\ntext" }]);
    expect(pairDeliveredFiles([json("research.json")])).toEqual([]);
  });

  it("leaves out unknown kinds, wrong media types and empty text", () => {
    expect(pairDeliveredFiles([md("notes.md")])).toEqual([]);
    expect(pairDeliveredFiles([{ name: "research.md", mimeType: "text/html", content: "<h1>x</h1>" }])).toEqual([]);
    expect(pairDeliveredFiles([md("research.md", "   \n ")])).toEqual([]);
    // Data of the wrong type, or empty, is not attached.
    expect(pairDeliveredFiles([md("research.md"), { name: "research.json", mimeType: "text/plain", content: "{}" }])[0]).not.toHaveProperty("data");
    expect(pairDeliveredFiles([md("research.md"), json("research.json", " ")])[0]).not.toHaveProperty("data");
  });

  it("counts a file delivered twice once, the later one, and keeps research and plan apart", () => {
    const out = pairDeliveredFiles([md("research.md", "# Old"), md("plan.md", "# Plan"), md("research.md", "# New")]);
    expect(out.map((d) => [d.kind, d.content])).toEqual([
      ["research", "# New"],
      ["plan", "# Plan"],
    ]);
  });
});

describe("download names and grouping", () => {
  const doc = (title: string, kind: "research" | "plan" = "research") => ({ kind, title });

  it("makes a safe file name from the title", () => {
    expect(downloadName(doc("Research: Buat Toko Online!"))).toBe("research-buat-toko-online.md");
    expect(downloadName(doc("Rencana Kéuangan / ../../etc"))).toBe("rencana-keuangan-etc.md");
    expect(downloadName(doc("   "))).toBe("research.md");
    expect(downloadName(doc("日本語", "plan"))).toBe("plan.md");
    expect(downloadName(doc("a".repeat(200)))).toBe(`${"a".repeat(60)}.md`);
  });

  it("groups by announcing message and leaves out documents of no message", () => {
    const base = { kind: "research" as const, name: "research.md", title: "T", mime_type: "text/markdown", size: 1, created_at: "x", updated_at: "x" };
    const grouped = groupByMessage([
      { ...base, id: "1", message_id: "m1" },
      { ...base, id: "2", message_id: "m2" },
      { ...base, id: "3", message_id: "m1", kind: "plan" },
      { ...base, id: "4" },
    ]);
    expect(Object.keys(grouped).sort()).toEqual(["m1", "m2"]);
    expect(grouped.m1!.map((d) => d.id)).toEqual(["1", "3"]);
  });
});

describe("what the person is told when they open a document", () => {
  it("says a plan is theirs to check, not that it came from web sources", () => {
    expect(KIND_NOTICE.research).toContain("web sources");
    expect(KIND_NOTICE.plan).not.toContain("web sources");
    expect(KIND_NOTICE.plan).toContain("before anything is built");
    for (const kind of ["research", "plan"] as const) expect(KIND_NOTICE[kind]).toContain("Kept on this machine");
  });
});
