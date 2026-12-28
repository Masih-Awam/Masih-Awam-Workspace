import { useCallback, useState } from "react";

export type IdeContentTab = "code" | "preview" | "api" | "sql" | "media";

/** Tracks the active main workspace content tab. */
export function useIdeWorkspaceTabs() {
  const [workspaceTab, setWorkspaceTab] = useState<IdeContentTab>("code");
  const openWorkspaceTab = useCallback((tab: IdeContentTab) => {
    setWorkspaceTab(tab);
  }, []);
  return { workspaceTab, openWorkspaceTab };
}
