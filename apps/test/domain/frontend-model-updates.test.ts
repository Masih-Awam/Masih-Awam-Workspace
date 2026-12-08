import { describe, expect, it } from "vitest";
import { createProject } from "@/domain/factories";
import { compileFrontendModel, type ModelSpec } from "@/domain/frontend-model";
import type { BlockElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { validateProject } from "@/domain/validate";

const project = (): Project => createProject({ name: "Racik", description: "", kind: "frontend", stackId: "react", colorId: "blue" });

const BASE_SPEC: ModelSpec = {
  structures: [{ name: "Stat", fields: [{ name: "label", type: "text" }, { name: "value", type: "text" }] }],
  blocks: [
    {
      name: "StatCard",
      inputs: [{ name: "Data", type: "Stat" }],
      events: [{ name: "Picked" }],
      widgets: [
        {
          type: "container",
          name: "Card",
          classes: "rounded-xl p-4",
          children: [
            { type: "expression", name: "Label", props: { value: "Data.label" } },
            { type: "button", name: "Choose", props: { label: "Pilih" }, onClick: "Choose" },
          ],
        },
      ],
      actions: [{ name: "Choose", steps: [{ trigger: "Picked" }] }],
    },
  ],
};

describe("compileFrontendModel updates & removals", () => {
  it("applies top-level tokens (colors, fonts, radius) onto the project's designTokens element", () => {
    const proj = createProject({ name: "TokensApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const res = compileFrontendModel(
      {
        tokens: {
          colors: { primary: "#0016ec", background: "#f0f1fa" },
          fonts: { sans: "'DM Sans', sans-serif", mono: "'IBM Plex Mono', monospace" },
          radius: "1.25rem",
        },
      },
      proj,
    );
    expect(res.problems).toEqual([]);
    const tokensEl = res.elements.find((e) => e.kind === "designTokens");
    expect(tokensEl?.colors.primary).toBe("#0016ec");
    expect(tokensEl?.colors.background).toBe("#f0f1fa");
    expect(tokensEl?.fonts.sans).toBe("'DM Sans', sans-serif");
    expect(tokensEl?.fonts.mono).toBe("'IBM Plex Mono', monospace");
    expect(tokensEl?.radius).toBe("1.25rem");
  });

  it("removes obsolete structures, variables, and blocks listed in remove", () => {
    const proj = createProject({ name: "RemoveApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const first = compileFrontendModel(
      {
        structures: [
          { name: "PageIntro", fields: [{ name: "title", type: "text" }] },
          { name: "PageIntroContent", fields: [{ name: "title", type: "text" }] },
        ],
        variables: [{ name: "OldVar", type: "text", value: "hi" }],
      },
      proj,
    );
    const second = compileFrontendModel(
      { remove: { structures: ["PageIntro"], variables: ["OldVar"] } },
      { ...proj, elements: first.elements, folders: first.folders },
    );
    expect(second.problems).toEqual([]);
    expect(second.elements.some((e) => e.kind === "structure" && e.name === "PageIntro")).toBe(false);
    expect(second.elements.some((e) => e.kind === "clientVariable" && e.name === "OldVar")).toBe(false);
    expect(second.elements.some((e) => e.kind === "structure" && e.name === "PageIntroContent")).toBe(true);
  });

  it("preserves existing block input and event IDs when a block is updated", () => {
    const base = project();
    const initial = compileFrontendModel(BASE_SPEC, base);
    const compiledProj: Project = { ...base, elements: initial.elements, folders: initial.folders };
    const firstBlock = compiledProj.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "StatCard")!;
    const firstInputId = firstBlock.inputs[0]!.id;
    const firstEventId = firstBlock.events[0]!.id;

    const updated = compileFrontendModel(
      {
        blocks: [
          {
            name: "StatCard",
            inputs: [{ name: "Data", type: "Stat" }],
            events: [{ name: "Picked" }],
            widgets: [
              { type: "container", name: "Card", classes: "rounded-xl p-6", children: [{ type: "expression", name: "Label", props: { value: "Data.label" } }] },
            ],
          },
        ],
      },
      compiledProj,
    );
    expect(updated.problems).toEqual([]);
    const nextBlock = updated.elements.find((e): e is BlockElement => e.kind === "block" && e.name === "StatCard")!;
    expect(nextBlock.inputs[0]!.id).toBe(firstInputId);
    expect(nextBlock.events[0]!.id).toBe(firstEventId);
    const errors = validateProject({ ...compiledProj, elements: updated.elements }).filter((i) => i.severity === "error").map((i) => i.message);
    expect(errors).toEqual([]);
  });
});
