import { describe, expect, it } from "vitest";
import { SHADCN_UI_COMPONENTS } from "@/domain/shadcn-catalog";
import { shadcnFieldsFor } from "@/domain/shadcn-props";

describe("shadcnFieldsFor", () => {
  it("covers all 68 catalog slugs and returns [] for unknown/undefined", () => {
    for (const spec of SHADCN_UI_COMPONENTS) {
      expect(shadcnFieldsFor(spec.slug).length, `missing fields for ${spec.slug}`).toBeGreaterThan(0);
    }
    expect(shadcnFieldsFor("unknown-slug")).toEqual([]);
    expect(shadcnFieldsFor(undefined)).toEqual([]);
  });

  it("exposes P0/P1/P2 variants, sizes, and states for core components", () => {
    const fieldKeys = (slug: string) => shadcnFieldsFor(slug).map((f) => f.key);
    const optionIds = (slug: string, key: string) =>
      (shadcnFieldsFor(slug).find((f) => f.key === key)?.options ?? []).map((o) => o.id);

    expect(fieldKeys("button")).toEqual(["variant", "size", "disabled", "loading"]);
    expect(optionIds("button", "size")).toEqual(["default", "sm", "lg", "icon", "icon-sm", "icon-lg"]);
    expect(optionIds("badge", "variant")).toEqual(["default", "secondary", "outline", "destructive", "success", "warning", "info"]);
    expect(optionIds("alert", "variant")).toEqual(["default", "destructive", "success", "warning", "info"]);
    expect(optionIds("toast", "variant")).toEqual(["default", "success", "info", "warning", "error", "loading"]);
    expect(optionIds("sonner", "variant")).toEqual(["default", "success", "info", "warning", "error", "loading"]);
    expect(optionIds("checkbox", "checked")).toEqual(["false", "true", "indeterminate"]);
    expect(fieldKeys("input")).toEqual(["disabled", "readOnly", "invalid", "onChange"]);
    expect(fieldKeys("textarea")).toEqual(["rows", "disabled", "readOnly", "invalid", "onChange"]);
    expect(fieldKeys("switch")).toEqual(["checked", "size", "disabled", "invalid", "onChange"]);
    expect(optionIds("tabs", "variant")).toEqual(["default", "line"]);
    expect(fieldKeys("accordion")).toEqual(["type", "collapsible", "disabled", "items"]);
    expect(fieldKeys("toggle")).toEqual(["variant", "size", "pressed", "disabled", "onChange"]);
    expect(fieldKeys("toggle-group")).toEqual(["type", "variant", "size", "orientation", "disabled", "items"]);
    expect(fieldKeys("progress")).toEqual(["variant", "indeterminate", "value"]);
    expect(fieldKeys("spinner")).toEqual(["size", "text"]);
    expect(optionIds("skeleton", "variant")).toEqual(["card", "text", "avatar", "list"]);
    expect(fieldKeys("avatar")).toEqual(["size", "status", "fallback"]);
    expect(fieldKeys("table")).toEqual(["tableStyle", "density", "stickyHeader", "loading", "emptyMessage", "columns"]);
    expect(fieldKeys("field")).toEqual(["orientation", "invalid", "disabled", "helperText", "errorText"]);

    expect(fieldKeys("sidebar")).toEqual(["variant", "collapsible", "side"]);
    expect(optionIds("sidebar", "variant")).toEqual(["sidebar", "floating", "inset"]);
    expect(optionIds("sidebar", "collapsible")).toEqual(["offcanvas", "icon", "none"]);
    expect(fieldKeys("item")).toEqual(["variant", "size"]);
    expect(optionIds("item", "size")).toEqual(["default", "sm", "xs"]);
    expect(fieldKeys("empty")).toEqual(["variant", "title", "description"]);
    expect(fieldKeys("card")).toEqual(["size", "variant"]);
    expect(optionIds("calendar", "mode")).toEqual(["single", "range", "multiple"]);
    expect(fieldKeys("calendar")).toContain("disabled");
    expect(optionIds("chart", "chartType")).toEqual(["bar", "line", "area", "pie", "donut"]);
    expect(optionIds("aspect-ratio", "ratio")).toEqual(["16/9", "4/3", "1/1", "21/9", "3/2"]);
    expect(fieldKeys("popover")).toContain("side");
    expect(fieldKeys("popover")).toContain("align");
    expect(fieldKeys("hover-card")).toContain("side");
    expect(fieldKeys("dropdown-menu")).toContain("align");
    expect(fieldKeys("pagination")).toContain("size");
    expect(optionIds("direction", "dir")).toEqual(["ltr", "rtl"]);
    expect(fieldKeys("input-group")).toEqual(["size", "disabled", "invalid"]);

    expect(fieldKeys("code-block")).toEqual(["language", "showLineNumbers", "copyable"]);
    expect(fieldKeys("label")).toEqual(["required", "disabled"]);
    expect(optionIds("scroll-area", "orientation")).toEqual(["both", "vertical", "horizontal"]);
    expect(optionIds("breadcrumb", "separator")).toEqual(["chevron", "slash", "dot"]);
    expect(fieldKeys("carousel")).toEqual(["orientation", "loop", "showDots"]);
    expect(fieldKeys("resizable")).toEqual(["orientation", "withHandle"]);
    expect(optionIds("kbd", "size")).toEqual(["sm", "default", "lg"]);
    expect(fieldKeys("form")).toEqual(["disabled"]);
    expect(optionIds("bubble", "variant")).toEqual(["incoming", "outgoing"]);
    expect(optionIds("marker", "variant")).toEqual(["default", "primary", "success", "warning", "destructive"]);
    expect(optionIds("trace", "status")).toEqual(["default", "running", "success", "warning", "error"]);
    expect(fieldKeys("attachment")).toEqual(["removable"]);
    expect(fieldKeys("message")).toEqual(["density"]);
  });
});
