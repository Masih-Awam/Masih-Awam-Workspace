import { Suspense } from "react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import type {
  IdeFileEntry,
  IdeRevisionMeta,
  IdeSearchMatch,
  IdeSnapshotSummary,
} from "@/domain/ide";
import type { AuthoringMode } from "@/domain/project";
import { PanelResizeHandle } from "@/features/studio/frontend/PanelResizeHandle";
import type { IdeSidebarTab } from "@/store/ide-store";
import { IdeActivityBar } from "./IdeActivityBar";
import { GitHubSourceControlPanel, HighCodeDependenciesSidebar } from "./ide-lazy";
import { IdeFileExplorer } from "./IdeFileExplorer";
import { IdeHistoryPanel, IdeSearchPanel } from "./IdeSidePanels";

export interface IdeSidebarProps {
  projectId: string;
  mode: AuthoringMode;
  sidebarTab: IdeSidebarTab;
  sidebarWidth: number;
  changeCount: number;
  loading: boolean;
  readOnly: boolean;
  dirty: boolean;
  entries: IdeFileEntry[];
  activePath: string | null;
  searchQuery: string;
  searchResults: IdeSearchMatch[];
  searching: boolean;
  snapshots: IdeSnapshotSummary[];
  selectedGenerationId: string | null;
  generatingDraft: boolean;
  historyLoading: boolean;
  revision: number;
  history: IdeRevisionMeta[];
  onSelectTab: (tab: IdeSidebarTab) => void;
  onResizeSidebar: (width: number) => void;
  onResetSidebarWidth: () => void;
  onSelectFile: (path: string) => void;
  onCreateFile: (path: string) => Promise<{ ok: boolean; message?: string }>;
  onRenameFile: (oldPath: string, newPath: string) => Promise<{ ok: boolean; message?: string }>;
  onDeleteFile: (path: string) => Promise<{ ok: boolean; message?: string }>;
  onSearch: (q: string) => void;
  onSelectMatch: (path: string, line: number) => void;
  onSynced: () => void;
  onOpenFileDiff: (path: string) => void;
  onResolveConflict: (path: string) => void;
  onDiscardFile?: (path: string) => void;
  onSelectSnapshot: (genId: string) => void;
  onGenerateDraft: () => void;
  onOpenRevisionDiff: (fromRev: number, toRev: number) => void;
  onRevertRevision: (targetRev: number) => Promise<{ ok: boolean; message?: string }>;
  onOpenDependencyGraph: () => void;
  hideAside?: boolean;
}

/**
 * Renders the IDE left activity bar, active sidebar panel, and resize handle.
 */
export function IdeSidebar({
  projectId,
  mode,
  sidebarTab,
  sidebarWidth,
  changeCount,
  loading,
  readOnly,
  dirty,
  entries,
  activePath,
  searchQuery,
  searchResults,
  searching,
  snapshots,
  selectedGenerationId,
  generatingDraft,
  historyLoading,
  revision,
  history,
  onSelectTab,
  onResizeSidebar,
  onResetSidebarWidth,
  onSelectFile,
  onCreateFile,
  onRenameFile,
  onDeleteFile,
  onSearch,
  onSelectMatch,
  onSynced,
  onOpenFileDiff,
  onResolveConflict,
  onDiscardFile,
  onSelectSnapshot,
  onGenerateDraft,
  onOpenRevisionDiff,
  onRevertRevision,
  onOpenDependencyGraph,
  hideAside = false,
}: IdeSidebarProps) {
  return (
    <>
      <IdeActivityBar
        sidebarTab={sidebarTab}
        mode={mode}
        changeCount={changeCount}
        onSelectTab={onSelectTab}
      />

      {!hideAside && (
      <aside style={{ width: sidebarWidth }} className="flex min-h-0 shrink-0 flex-col border-r border-border bg-card/40">
        {sidebarTab === "explorer" && (
          <IdeFileExplorer
            entries={entries}
            loading={loading}
            activePath={activePath}
            readOnly={readOnly}
            onSelectFile={onSelectFile}
            onCreateFile={onCreateFile}
            onRenameFile={onRenameFile}
            onDeleteFile={onDeleteFile}
          />
        )}
        {sidebarTab === "search" && (
          <IdeSearchPanel
            query={searchQuery}
            results={searchResults}
            searching={searching}
            onSearch={onSearch}
            onSelectMatch={onSelectMatch}
          />
        )}
        {sidebarTab === "source-control" && (
          <Suspense fallback={<PanelListSkeleton rows={4} label="Loading source control..." />}>
            <GitHubSourceControlPanel
              variant="sidebar"
              projectId={projectId}
              dirtyLocal={dirty}
              onSynced={onSynced}
              onOpenFileDiff={onOpenFileDiff}
              onResolveConflict={onResolveConflict}
              onDiscardFile={onDiscardFile}
            />
          </Suspense>
        )}
        {sidebarTab === "dependencies" && mode === "highcode" && (
          <Suspense fallback={<PanelListSkeleton rows={6} label="Loading dependencies..." />}>
            <HighCodeDependenciesSidebar
              projectId={projectId}
              revision={revision}
              dirty={dirty}
              sidebarWidth={sidebarWidth}
              onOpenGraph={onOpenDependencyGraph}
            />
          </Suspense>
        )}
        {sidebarTab === "history" && (
          <IdeHistoryPanel
            mode={mode}
            loading={mode === "highcode" ? historyLoading : loading}
            snapshots={snapshots}
            selectedGenerationId={selectedGenerationId}
            generatingDraft={generatingDraft}
            onSelectSnapshot={onSelectSnapshot}
            onGenerateDraft={onGenerateDraft}
            revision={revision}
            history={history}
            onOpenDiff={onOpenRevisionDiff}
            onRevert={onRevertRevision}
          />
        )}
      </aside>
      )}

      {!hideAside && (
        <PanelResizeHandle
          side="left"
          label="Resize file explorer"
          width={sidebarWidth}
          min={180}
          max={480}
          onResize={onResizeSidebar}
          onCommit={onResizeSidebar}
          onReset={onResetSidebarWidth}
        />
      )}
    </>
  );
}
