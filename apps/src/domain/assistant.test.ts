import { describe, expect, it } from "vitest";
import {
  displayTextForChat,
  extractHexColors,
  isApprovalMarker,
  compactErrorSummary,
  parsePersistedError,
  parseModel,
  parseModelErrors,
  parseSpecBlocks,
  recommendedAnswers,
  type AssistantQuestion,
} from "./assistant";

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
