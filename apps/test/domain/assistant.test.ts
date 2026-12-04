import { describe, expect, it } from "vitest";
import {
  connectUrl,
  parseEvents,
  parseStatus,
  problemDetail,
  canApprove,
  continueMessage,
  displayText,
  projectsForMode,
  specMarkdown,
  type Spec,
} from "../../src/domain/assistant";

describe("parseStatus", () => {
  it("reads only what the server says, defaulting to off", () => {
    expect(parseStatus({ configured: true, connected: true, email: "a@b.c" })).toEqual({
      configured: true,
      connected: true,
      email: "a@b.c",
    });
    expect(parseStatus(null)).toEqual({ configured: false, connected: false });
    expect(parseStatus({ configured: "yes" })).toEqual({ configured: false, connected: false });
  });
});

describe("connectUrl", () => {
  it("returns to a path on this Workspace only", () => {
    expect(connectUrl("/projects/p1?tab=data")).toBe("/api/ai/connect?return_to=%2Fprojects%2Fp1%3Ftab%3Ddata");
    expect(connectUrl("//evil.example")).toBe("/api/ai/connect?return_to=%2Fprojects");
    expect(connectUrl("https://evil.example")).toBe("/api/ai/connect?return_to=%2Fprojects");
  });
});

describe("parseEvents", () => {
  it("returns complete events and keeps the unfinished rest", () => {
    const first = parseEvents('data: {"type":"delta","text":"Hel"}\n\ndata: {"type":"del');
    expect(first.events).toEqual([{ type: "delta", text: "Hel" }]);
    expect(parseEvents(first.rest + 'ta","text":"lo"}\n\n').events).toEqual([{ type: "delta", text: "lo" }]);
    expect(parseEvents("data: nope\n\n").events).toEqual([]);
  });
});

describe("problemDetail", () => {
  it("uses the server's sentence when there is one", () => {
    expect(problemDetail({ detail: "Connect your Masih Awam account to use the assistant." })).toBe(
      "Connect your Masih Awam account to use the assistant.",
    );
    expect(problemDetail("garbage")).toBe("The assistant is not available right now.");
  });
});

describe("assistant focus", () => {
  it("offers UI/UX projects only, and reads a saved conversation's focus", async () => {
    const { focusOf, projectsForMode, activeProjectIdFromPath, filterProjectsForPicker } = await import(
      "../../src/domain/assistant"
    );
    const projects = [
      { id: "a", name: "Cafe", kind: "uiux" },
      { id: "b", name: "Orders DB", kind: "database" },
    ];
    expect(projectsForMode("uiux", projects).map((p) => p.id)).toEqual(["a"]);
    expect(
      focusOf({ id: "c1", title: "t", context: { mode: "uiux", project: { id: "a", name: "Cafe" } } }),
    ).toEqual({ mode: "uiux", project: { id: "a", name: "Cafe" } });
    expect(focusOf({ id: "c1b", title: "t", context: { mode: "uiux", project: null } })).toBeNull();
    expect(focusOf({ id: "c1c", title: "t", context: { mode: "planner", project: null } })).toEqual({
      mode: "planner",
      project: null,
    });
    expect(focusOf({ id: "c2", title: "t", context: null })).toBeNull();
    expect(focusOf({ id: "c3", title: "t", context: { mode: "retired", project: { id: "a", name: "x" } } })).toBeNull();

    expect(activeProjectIdFromPath("/projects/erp-hr")).toBe("erp-hr");
    expect(activeProjectIdFromPath("/projects/erp-hr/preview")).toBe("erp-hr");
    expect(activeProjectIdFromPath("/projects")).toBeNull();
    expect(activeProjectIdFromPath("/")).toBeNull();

    const many = Array.from({ length: 8 }, (_, i) => ({ id: `p-${i}`, name: `Project ${i}`, kind: "backend" }));
    const recent = filterProjectsForPicker("planner", many, "");
    expect(recent.items).toHaveLength(5);
    expect(recent.total).toBe(8);
    expect(recent.truncated).toBe(true);

    const search = filterProjectsForPicker("planner", many, "p-7");
    expect(search.items.map((p) => p.id)).toEqual(["p-7"]);
    expect(search.truncated).toBe(false);
  });
});

describe("planner", () => {
  const spec = (over: Partial<Spec> = {}): Spec => ({ phase: "requirements", requirements: "", design: "", tasks: "", ...over });

  it("works on any project", () => {
    const projects = [{ kind: "uiux" }, { kind: "database" }];
    expect(projectsForMode("planner", projects)).toHaveLength(2);
    expect(projectsForMode("uiux", projects)).toEqual([{ kind: "uiux" }]);
  });

  it("approves only a written phase, and asks for the next", () => {
    expect(canApprove(null)).toBe(false);
    expect(canApprove(spec())).toBe(false);
    expect(canApprove(spec({ requirements: "R" }))).toBe(true);
    expect(canApprove(spec({ phase: "done", tasks: "T" }))).toBe(false);
    expect(continueMessage("design")).toBe("Approved. Please write the design now.");
    expect(continueMessage("done")).toBeNull();
  });

  it("exports the written phases as Markdown", () => {
    expect(specMarkdown("Shop", spec({ phase: "design", requirements: " R \n" }))).toBe("# Shop\n\n## Requirements\n\nR\n");
  });

  it("shows replies without the spec markers", () => {
    expect(displayText('Here:\n<spec phase="requirements">\n## Goal\n</spec>\nOK?')).toBe("Here:\n## Goal\nOK?");
  });
});
