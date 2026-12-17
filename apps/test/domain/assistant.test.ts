import { describe, expect, it } from "vitest";
import {
  routeBinding,
  connectUrl,
  parseEvents,
  parseStatus,
  problemDetail,
  validateNexusUrl,
  canApprove,
  compactErrorSummary,
  continueMessage,
  displayText,
  displayTextForChat,
  extractHexColors,
  isApprovalMarker,
  parseModel,
  parseModelErrors,
  parsePersistedError,
  parseScreens,
  parseSpecBlocks,
  projectsForMode,
  recommendedAnswers,
  sanitizeScreenName,
  specMarkdown,
  type AssistantQuestion,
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
    expect(
      parseStatus({
        configured: true,
        connected: false,
        connect_mode: "redirect",
        nexus_url: "https://nexus.example.com",
        client_id: "workspace",
      }),
    ).toEqual({
      configured: true,
      connected: false,
      connectMode: "redirect",
      nexusUrl: "https://nexus.example.com",
      clientId: "workspace",
    });
    expect(parseStatus({ configured: true, connected: false, connect_mode: "unknown" })).toEqual({
      configured: true,
      connected: false,
    });
    expect(parseStatus(null)).toEqual({ configured: false, connected: false });
    expect(parseStatus({ configured: "yes" })).toEqual({ configured: false, connected: false });
  });
});

describe("validateNexusUrl", () => {
  it("accepts running http(s) URLs and rejects empty, malformed, or repository URLs", () => {
    expect(validateNexusUrl("https://nexus.example.com")).toBeNull();
    expect(validateNexusUrl("http://localhost:8080")).toBeNull();
    expect(validateNexusUrl("")).toMatch(/server URL/i);
    expect(validateNexusUrl("not-a-url")).toMatch(/valid http/i);
    expect(validateNexusUrl("https://github.com/farismnrr/Masih-Awam-Nexus")).toMatch(/not a repository link/i);
    expect(validateNexusUrl("https://nexus.example.com?foo=1")).toMatch(/without query or fragment/i);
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

describe("assistant planner helpers", () => {
  it("extracts spec blocks with heading and line count while keeping chat text clean", () => {
    const reply = [
      "I drafted the requirements below.",
      '<spec phase="requirements">\n# Inventory App\n\n- Track stock\n- Alerts\n</spec>',
      "Please review.",
    ].join("\n\n");

    const blocks = parseSpecBlocks(reply);
    expect(blocks).toEqual([
      {
        phase: "requirements",
        content: "# Inventory App\n\n- Track stock\n- Alerts",
        heading: "Inventory App",
        lineCount: 4,
      },
    ]);

    expect(parseSpecBlocks('<spec phase="plan">\n# Unified Plan\n\n- Step 1\n</spec>')).toEqual([
      {
        phase: "requirements",
        content: "# Unified Plan\n\n- Step 1",
        heading: "Unified Plan",
        lineCount: 3,
      },
    ]);

    expect(displayTextForChat(reply)).toBe("I drafted the requirements below.\n\n\n\nPlease review.");
  });

  it("hides incomplete streaming <spec> and <questions> tags from chat text", () => {
    expect(displayTextForChat('Hello\n<spec phase="requirements">\n# Draft...')).toBe("Hello");
    expect(displayTextForChat('Hello\n<questions>[{"question":"Theme?"')).toBe("Hello");
  });

  it("detects concise approval markers", () => {
    expect(isApprovalMarker("[Approved requirements — building UI/UX screens]")).toBe(true);
    expect(isApprovalMarker("Approved, please build")).toBe(false);
  });

  it("extracts unique hex colors up to 5 for swatch previews", () => {
    expect(extractHexColors("Nordic Slate (#0F172A, #38BDF8, #0f172a, #F8FAFC)")).toEqual([
      "#0F172A",
      "#38BDF8",
      "#F8FAFC",
    ]);
  });

  it("picks recommended answers (or first option) for one-click defaults", () => {
    const questions: AssistantQuestion[] = [
      { question: "Palette?", options: ["Warm Clay", "(Recommended) Nordic Slate (#0F172A)"] },
      { question: "Density?", options: ["Compact", "Balanced"] },
    ];
    expect(recommendedAnswers(questions)).toEqual([
      { selected: ["(Recommended) Nordic Slate (#0F172A)"], other: "" },
      { selected: ["Compact"], other: "" },
    ]);
  });

  it("parses persisted turn errors and strips the marker from chat bubble text", () => {
    const standalone = "[Error: molab_unavailable] Molab /api/sessions returned HTTP 410.";
    expect(parsePersistedError(standalone)).toEqual({
      text: "",
      error: { code: "molab_unavailable", detail: "Molab /api/sessions returned HTTP 410." },
    });
    expect(displayTextForChat(standalone)).toBe("");

    const withPartial = "Partial draft here.\n\n[Error: model_failed] Stream interrupted.";
    expect(parsePersistedError(withPartial)).toEqual({
      text: "Partial draft here.",
      error: { code: "model_failed", detail: "Stream interrupted." },
    });
    expect(displayTextForChat(withPartial)).toBe("Partial draft here.");

    expect(parsePersistedError("Normal assistant reply")).toEqual({
      text: "Normal assistant reply",
      error: null,
    });

    expect(compactErrorSummary("molab_unavailable", "Molab image generator is unavailable: Molab /api/sessions returned HTTP 410..")).toEqual({
      title: "Image generator offline",
      reason: "Molab /api/sessions returned HTTP 410",
    });
    expect(compactErrorSummary("model_failed", "Provider timeout..")).toEqual({
      title: "Request failed",
      reason: "Provider timeout",
    });
  });

  it("recovers valid <model> JSON with stray trailing closing braces but still rejects real syntax errors", () => {
    const strayTrailing = '<model>{"screens":[{"name":"Home","route":"/"}]}]}</model>';
    expect(parseModel(strayTrailing)).toEqual({ screens: [{ name: "Home", route: "/" }] });
    expect(parseModelErrors(strayTrailing)).toEqual([]);

    const realError = '<model>{"screens":[{"name":"Home","route":"/"}]}foo</model>';
    expect(parseModel(realError)).toBeNull();
    expect(parseModelErrors(realError)).toHaveLength(1);
    expect(parseModelErrors(realError)[0]).toContain("Invalid <model> JSON");

    const missingQuote = '<model>{"screens":[{"name":"Home}]}</model>';
    expect(parseModel(missingQuote)).toBeNull();
    expect(parseModelErrors(missingQuote)).toHaveLength(1);
  });

  it("preserves and merges fontStylesheets and custom css across <model> blocks", () => {
    const batched = [
      '<model>{"fontStylesheets":["https://fonts.googleapis.com/css2?family=Space+Grotesk&display=swap"],"css":"@keyframes floatSlow { 0%,100% { transform: translateY(0); } 50% { transform: translateY(-8px); } }"}</model>',
      '<model>{"css":".animate-float { animation: floatSlow 4s ease-in-out infinite; }","screens":[{"name":"Home","route":"/"}]}</model>',
    ].join("\n");
    const parsed = parseModel(batched);
    expect(parsed?.fontStylesheets).toEqual(["https://fonts.googleapis.com/css2?family=Space+Grotesk&display=swap"]);
    expect(parsed?.css).toContain("@keyframes floatSlow");
    expect(parsed?.css).toContain(".animate-float");
  });

  it("merges top-level <model>.script across batches", () => {
    const batched = [
      '<model>{"script":"const { gsap } = libs;"}</model>',
      '<model>{"script":"gsap.from(\'.hero\', { opacity: 0 });","screens":[{"name":"Home","route":"/"}]}</model>',
    ].join("\n");
    const parsed = parseModel(batched);
    expect(parsed?.script).toContain("const { gsap } = libs;");
    expect(parsed?.script).toContain("gsap.from");
  });
});
