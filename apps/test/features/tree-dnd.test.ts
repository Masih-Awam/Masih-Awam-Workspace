import { describe, expect, it } from "vitest";
import { ELEMENT_DRAG_TYPE, scopeDragType } from "../../src/features/studio/shell/tree-dnd";

describe("tree drag and drop", () => {
  it("carries the section in the drag type, which a drop target can read while dragging", () => {
    expect(scopeDragType("server-actions")).toBe("application/x-mawam-scope-server-actions");
    expect(scopeDragType("roles")).not.toBe(scopeDragType("server-actions"));
  });
  it("uses a lowercase type, because browsers lowercase drag types", () => {
    for (const type of [ELEMENT_DRAG_TYPE, scopeDragType("repository-actions")]) expect(type).toBe(type.toLowerCase());
  });
});
