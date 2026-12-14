import { describe, expect, it } from "vitest";
import type { DocumentSummary } from "../../src/domain/documents";
import { NO_PROJECT, projectLabel, projectOptions, sizeLabel, visibleDocuments } from "../../src/domain/library";

const doc = (id: string, patch: Partial<DocumentSummary> = {}): DocumentSummary => ({
  id, kind: "research", name: "research.md", title: id, mime_type: "text/markdown", size: 10, created_at: "2026-12-01T00:00:00Z", updated_at: "2026-12-01T00:00:00Z", ...patch,
});
const names = new Map([["p1", "Shop"], ["p2", "Clinic"]]);

describe("what the library shows", () => {
  const all = [
    doc("old", { project_id: "p1", updated_at: "2026-12-01T00:00:00Z" }),
    doc("new", { project_id: "p2", updated_at: "2026-12-09T00:00:00Z" }),
    doc("plan", { project_id: "p1", kind: "plan", updated_at: "2026-12-05T00:00:00Z" }),
    doc("loose", { updated_at: "2026-12-03T00:00:00Z" }),
  ];

  it("lists newest first", () => {
    expect(visibleDocuments(all, { kind: "all", project: "all" }).map((d) => d.id)).toEqual(["new", "plan", "loose", "old"]);
  });

  it("filters by kind and by project, including documents with no project", () => {
    expect(visibleDocuments(all, { kind: "plan", project: "all" }).map((d) => d.id)).toEqual(["plan"]);
    expect(visibleDocuments(all, { kind: "all", project: "p1" }).map((d) => d.id)).toEqual(["plan", "old"]);
    expect(visibleDocuments(all, { kind: "all", project: NO_PROJECT }).map((d) => d.id)).toEqual(["loose"]);
    expect(visibleDocuments(all, { kind: "research", project: "p1" }).map((d) => d.id)).toEqual(["old"]);
  });

  it("does not reorder what it is given", () => {
    const given = [...all];
    visibleDocuments(given, { kind: "all", project: "all" });
    expect(given.map((d) => d.id)).toEqual(["old", "new", "plan", "loose"]);
  });
});

describe("project names", () => {
  it("names a project, and says so when it was deleted", () => {
    expect(projectLabel({ project_id: "p1" }, names)).toBe("Shop");
    expect(projectLabel({ project_id: "gone" }, names)).toBe("Deleted project");
    expect(projectLabel({}, names)).toBe("No project");
  });

  it("offers each project once, by name, deleted ones included", () => {
    const options = projectOptions([doc("a", { project_id: "p2" }), doc("b", { project_id: "p1" }), doc("c", { project_id: "p1" }), doc("d", { project_id: "gone" }), doc("e")], names);
    expect(options).toEqual([
      { id: "p2", label: "Clinic" },
      { id: "gone", label: "Deleted project" },
      { id: "p1", label: "Shop" },
    ]);
  });
});

describe("size", () => {
  it("is in characters, rounded in thousands", () => {
    expect(sizeLabel(420)).toBe("420 characters");
    expect(sizeLabel(12_400)).toBe("12 K characters");
  });
});
