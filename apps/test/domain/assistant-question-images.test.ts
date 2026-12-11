import { describe, expect, it } from "vitest";
import { optionImage, parseQuestions, pendingQuestionsOf, styleImageUrl, type AssistantMessage } from "../../src/domain/assistant";

const block = (items: unknown): string => `Before planning, a few questions.\n\n<questions>${JSON.stringify(items)}</questions>`;
const STYLE = "Enterprise Dense: compact tables";

describe("the address of a style image", () => {
  it("is on this server, built from the style id the assistant names", () => {
    expect(styleImageUrl("/assets/design-systems/enterprise-dense.png")).toBe("/api/v1/ai/design-systems/enterprise-dense/image");
    expect(styleImageUrl("/assets/design-systems/linear-precision.png")).toBe("/api/v1/ai/design-systems/linear-precision/image");
  });

  it("is nothing for any other path, host or type, since the text came from a model", () => {
    for (const bad of [
      "https://evil.example/assets/design-systems/enterprise-dense.png",
      "//evil.example/x.png",
      "/assets/design-systems/../secret.png",
      "/assets/design-systems/Enterprise.png",
      "/assets/design-systems/enterprise-dense.png?x=1",
      "/assets/design-systems/enterprise-dense.svg",
      "/assets/other/enterprise-dense.png",
      "/assets/design-systems/a--b.png",
      "/assets/design-systems/.png",
      `/assets/design-systems/${"a".repeat(130)}.png`,
      "javascript:alert(1)",
      "",
      null,
      42,
      { path: "/assets/design-systems/enterprise-dense.png" },
    ]) {
      expect(styleImageUrl(bad), String(bad)).toBeNull();
    }
  });
});

describe("question images", () => {
  const image = "/assets/design-systems/enterprise-dense.png";

  it("are read by the option's text and given as addresses on this server, while options stay plain strings", () => {
    const [q] = parseQuestions(block([{ question: "Which look?", options: [`(Recommended) ${STYLE}`, "Linear Precision: calm"], images: { [STYLE]: image } }]));
    expect(q!.options).toEqual([`(Recommended) ${STYLE}`, "Linear Precision: calm"]);
    expect(q!.images).toEqual({ [STYLE]: "/api/v1/ai/design-systems/enterprise-dense/image" });
    expect(optionImage(q!, `(Recommended) ${STYLE}`)).toBe("/api/v1/ai/design-systems/enterprise-dense/image");
    expect(optionImage(q!, STYLE)).toBe("/api/v1/ai/design-systems/enterprise-dense/image");
    expect(optionImage(q!, "Linear Precision: calm")).toBeUndefined();
  });

  it("also work when the key carries the recommended mark", () => {
    const [q] = parseQuestions(block([{ question: "Which look?", options: [`(Recommended) ${STYLE}`, "Other look"], images: { [`(Recommended) ${STYLE}`]: image } }]));
    expect(q!.images).toEqual({ [STYLE]: "/api/v1/ai/design-systems/enterprise-dense/image" });
  });

  it("keep only options the question has and paths that are style images", () => {
    const [q] = parseQuestions(
      block([
        {
          question: "Which look?",
          options: [STYLE, "Linear Precision: calm"],
          images: { [STYLE]: image, "Linear Precision: calm": "https://evil.example/x.png", "An option nobody offered": "/assets/design-systems/swiss-monochrome.png" },
        },
      ]),
    );
    expect(q!.images).toEqual({ [STYLE]: "/api/v1/ai/design-systems/enterprise-dense/image" });
  });

  it("are left out when there is nothing usable, and a question without them is as before", () => {
    const plain = parseQuestions(block([{ question: "Light or dark?", options: ["Light", "Dark"] }]));
    expect(plain).toEqual([{ question: "Light or dark?", options: ["Light", "Dark"] }]);
    for (const images of [[], "x", 7, null, {}, { Light: "nope" }]) {
      const [q] = parseQuestions(block([{ question: "Light or dark?", options: ["Light", "Dark"], images }]));
      expect(q, JSON.stringify(images)).toEqual({ question: "Light or dark?", options: ["Light", "Dark"] });
    }
  });

  it("keep the question working when only some options have an image", () => {
    const [q] = parseQuestions(block([{ question: "Which look?", options: [STYLE, "Plain option"], multiSelect: true, images: { [STYLE]: image } }]));
    expect(q).toMatchObject({ question: "Which look?", multiSelect: true });
    expect(optionImage(q!, "Plain option")).toBeUndefined();
  });
});

describe("the questions a person still has to answer", () => {
  const asked = block([{ question: "Light or dark?", options: ["Light", "Dark"] }]);
  const assistant = (content: string): AssistantMessage => ({ id: "a", role: "assistant", content });
  const user: AssistantMessage = { id: "u", role: "user", content: "hi" };

  it("are those of the last message when it is the assistant's and its reply is finished", () => {
    expect(pendingQuestionsOf([user, assistant(asked)], false, null)).toHaveLength(1);
  });

  it("are none once the person has replied, while a reply is being written, or when nothing was asked", () => {
    expect(pendingQuestionsOf([assistant(asked), user], false, null)).toEqual([]);
    expect(pendingQuestionsOf([assistant(asked)], true, null)).toEqual([]);
    expect(pendingQuestionsOf([assistant(asked)], false, "writing")).toEqual([]);
    expect(pendingQuestionsOf([assistant("A plain answer.")], false, null)).toEqual([]);
    expect(pendingQuestionsOf([], false, null)).toEqual([]);
  });

  it("look only at the last message, so an old card does not lock the chat box", () => {
    expect(pendingQuestionsOf([assistant(asked), user, assistant("Thank you.")], false, null)).toEqual([]);
  });
});
