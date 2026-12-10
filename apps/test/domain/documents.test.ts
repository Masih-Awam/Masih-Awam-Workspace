import { describe, expect, it } from "vitest";
import { documentKindOf, pairDeliveredFiles, type DeliveredFile } from "../../src/domain/documents";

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
