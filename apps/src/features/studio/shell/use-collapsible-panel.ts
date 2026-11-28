import { useState } from "react";
import { usePanelRef } from "react-resizable-panels";

/** Collapse state for a resizable panel, kept in sync when the user drags it shut. */
export function useCollapsiblePanel() {
  const ref = usePanelRef();
  const [collapsed, setCollapsed] = useState(false);

  return {
    ref,
    collapsed,
    onResize: () => setCollapsed(ref.current?.isCollapsed() ?? false),
    toggle: () => {
      const panel = ref.current;
      if (!panel) return;
      if (panel.isCollapsed()) panel.expand();
      else panel.collapse();
    },
  };
}
