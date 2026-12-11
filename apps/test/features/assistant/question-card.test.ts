import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { AssistantQuestion } from "@/domain/assistant";
import { QuestionCard } from "@/features/assistant/AssistantMessageParts";

const STYLE_A = "Enterprise Dense: compact tables";
const STYLE_B = "Linear Precision: calm";
const render = (questions: AssistantQuestion[], disabled = false) => renderToStaticMarkup(createElement(QuestionCard, { questions, disabled, onSubmit: () => {} }));

describe("the question card", () => {
  const question: AssistantQuestion = {
    question: "Which look do you want?",
    options: [`(Recommended) ${STYLE_A}`, STYLE_B, "Swiss Monochrome: stark"],
    images: { [STYLE_A]: "/api/v1/ai/design-systems/enterprise-dense/image", [STYLE_B]: "/api/v1/ai/design-systems/linear-precision/image" },
  };

  it("shows a sample image beside each option that has one, from this server, and none for the others", () => {
    const html = render([question]);
    expect(html.match(/<img /g)).toHaveLength(2);
    expect(html).toContain('src="/api/v1/ai/design-systems/enterprise-dense/image"');
    expect(html).toContain('src="/api/v1/ai/design-systems/linear-precision/image"');
    expect(html).not.toMatch(/src="https?:/);
    // The images load as the person scrolls, and describe the style, not the picture.
    expect(html).toContain('loading="lazy"');
    expect(html).toContain('alt="Sample of Enterprise Dense"');
    expect(html).toContain("Swiss Monochrome: stark");
  });

  it("still shows every option, the recommended mark and the custom answer when no image is given", () => {
    const html = render([{ question: "Light or dark?", options: ["(Recommended) Light", "Dark"] }]);
    expect(html).not.toContain("<img");
    expect(html).toContain("Light");
    expect(html).toContain("Recommended");
    expect(html).toContain("Other (type your own)");
    expect(html).toContain("Submit answers");
  });
});
