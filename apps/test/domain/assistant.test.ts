import { describe, expect, it } from "vitest";
import {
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
  streamingScreenName,
  uiuxScreenIssues,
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
    expect(filterProjectsForPicker("chat", many, "").items).toHaveLength(5);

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

  it("parses <screen> blocks and validates UI/UX screens", async () => {
    const reply =
      'Created 2 screens.\n<screen name="Dashboard HR" route="/dashboard">\n```html\n<h1>Dashboard</h1>\n```\n</screen>\n<screen name=\'Absen PWA\'><div>Absen</div></screen>';
    expect(displayText(reply)).toBe("Created 2 screens.");
    expect(parseScreens(reply)).toEqual([
      { name: "Dashboard HR", route: "/dashboard", html: "<h1>Dashboard</h1>" },
      { name: "Absen PWA", route: "/absen-pwa", html: "<div>Absen</div>" },
    ]);
    expect(streamingScreenName('Intro\n<screen name="Payroll" route="/payroll"><h1>')).toBe("Payroll");
    expect(streamingScreenName(reply)).toBeNull();

    const { createProject } = await import("../../src/domain/factories");
    const { newScreen } = await import("../../src/domain/ui");
    const proj = createProject({ name: "HR", description: "", kind: "uiux", stackId: "html", colorId: "amber" });
    const bad = {
      ...proj,
      elements: [
        { ...newScreen("s1", "A"), route: "/a", html: '<!doctype html><html><link rel="stylesheet" href="tokens.css"><body>' },
        { ...newScreen("s2", "B"), route: "/a", html: "<div>ok</div>" },
      ],
    };
    const issues = uiuxScreenIssues(bad, [bad]);
    expect(issues.some((i) => i.includes("address /a"))).toBe(true);
    expect(issues.some((i) => i.includes("external local file"))).toBe(true);
    expect(issues.some((i) => i.includes("truncated/unclosed HTML"))).toBe(true);

    const good = {
      ...proj,
      elements: [{ ...newScreen("s1", "A"), route: "/a", html: "<!doctype html><html><body><h1>OK</h1></body></html>" }],
    };
    expect(uiuxScreenIssues(good, [good])).toEqual([]);

    const badMotion = {
      ...proj,
      elements: [
        {
          ...newScreen("m1", "Scene_1"),
          route: "/scene-1",
          html:
            '<!doctype html><html><body><nav>Menu</nav><svg viewBox="0 0 1920 1080"><text x="100" y="100">' +
            "A".repeat(95) +
            "</text></svg><script>window.__mawamTimeline={duration:12,fps:30,seek(){}};</script></body></html>",
        },
      ],
    };
    const motionIssues = uiuxScreenIssues(badMotion, [badMotion]);
    expect(motionIssues.some((i) => i.includes("web chrome"))).toBe(true);
    expect(motionIssues.some((i) => i.includes("long sentence"))).toBe(true);

    const goodMotion = {
      ...proj,
      elements: [
        {
          ...newScreen("m2", "Scene_2"),
          route: "/scene-2",
          html: '<!doctype html><html><body><svg viewBox="0 0 1920 1080"><text x="100" y="100">RAYLEIGH</text></svg><script>window.__mawamTimeline={duration:12,fps:30,seek(){}};</script></body></html>',
        },
      ],
    };
    expect(uiuxScreenIssues(goodMotion, [goodMotion])).toEqual([]);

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
