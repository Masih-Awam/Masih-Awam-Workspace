import { useState } from "react";
import { usePanelRef } from "react-resizable-panels";

/** Collapse state for a resizable panel, kept in sync when the user drags it shut. */
export function useCollapsiblePanel(expandedSize: string) {
  const ref = usePanelRef();
  const [collapsed, setCollapsed] = useState(false);

  return {
    ref,
    collapsed,
    onResize: () => setCollapsed(ref.current?.isCollapsed() ?? false),
    expand: () => ref.current?.resize(expandedSize),
    collapse: () => ref.current?.collapse(),
  };
}
