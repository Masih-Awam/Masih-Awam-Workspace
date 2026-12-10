import { describe, expect, it } from "vitest";
import { friendlyFailureCopy } from "@/domain/assistant-failure-copy";
import { formatCausalError } from "@/store/assistant-trace";

const failure = (code: string, message: string) => ({
  origin: "nexus" as const,
  stage: "output_parsing",
  code,
  message,
  diagnostics: [],
  retryable: false,
  traceId: "77695177d05cdc16311c8509dd7a64bd",
  requestId: "r",
  turnId: "t",
});

describe("friendlyFailureCopy", () => {
  it("explains a prose-only reply by code, without the internal tag name", () => {
    const copy = friendlyFailureCopy("no_model_block_in_output");
    expect(copy).toContain("nothing was applied");
    expect(copy).toContain("Resume Build");
    expect(copy).not.toContain("<model>");
  });

  it("recognises the technical message when no code is available", () => {
    expect(friendlyFailureCopy(null, "Model output contained no <model> block to apply.")).toBe(friendlyFailureCopy("no_model_block_in_output"));
    expect(friendlyFailureCopy(undefined, "Provider returned empty output.")).toBe(friendlyFailureCopy("provider_empty_output"));
  });

  it("leaves every other failure to its own message", () => {
    expect(friendlyFailureCopy("budget_exceeded", "Budget exceeded")).toBeNull();
    expect(friendlyFailureCopy(null, "Some blocker")).toBeNull();
    expect(friendlyFailureCopy(null, undefined)).toBeNull();
  });
});

describe("formatCausalError with friendly copy", () => {
  it("shows the plain explanation and keeps the trace id for support", () => {
    const text = formatCausalError(failure("no_model_block_in_output", "Model output contained no <model> block to apply."), "x");
    expect(text).toContain("nothing was applied and your project is unchanged");
    expect(text).not.toContain("<model>");
    expect(text).toMatch(/\[Trace: 77695177d05cdc16311c8509dd7a64bd\]$/);
  });

  it("keeps technical message and diagnostics for failures without friendly copy", () => {
    const f = { ...failure("preflight_validation_failed", "Action X has no input"), diagnostics: ["Action X has no input", "second cause"] };
    expect(formatCausalError(f, "x")).toBe("Action X has no input (second cause) [Trace: 77695177d05cdc16311c8509dd7a64bd]");
  });
});
