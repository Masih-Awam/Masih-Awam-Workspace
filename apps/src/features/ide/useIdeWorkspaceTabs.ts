import { useCallback, useState } from "react";

export type IdeContentTab = "code" | "preview" | "api" | "sql" | "media";
export type IdeWorkspaceTab = IdeContentTab | "dependencies";

/** Tracks the active main workspace tab while keeping the code/preview tab alive under Dependencies. */
export function useIdeWorkspaceTabs() {
  const [workspaceTab, setWorkspaceTab] = useState<IdeWorkspaceTab>("code");
  const [lastContentTab, setLastContentTab] = useState<IdeContentTab>("code");
  const openWorkspaceTab = useCallback((tab: IdeWorkspaceTab) => {
    if (tab !== "dependencies") setLastContentTab(tab);
    setWorkspaceTab(tab);
  }, []);
  const mountedTab: IdeContentTab = workspaceTab === "dependencies" ? lastContentTab : workspaceTab;
  return { workspaceTab, mountedTab, lastContentTab, openWorkspaceTab };
}
