import { describe, expect, it } from "vitest";
import { shadcnFieldsFor } from "@/domain/shadcn-props";

describe("shadcnFieldsFor", () => {
  it("returns expected fields for every supported shadcn slug and [] for unknown/undefined", () => {
    const slugs = [
      "button",
      "badge",
      "typography",
      "alert",
      "checkbox",
      "switch",
      "toggle",
      "slider",
      "input",
      "textarea",
      "input-otp",
      "select",
      "native-select",
      "combobox",
      "radio-group",
      "calendar",
      "date-picker",
      "tabs",
      "accordion",
      "table",
      "data-table",
      "chart",
      "progress",
      "avatar",
      "sheet",
      "dialog",
      "alert-dialog",
      "drawer",
      "popover",
      "hover-card",
      "toast",
      "sonner",
      "tooltip",
      "dropdown-menu",
      "context-menu",
      "collapsible",
      "breadcrumb",
      "menubar",
      "navigation-menu",
      "toggle-group",
      "button-group",
      "resizable",
      "field",
      "command",
      "pagination",
      "carousel",
      "separator",
    ];
    for (const slug of slugs) {
      expect(shadcnFieldsFor(slug).length).toBeGreaterThan(0);
    }
    expect(shadcnFieldsFor("unknown-slug")).toEqual([]);
    expect(shadcnFieldsFor(undefined)).toEqual([]);
  });
});
