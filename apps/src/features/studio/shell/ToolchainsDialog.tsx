import { useEffect } from "react";
import { openWorkspaceSettings } from "@/store/settings-store";

/** Retained toolbar redirect: all toolchain provisioning lives in Workspace Settings. */
export function ToolchainsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  useEffect(() => {
    if (!open) return;
    openWorkspaceSettings({ tab: "toolchains" });
    onClose();
  }, [open, onClose]);
  return null;
}
