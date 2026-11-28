/**
 * Drag and drop inside one tree section. The element id travels in the drag data. The section travels in the
 * data type itself, because a browser only lets a drop target read the types (not the data) while dragging
 * over it, and an element may only be dropped in a folder of its own section.
 */
export const ELEMENT_DRAG_TYPE = "application/x-mawam-element";

export const scopeDragType = (scope: string) => `application/x-mawam-scope-${scope}`;
