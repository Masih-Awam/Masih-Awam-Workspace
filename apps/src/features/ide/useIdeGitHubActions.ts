import { useState } from "react";
import { getProjectGitHubFileDiffApi } from "@/adapters/github-api";
import { applySourceChangesetApi } from "@/adapters/ide-api";
import type { AuthoringMode } from "@/domain/project";
import { useGitHubStore } from "@/store/github-store";
import { useIdeStore } from "@/store/ide-store";

export function useIdeGitHubActions(
  projectId: string | undefined,
  mode: AuthoringMode,
  revision: number,
  onOpenCodeTab: () => void,
) {
  const enterProject = useIdeStore((s) => s.enterProject);
  const openCustomDiff = useIdeStore((s) => s.openCustomDiff);
  const loadGitHubStatus = useGitHubStore((s) => s.loadProjectStatus);
  const [conflictPath, setConflictPath] = useState<string | null>(null);

  const openFileDiff = async (targetPath: string) => {
    if (!projectId) return;
    try {
      const diff = await getProjectGitHubFileDiffApi(projectId, targetPath);
      onOpenCodeTab();
      openCustomDiff({
        title: `${targetPath} (GitHub Remote ↔ Local)`,
        path: targetPath,
        original: diff.binary ? "[Binary file]" : diff.remoteContent,
        modified: diff.binary ? "[Binary file]" : diff.localContent,
      });
    } catch {
      // Errors are surfaced inside GitHubSourceControlPanel.
    }
  };

  const discardFile = async (targetPath: string) => {
    if (!projectId || mode !== "highcode") return;
    const diff = await getProjectGitHubFileDiffApi(projectId, targetPath);
    const op =
      diff.status === "added"
        ? ({ op: "delete", path: targetPath } as const)
        : ({ op: "upsert", path: targetPath, content: diff.remoteContent } as const);
    const res = await applySourceChangesetApi(
      projectId,
      revision,
      `Discard local changes on ${targetPath}`,
      [op],
    );
    if (res.ok) {
      await Promise.all([enterProject(projectId, mode), loadGitHubStatus(projectId)]);
    }
  };

  const refreshAfterResolve = async () => {
    if (!projectId) return;
    await Promise.all([enterProject(projectId, mode), loadGitHubStatus(projectId)]);
  };

  return {
    conflictPath,
    setConflictPath,
    openFileDiff,
    discardFile,
    refreshAfterResolve,
  };
}
