import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { MarkdownText } from "@/features/assistant/MarkdownText";

describe("MarkdownText", () => {
  it("renders GFM tables with alignments, inline formatting, and escaped pipes", () => {
    const md = [
      "| Feature | Status | Count |",
      "| :--- | :---: | ---: |",
      "| **Auth** | `ready` | 12 |",
      "| Pipe \\| test | ~~old~~ | 3 |",
    ].join("\n");

    const html = renderToStaticMarkup(createElement(MarkdownText, { text: md }));
    expect(html).toContain("<table");
    expect(html).toContain("<thead");
    expect(html).toContain("<tbody");
    expect(html).toContain("<strong>Auth</strong>");
    expect(html).toContain(">ready</code>");
    expect(html).toContain("text-center");
    expect(html).toContain("text-right");
    expect(html).toContain("Pipe | test");
    expect(html).toContain("<del");
  });

  it("renders headings H1-H6, task checkboxes, code block language headers, and blocks javascript: links", () => {
    const md = [
      "#### Section Note",
      "- [x] Done task",
      "- [ ] Pending task",
      "",
      "```ts",
      "const x = 1;",
      "```",
      "",
      "[bad](javascript:alert(1)) and [good](https://example.com)",
    ].join("\n");

    const html = renderToStaticMarkup(createElement(MarkdownText, { text: md }));
    expect(html).toContain("Section Note");
    expect(html).toContain("✓");
    expect(html).toContain("Pending task");
    expect(html).toContain(">ts<");
    expect(html).toContain("const x = 1;");
    expect(html).not.toContain("javascript:alert");
    expect(html).toContain('href="https://example.com/"');
  });

  it("renders inline color swatches for hex codes", () => {
    const html = renderToStaticMarkup(createElement(MarkdownText, { text: "Primary: #4D5B1F and `#E8B923`" }));
    expect(html).toContain("background-color:#4D5B1F");
    expect(html).toContain("background-color:#E8B923");
  });
});
