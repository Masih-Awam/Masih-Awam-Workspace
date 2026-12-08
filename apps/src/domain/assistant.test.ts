import { describe, expect, it } from "vitest";
import {
  displayTextForChat,
  extractHexColors,
  isApprovalMarker,
  compactErrorSummary,
  parsePersistedError,
  parseModel,
  parseModelErrors,
  parseScreens,
  parseShell,
  parseSpecBlocks,
  recommendedAnswers,
  uiuxScreenIssues,
  type AssistantQuestion,
} from "./assistant";
import { composeUiuxHtml } from "./uiux-shell";
import { createProject } from "./factories";
import { newScreen } from "./ui";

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

  it("flags broken internal routes, raw Unicode UI emojis, and placeholder image URLs", () => {
    const base = createProject({ name: "Shop", description: "", kind: "uiux", stackId: "html", colorId: "amber" });
    const bad = {
      ...base,
      elements: [
        {
          ...newScreen("s1", "Home"),
          route: "/",
          html: '<!doctype html><html><body><a href="/missing">Go</a><img src="https://picsum.photos/400/300" alt="x"><p>🚀 Launch</p></body></html>',
        },
      ],
    };
    const issues = uiuxScreenIssues(bad, [bad]);
    expect(issues.some((i) => i.includes('missing route "/missing"'))).toBe(true);
    expect(issues.some((i) => i.includes("external placeholder image URL"))).toBe(true);
    expect(issues.some((i) => i.includes("raw Unicode emoji"))).toBe(true);

    const good = {
      ...base,
      elements: [
        { ...newScreen("s1", "Home"), route: "/", html: '<!doctype html><html><body><a href="/orders">Orders</a></body></html>' },
        { ...newScreen("s2", "Orders"), route: "/orders", html: "<!doctype html><html><body><h1>Orders</h1></body></html>" },
      ],
    };
    expect(uiuxScreenIssues(good, [good])).toEqual([]);
  });

  it("parses <shell> + shell='app' screens, composes HTML, and validates shell integrity", () => {
    const reply = [
      '<shell>\n<!doctype html><html><head><title>App</title></head><body><aside class="fixed"><a href="/dashboard">Dash</a></aside><main><!-- @slot:content --></main></body></html>\n</shell>',
      '<screen name="Dashboard" route="/dashboard" shell="app"><section>KPIs</section></screen>',
    ].join("\n\n");

    const shell = parseShell(reply);
    expect(shell).toContain("<!-- @slot:content -->");
    expect(displayTextForChat(reply)).toBe("");

    const screens = parseScreens(reply);
    expect(screens).toEqual([
      { name: "Dashboard", route: "/dashboard", html: "<section>KPIs</section>", shell: "app" },
    ]);

    const composed = composeUiuxHtml(
      { name: "Dashboard", route: "/dashboard", html: "<section>KPIs</section>", shell: "app" },
      shell ?? undefined,
    );
    expect(composed).toContain('window.__MAWAM_ROUTE__="/dashboard"');
    expect(composed).toContain("<title>Dashboard</title>");
    expect(composed).toContain("<section>KPIs</section>");
    expect(composed).toContain("data-mawam-nav-active");

    const base = createProject({ name: "ERP", description: "", kind: "uiux", stackId: "html", colorId: "amber" });
    const missingShell = {
      ...base,
      elements: [{ ...newScreen("s1", "Dashboard"), route: "/dashboard", shell: "app" as const, html: "<section>OK</section>" }],
    };
    expect(uiuxScreenIssues(missingShell, [missingShell]).some((i) => i.includes("no App Shell"))).toBe(true);

    const dupSidebar = {
      ...base,
      uiuxShell: shell ?? undefined,
      elements: [
        {
          ...newScreen("s1", "Dashboard"),
          route: "/dashboard",
          shell: "app" as const,
          html: '<aside class="fixed w-60"><a href="/dashboard">Dash</a></aside><section>OK</section>',
        },
      ],
    };
    expect(uiuxScreenIssues(dupSidebar, [dupSidebar]).some((i) => i.includes("must NOT repeat"))).toBe(true);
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

  it("flags unresolved molab:// images and wireframe leak copy in uiuxScreenIssues", () => {
    const base = createProject({ name: "Studio", description: "", kind: "uiux", stackId: "html", colorId: "amber" });
    const bad = {
      ...base,
      elements: [
        {
          ...newScreen("s1", "Home"),
          route: "/",
          html: '<html><body><img src="molab://img_1" alt="hero"/><p>Image to be supplied by studio</p></body></html>',
        },
      ],
    };
    const issues = uiuxScreenIssues(bad, [bad]);
    expect(issues.some((i) => i.includes("[error]") && i.includes("unresolved molab://"))).toBe(true);
    expect(issues.some((i) => i.includes("[warning]") && i.includes("placeholder/wireframe copy"))).toBe(true);

    const indoLeak = {
      ...base,
      elements: [{ ...newScreen("s2", "Footer"), route: "/footer", html: "<html><body><p>Alamat atelier: diisi atelier, Bandung</p></body></html>" }],
    };
    expect(uiuxScreenIssues(indoLeak, [indoLeak]).some((i) => i.includes("placeholder/wireframe copy"))).toBe(true);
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
