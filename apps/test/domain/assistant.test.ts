import { describe, expect, it } from "vitest";
import {
  routeBinding,
  connectUrl,
  parseEvents,
  parseStatus,
  problemDetail,
  canApprove,
  continueMessage,
  displayText,
  parseScreens,
  projectsForMode,
  sanitizeScreenName,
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
    expect(parseStatus({ configured: true, connected: true, connect_mode: "device", email: "a@b.c" })).toEqual({
      configured: true,
      connected: true,
      connectMode: "device",
      email: "a@b.c",
    });
    expect(parseStatus({ configured: true, connected: false, connect_mode: "redirect" })).toEqual({
      configured: true,
      connected: false,
      connectMode: "redirect",
    });
    expect(parseStatus({ configured: true, connected: false, connect_mode: "unknown" })).toEqual({
      configured: true,
      connected: false,
    });
    expect(parseStatus(null)).toEqual({ configured: false, connected: false });
    expect(parseStatus({ configured: "yes" })).toEqual({ configured: false, connected: false });
  });
});

describe("connectUrl", () => {
  it("returns to a path on this Workspace only", () => {
    expect(connectUrl("/projects/p1?tab=data")).toBe("/api/v1/ai/connect?return_to=%2Fprojects%2Fp1%3Ftab%3Ddata");
    expect(connectUrl("//evil.example")).toBe("/api/v1/ai/connect?return_to=%2Fprojects");
    expect(connectUrl("https://evil.example")).toBe("/api/v1/ai/connect?return_to=%2Fprojects");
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
  it("offers active projects, and reads a saved conversation's focus", async () => {
    const { focusOf, projectsForMode, activeProjectIdFromPath, isProjectRouteLocked, filterProjectsForPicker } = await import(
      "../../src/domain/assistant"
    );
    const projects = [
      { id: "a", name: "Cafe", kind: "frontend" },
      { id: "b", name: "Orders DB", kind: "database" },
    ];
    expect(projectsForMode("planner", projects).map((p) => p.id)).toEqual(["a", "b"]);
    expect(
      focusOf({ id: "c1", title: "t", context: { mode: "planner", project: { id: "a", name: "Cafe" } } }),
    ).toEqual({ mode: "planner", project: { id: "a", name: "Cafe" } });
    expect(focusOf({ id: "c1b", title: "t", context: { mode: "planner", project: null } })).toEqual({
      mode: "planner",
      project: null,
    });
    expect(focusOf({ id: "c2", title: "t", context: null })).toBeNull();
    expect(focusOf({ id: "c3", title: "t", context: { mode: "retired", project: { id: "a", name: "x" } } })).toBeNull();

    expect(activeProjectIdFromPath("/projects/erp-hr")).toBe("erp-hr");
    expect(activeProjectIdFromPath("/projects/erp-hr/preview")).toBe("erp-hr");
    expect(activeProjectIdFromPath("/projects")).toBeNull();
    expect(activeProjectIdFromPath("/")).toBeNull();

    expect(isProjectRouteLocked("/projects/erp-hr")).toBe(true);
    expect(isProjectRouteLocked("/projects/erp-hr/preview")).toBe(true);
    expect(isProjectRouteLocked("/projects")).toBe(false);
    expect(isProjectRouteLocked("/library")).toBe(false);
    expect(isProjectRouteLocked("/")).toBe(false);

    const many = Array.from({ length: 8 }, (_, i) => ({ id: `p-${i}`, name: `Project ${i}`, kind: "backend" }));
    const recent = filterProjectsForPicker("planner", many, "");
    expect(recent.items).toHaveLength(5);
    expect(recent.total).toBe(8);
    expect(recent.truncated).toBe(true);
    expect(filterProjectsForPicker("chat", many, "").items).toHaveLength(5);

    const search = filterProjectsForPicker("planner", many, "p-7");
    expect(search.items.map((p) => p.id)).toEqual(["p-7"]);
    expect(search.truncated).toBe(false);
  });
});

describe("planner", () => {
  const spec = (over: Partial<Spec> = {}): Spec => ({ phase: "requirements", requirements: "", design: "", tasks: "", ...over });

  it("works on any project", () => {
    const projects = [{ kind: "frontend" }, { kind: "database" }];
    expect(projectsForMode("planner", projects)).toHaveLength(2);
  });

  it("approves only a written phase, and asks for the next", () => {
    expect(canApprove(null)).toBe(false);
    expect(canApprove(spec())).toBe(false);
    expect(canApprove(spec({ requirements: "R" }))).toBe(true);
    expect(canApprove(spec({ phase: "done", tasks: "T" }))).toBe(false);
    expect(continueMessage("design")).toBe("Approved. Please write the design now.");
    expect(continueMessage("done")).toBeNull();
  });

  it("parses <model> blocks and sanitizes screen names", () => {
    const reply = 'Created model.\n<model>{"screens":[{"name":"Dashboard HR","route":"/dashboard"}]}</model>';
    expect(displayText(reply)).toBe("Created model.");
    expect(parseScreens(reply)).toHaveLength(1);

    expect(sanitizeScreenName("Dashboard HR")).toBe("Dashboard_HR");
    expect(sanitizeScreenName("2FA TOTP")).toBe("Screen_2FA_TOTP");
    expect(sanitizeScreenName("   ")).toBe("Screen");
  });

  it("exports the written phases as Markdown", () => {
    expect(specMarkdown("Shop", spec({ phase: "done", requirements: " R \n" }))).toBe("# Shop\n\nR\n");
    expect(specMarkdown("Shop", spec({ phase: "done", requirements: " R ", design: " D " }))).toBe(
      "# Shop\n\n## Requirements\n\nR\n\n## Design\n\nD\n",
    );
  });

  it("shows replies without the spec markers", () => {
    expect(displayText('Here:\n<spec phase="requirements">\n## Goal\n</spec>\nOK?')).toBe("Here:\n## Goal\nOK?");
    expect(displayText('Research summary.\n<questions>[{"question":"Q?","options":["A"]}]</questions>')).toBe(
      "Research summary.",
    );
    expect(displayText('Streaming...\n<questions>[{"question":"Q?')).toBe("Streaming...");
  });

  it("parses structured planner questions and formats answers", async () => {
    const { parseQuestions, formatQuestionAnswers } = await import("../../src/domain/assistant");
    const qs = parseQuestions(
      'Summary\n<questions>[{"question":"Auth?","options":["(Recommended) OIDC","Session","Other"]},{"question":"Modules?","multiSelect":true,"options":["Leave","Payroll"]}]</questions>',
    );
    expect(qs).toEqual([
      { question: "Auth?", options: ["(Recommended) OIDC", "Session"] },
      { question: "Modules?", multiSelect: true, options: ["Leave", "Payroll"] },
    ]);
    expect(parseQuestions("<questions>not-json</questions>")).toEqual([]);
    expect(parseQuestions('<questions>\n```json\n[{"question":"DB?","options":["Postgres"]}]\n```\n</questions>')).toEqual([
      { question: "DB?", options: ["Postgres"] },
    ]);
    expect(
      formatQuestionAnswers(qs, [
        { selected: ["(Recommended) OIDC"], other: "" },
        { selected: ["Leave"], other: "Attendance" },
      ]),
    ).toBe("1. Auth?\n   Answer: (Recommended) OIDC\n\n2. Modules?\n   Answer: Leave, Attendance");
  });
});

describe("routeBinding", () => {
  const projects = [
    { id: "a", name: "Shop", kind: "frontend" },
    { id: "b", name: "Api", kind: "backend" },
  ];
  const base = { routeProjectId: null, wasInStudio: false, projects, projectsReady: true, current: null };

  it("follows the project open in Studio", () => {
    expect(routeBinding({ ...base, routeProjectId: "a" })).toEqual({ action: "bind", project: { id: "a", name: "Shop", kind: "frontend" } });
  });

  it("waits for the list before judging a Studio project it cannot find yet, then clears it when the list is ready and it is not there", () => {
    expect(routeBinding({ ...base, routeProjectId: "zzz", projectsReady: false })).toEqual({ action: "keep" });
    expect(routeBinding({ ...base, routeProjectId: "zzz" })).toEqual({ action: "clear" });
  });

  it("keeps the project the person chose on the projects page, also when the list reloads", () => {
    expect(routeBinding({ ...base, current: { id: "b" } })).toEqual({ action: "keep" });
    expect(routeBinding({ ...base, current: { id: "b" }, projects: [...projects], projectsReady: false })).toEqual({ action: "keep" });
  });

  it("clears the project when they leave Studio for the projects page", () => {
    expect(routeBinding({ ...base, wasInStudio: true, current: { id: "a" } })).toEqual({ action: "clear" });
  });

  it("clears a chosen project that no longer exists, and leaves an empty choice alone", () => {
    expect(routeBinding({ ...base, current: { id: "gone" } })).toEqual({ action: "clear" });
    expect(routeBinding(base)).toEqual({ action: "keep" });
  });
});
