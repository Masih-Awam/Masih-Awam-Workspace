import { describe, expect, it } from "vitest";
import { buildShadcnChildren } from "@/domain/shadcn-templates";

describe("buildShadcnChildren", () => {
  it("builds default child widgets for every supported shadcn container slug and [] for unknown", () => {
    const slugs = [
      "card",
      "form",
      "questionnaire",
      "field",
      "empty",
      "dialog",
      "alert-dialog",
      "sheet",
      "drawer",
      "sidebar",
      "item",
      "button-group",
      "input-group",
      "collapsible",
      "scroll-area",
      "resizable",
      "aspect-ratio",
      "message",
      "bubble",
      "attachment",
      "trace",
      "direction",
      "message-scroller",
    ];
    for (const slug of slugs) {
      const children = buildShadcnChildren(slug, ["CardTitle1"]);
      expect(children.length).toBeGreaterThan(0);
    }
    expect(buildShadcnChildren("unknown-slug", [])).toEqual([]);
  });
});
