import { useState } from "react";
import { getProjectGitHubFileDiffApi } from "@/adapters/github-api";
import { applySourceChangesetApi } from "@/features/ide/api/ide-api";
import type { AuthoringMode } from "@/domain/project";
import { useGitHubStore } from "@/store/github-store";
import { useIdeStore } from "@/features/ide/state/ide-store";

export function useIdeGitHubActions(
  projectId: string | undefined,
  mode: AuthoringMode,
  _revision: number,
  dirtyLocal: boolean,
  onOpenCodeTab: () => void,
) {
  const enterProject = useIdeStore((s) => s.enterProject);
  const openCustomDiff = useIdeStore((s) => s.openCustomDiff);
  const loadGitHubStatus = useGitHubStore((s) => s.loadProjectStatus);
  const [conflictPath, setConflictPath] = useState<string | null>(null);

  const openFileDiff = async (targetPath: string, scope?: "staged" | "working") => {
    if (!projectId) return;
    const status = useGitHubStore.getState().projectStatuses[projectId];
    const diff = await getProjectGitHubFileDiffApi(projectId, targetPath, {
      expectedRemoteHead: status?.remoteHeadSha,
      expectedLocalRevision: status?.localRevision,
      scope,
    });
    const headSuffix = diff.remoteHeadSha ? ` · ${diff.remoteHeadSha.slice(0, 7)}` : "";
    const pairLabel = diff.originalLabel && diff.modifiedLabel
      ? `${diff.originalLabel} ↔ ${diff.modifiedLabel}`
      : `GitHub Remote${headSuffix} ↔ Local r${diff.localRevision}`;
    onOpenCodeTab();
    openCustomDiff({
      title: `${targetPath} (${pairLabel})`,
      path: targetPath,
      original: diff.binary ? "[Binary file]" : diff.remoteContent,
      modified: diff.binary ? "[Binary file]" : diff.localContent,
    });
  };

  const discardFile = async (targetPath: string) => {
    if (!projectId) return;
    if (mode !== "highcode") {
      throw new Error("File-level discard is only supported in High-Code projects.");
    }
    if (dirtyLocal) {
      throw new Error("Save or discard unsaved editor buffers before discarding file changes.");
    }
    const status = useGitHubStore.getState().projectStatuses[projectId];
    const diff = await getProjectGitHubFileDiffApi(projectId, targetPath, {
      expectedRemoteHead: status?.remoteHeadSha,
      expectedLocalRevision: status?.localRevision,
    });
    if (diff.binary) {
      throw new Error("Cannot discard binary file in the browser editor. Use Pull to restore from GitHub.");
    }
    if (diff.status === "unchanged") {
      await loadGitHubStatus(projectId);
      return;
    }
    const op =
      diff.status === "added"
        ? ({ op: "delete", path: targetPath } as const)
        : ({ op: "upsert", path: targetPath, content: diff.remoteContent } as const);
    const res = await applySourceChangesetApi(
      projectId,
      diff.localRevision,
      `Discard local changes on ${targetPath}`,
      [op],
    );
    if (!res.ok) {
      throw new Error(res.message);
    }
    await Promise.all([enterProject(projectId, mode), loadGitHubStatus(projectId)]);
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
