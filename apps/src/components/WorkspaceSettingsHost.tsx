import { useCallback, useEffect } from "react";
import { WorkspaceSettingsDialog } from "@/components/WorkspaceSettingsDialog";
import { useSettingsStore } from "@/store/settings-store";

/** The single authenticated app-level Workspace Settings dialog host. */
export function WorkspaceSettingsHost() {
  const open = useSettingsStore((s) => s.open);
  const tab = useSettingsStore((s) => s.tab);
  const itemId = useSettingsStore((s) => s.itemId);
  const requestedProfiles = useSettingsStore((s) => s.requestedProfiles);
  const intentVersion = useSettingsStore((s) => s.intentVersion);
  const setTab = useSettingsStore((s) => s.setTab);
  const closeSettings = useSettingsStore((s) => s.closeSettings);
  const takeReturnFocus = useSettingsStore((s) => s.takeReturnFocus);

  useEffect(() => {
    if (!open) return;
    if (itemId) return; // Row components focus the requested item after lazy mount.
    const timer = window.setTimeout(() => {
      const active = document.querySelector('[role="dialog"] [role="tab"][data-state="active"]') as HTMLElement | null;
      active?.focus();
    }, 60);
    return () => window.clearTimeout(timer);
  }, [open, intentVersion, itemId, tab]);

  const handleClose = useCallback(() => {
    const target = takeReturnFocus();
    closeSettings();
    window.requestAnimationFrame(() => target?.focus());
  }, [closeSettings, takeReturnFocus]);

  return (
    <WorkspaceSettingsDialog
      open={open}
      tab={tab}
      itemId={itemId}
      requestedProfiles={requestedProfiles}
      onTabChange={setTab}
      onClose={handleClose}
    />
  );
}
