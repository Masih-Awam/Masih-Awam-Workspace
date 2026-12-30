import { describe, expect, it } from "vitest";
import { buildFileTree, detectLanguage, formatBytes, hasUnsavedChanges } from "@/features/ide/domain/ide";
import { authoringModeOf, techLabel } from "../../src/domain/project";

describe("ide domain helpers", () => {
  it("defaults missing authoringMode to lowcode", () => {
    expect(authoringModeOf({ authoringMode: undefined })).toBe("lowcode");
    expect(authoringModeOf({ authoringMode: "lowcode" })).toBe("lowcode");
    expect(authoringModeOf({ authoringMode: "highcode" })).toBe("highcode");
  });

  it("formats techLabel for highcode and lowcode projects", () => {
    expect(
      techLabel({ kind: "general", stackId: "blank", authoringMode: "highcode" }),
    ).toBe("Blank / Custom");
    expect(
      techLabel({ kind: "frontend", stackId: "react", authoringMode: "lowcode" }),
    ).toBe("React");
  });

  it("builds sorted directory-first file trees", () => {
    const tree = buildFileTree([
      { path: "src/b.ts", size: 10 },
      { path: "README.md", size: 20 },
      { path: "src/nested/a.go", size: 30 },
    ]);
    expect(tree.map((n) => n.name)).toEqual(["src", "README.md"]);
    expect(tree[0].isDir).toBe(true);
    expect(tree[0].children?.map((c) => c.name)).toEqual(["nested", "b.ts"]);
  });

  it("detects languages and formats byte sizes", () => {
    expect(detectLanguage("main.go")).toBe("go");
    expect(detectLanguage("lib.rs")).toBe("rust");
    expect(detectLanguage("App.tsx")).toBe("typescript");
    expect(detectLanguage("schema.sql")).toBe("sql");
    expect(detectLanguage("unknown.xyz")).toBe("text");
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(2048)).toBe("2.0 KiB");
  });

  it("tracks unsaved dirty tabs", () => {
    expect(
      hasUnsavedChanges([
        {
          path: "a.ts",
          content: "edited",
          savedContent: "orig",
          binary: false,
          truncated: false,
          size: 4,
          loading: false,
        },
      ]),
    ).toBe(true);
  });
});
