import { describe, expect, it } from "vitest";
import { applyStyleToClasses, styleFromClasses } from "../../src/domain/tailwind-style";
import { tailwindTheme as theme } from "../../src/lib/tailwind-theme";

const read = (classes: string) => styleFromClasses(classes, theme);
const edit = (classes: string, change: (style: ReturnType<typeof read>) => ReturnType<typeof read>) => applyStyleToClasses(classes, change(read(classes)), theme);

describe("classes as the controls see them", () => {
  it("reads what a button starts with", () => {
    const style = read("inline-flex items-center justify-center rounded-md bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700");
    expect(style.padding?.desktop).toEqual({ left: "16px", right: "16px", top: "8px", bottom: "8px" });
    expect(style.background?.desktop).toBe("#155dfc");
    expect(style.borderRadius?.desktop).toBe("6px");
    expect(style.fontSize?.desktop).toBe("14px");
    expect(style.fontWeight?.desktop).toBe("500");
    expect(style.color?.desktop).toBe("#ffffff");
    expect(style.layout?.desktop).toBe("row");
    expect(style.alignItems?.desktop).toBe("center");
    expect(style.justifyContent?.desktop).toBe("center");
  });

  it("reads brackets, fractions, layouts and the screen sizes", () => {
    const style = read("flex flex-col gap-[18px] w-1/2 max-w-[640px] tablet:p-2 mobile:p-[3px] grid-cols-3");
    expect(style.layout?.desktop).toBe("stack");
    expect(style.gap?.desktop).toBe("18px");
    expect(style.width?.desktop).toBe("50%");
    expect(style.maxWidth?.desktop).toBe("640px");
    expect(style.padding?.tablet).toEqual({ top: "8px", right: "8px", bottom: "8px", left: "8px" });
    expect(style.padding?.mobile?.top).toBe("3px");
    expect(style.columns?.desktop).toBe("3");
    expect(read("grid").layout?.desktop).toBe("grid");
  });

  it("lets the class for one side win over the one for all sides, whatever the order", () => {
    expect(read("pt-1 p-4").padding?.desktop).toEqual({ top: "4px", right: "16px", bottom: "16px", left: "16px" });
  });

  it("tells a color from a size, and a border's width from its color", () => {
    const style = read("text-[18px] border-2 border-gray-200 text-[#ff0000] bg-[var(--primary)]");
    expect(style.fontSize?.desktop).toBe("18px");
    expect(style.borderWidth?.desktop).toBe("2px");
    expect(style.borderColor?.desktop).toBe(theme.colors["gray-200"]);
    expect(style.color?.desktop).toBe("#ff0000");
    expect(style.background?.desktop).toBe("var(--primary)");
  });

  it("ignores a class with another variant, and one that is not a control's", () => {
    expect(read("hover:bg-blue-700 md:p-4 dark:text-white shadow-lg cursor-pointer")).toEqual({});
  });

  it("names the widths the project has", () => {
    expect(read("w-full").width?.desktop).toBe("full");
    const content = read("w-full max-w-[var(--ma-content-width)]");
    expect(content.width?.desktop).toBe("content");
    expect(content.maxWidth).toBeUndefined();
  });
});

describe("a change made with the controls, in the classes", () => {
  it("changes one side of the padding and keeps the others", () => {
    const next = edit("p-4 text-sm", (style) => ({ ...style, padding: { desktop: { ...style.padding?.desktop, top: "20px" } } }));
    expect(read(next).padding?.desktop).toEqual({ top: "20px", right: "16px", bottom: "16px", left: "16px" });
    expect(next).toContain("text-sm");
    expect(next).not.toMatch(/(^| )p-4( |$)/);
  });

  it("writes the nearest class there is, and brackets for anything else", () => {
    const next = edit("", (style) => ({
      ...style,
      gap: { desktop: "12px" },
      borderRadius: { desktop: "6px" },
      fontSize: { desktop: "14px" },
      background: { desktop: "#155dfc" },
      color: { desktop: "#123456" },
      width: { desktop: "37px" },
    }));
    expect(next.split(" ").sort()).toEqual(["bg-blue-600", "gap-3", "rounded-md", "text-[#123456]", "text-sm", "w-[37px]"].sort());
  });

  it("replaces what was there, and takes it out when reset", () => {
    expect(edit("bg-blue-600 px-4", (style) => ({ ...style, background: { desktop: "#ff0000" } }))).toBe("px-4 bg-[#ff0000]");
    expect(edit("bg-blue-600 px-4", (style) => ({ ...style, background: undefined }))).toBe("px-4");
    expect(edit("p-4", (style) => ({ ...style, padding: undefined }))).toBe("");
  });

  it("leaves the classes it does not know where they are", () => {
    expect(edit("hover:bg-blue-700 shadow-lg p-4 cursor-pointer", (style) => ({ ...style, padding: { desktop: { top: "0px", right: "0px", bottom: "0px", left: "0px" } } }))).toBe("hover:bg-blue-700 shadow-lg cursor-pointer p-0");
  });

  it("writes a screen size under its own variant, leaving desktop alone", () => {
    const next = edit("p-4", (style) => ({ ...style, padding: { ...style.padding, tablet: { top: "8px", right: "8px", bottom: "8px", left: "8px" } } }));
    expect(next).toBe("p-4 tablet:p-2");
    expect(edit(next, (style) => ({ ...style, padding: { desktop: style.padding?.desktop } }))).toBe("p-4");
  });

  it("writes layouts, and swaps one for another", () => {
    expect(edit("flex flex-col gap-3", (style) => ({ ...style, layout: { desktop: "row" } }))).toBe("gap-3 flex flex-row");
    expect(edit("flex flex-col", (style) => ({ ...style, layout: { desktop: "grid" } }))).toBe("grid");
  });

  it("writes the named widths with the maximum that goes with them, and takes it away again", () => {
    const content = edit("w-[300px]", (style) => ({ ...style, width: { desktop: "content" } }));
    expect(content).toBe("w-full max-w-[var(--ma-content-width)]");
    expect(edit(content, (style) => ({ ...style, width: { desktop: "640px" } }))).toBe("w-[640px]");
  });

  it("reads back what it wrote", () => {
    const style = {
      gap: { desktop: "12px", mobile: "8px" },
      padding: { desktop: { top: "8px", right: "16px", bottom: "8px", left: "16px" } },
      layout: { desktop: "row" },
      textAlign: { desktop: "center" },
      borderWidth: { desktop: "2px" },
      borderColor: { desktop: "#ff0000" },
      borderStyle: { desktop: "dashed" },
      letterSpacing: { desktop: "0.3em" },
      lineHeight: { desktop: "1.7" },
      fontFamily: { desktop: "Georgia, serif" },
      aspectRatio: { desktop: "4 / 3" },
      objectFit: { desktop: "cover" },
    } as const;
    expect(read(applyStyleToClasses("", style, theme))).toEqual(style);
  });
});
