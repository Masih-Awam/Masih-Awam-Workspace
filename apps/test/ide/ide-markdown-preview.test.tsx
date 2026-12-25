// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { IdeMarkdownPreview } from "../../src/features/ide/IdeMarkdownPreview";

describe("IdeMarkdownPreview & IdeMermaidView", () => {
  it("renders GitHub-style Markdown, alerts, tables, task lists, safe links, and Mermaid SVG", () => {
    const md = [
      "# Project Architecture",
      "",
      "> [!NOTE]",
      "> Zero-dependency pretty preview.",
      "",
      "- [x] Initialized source",
      "- [ ] [Unsafe](javascript:alert(1))",
      "",
      "| Service | Port |",
      "| --- | --- |",
      "| Workspace | 8787 |",
      "",
      "```mermaid",
      "flowchart LR",
      "  A[Human] -->|edits| B(Repo)",
      "```",
    ].join("\n");

    const { container } = render(<IdeMarkdownPreview path="README.md" content={md} />);
    expect(screen.getByRole("heading", { level: 1, name: "Project Architecture" })).toBeInTheDocument();
    expect(screen.getByText("Zero-dependency pretty preview.")).toBeInTheDocument();
    expect(screen.getByText("Workspace")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Mermaid diagram" })).toBeInTheDocument();
    expect(container.querySelector("a[href^='javascript:']")).toBeNull();
  });

  it("renders standalone .mmd sequenceDiagram as visual SVG", () => {
    const mmd = [
      "sequenceDiagram",
      "  Client->>Server: GET /healthz",
      "  Server-->>Client: 200 ok",
    ].join("\n");

    render(<IdeMarkdownPreview path="docs/flow.mmd" content={mmd} />);
    expect(screen.getByRole("img", { name: "Mermaid sequence diagram" })).toBeInTheDocument();
    expect(screen.getByText("GET /healthz")).toBeInTheDocument();
  });
});
