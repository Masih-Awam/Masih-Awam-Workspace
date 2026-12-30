import { Suspense, useEffect, useMemo, useState } from "react";
import {
  AlertTriangle, ArrowLeft, Check, Code2, Copy, Download,
  GitCompare, Lock, Save, Search, Sparkles, Terminal, X,
} from "lucide-react";
import { Link, Navigate, useNavigate, useParams } from "react-router-dom";
import {
  evictIdeCacheApi,
  getIdeLspCompletionApi,
  getIdeLspDefinitionApi, getIdeLspDiagnosticsApi, getIdeLspHoverApi,
} from "@/adapters/ide-api";
import { subscribeProjectSync } from "@/lib/project-sync";
import type { SyncResourceResult } from "@/lib/project-sync-types";
import { combineProjectSyncOutcomes, reconcileIdeProjectModel, syncErrorResult } from "./ide-model-reconcile";
import { CodeEditorSkeleton, PanelListSkeleton, StudioShellSkeleton } from "@/components/PageSkeletons";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  detectLanguage,
  formatBytes,
  hasUnsavedChanges,
  isPreviewableDocPath,
  isTabDirty,
  type IdeLSPDiagnostic,
} from "@/domain/ide";
import { authoringModeOf, kindLabel, techLabel } from "@/domain/project";
import { useGitHubStore } from "@/store/github-store";
import { useIdeStore } from "@/store/ide-store";
import { useDependencyStore } from "@/store/dependency-store";
import { useProjectsStore } from "@/store/projects-store";
import { IdeFooter } from "./IdeFooter";
import {
  GitHubConflictResolver,
  IdeApiTab,
  IdeDiffView,
  IdeJobsPanel,
  IdeMarkdownPreview,
  IdeMediaTab,
  IdePreviewPanel,
  IdeSqlTab,
} from "./ide-lazy";
import { IdeSidebar } from "./IdeSidebar";
import { useIdeGitHubActions } from "./useIdeGitHubActions";
import { useIdeTelemetry } from "./useIdeTelemetry";
import { IdeCodeEditor } from "./IdeCodeEditor";
import { IdeDocViewToggle, type DocViewMode } from "./IdeDocViewToggle";
import { QuickOpenDialog } from "./QuickOpenDialog";
import { IdeWorkspaceSwitcher } from "./IdeWorkspaceSwitcher";
import { useIdeWorkspaceTabs } from "./useIdeWorkspaceTabs";
import { IdeStatusBanners } from "./IdeStatusBanners";

export function ProjectIdePage() {
  const { projectId = "" } = useParams();
  const navigate = useNavigate();

  const projects = useProjectsStore((s) => s.projects);
  const projectsStatus = useProjectsStore((s) => s.status);
  const loadProjects = useProjectsStore((s) => s.load);

  const project = projects.find((p) => p.id === projectId);
  const mode = authoringModeOf(project);

  const {
    loading,
    error,
    snapshots,
    selectedGenerationId,
    generatingDraft,
    revision,
    history,
    historyLoading,
    saving,
    tree,
    openTabs,
    activeTabPath,
    sidebarTab,
    searchQuery,
    searchResults,
    searching,
    diffView,
    bannerMessage,
    enterProject,
    loadHistory,
    disposeProject,
    setSidebarTab,
    clearBanner,
    selectSnapshot,
    generateDraftSnapshot,
    openFile,
    closeTab,
    setActiveTab,
    updateDraft,
    saveTab,
    saveAllDirty,
    createFile,
    renameFile,
    deleteFile,
    revertRevision,
    resolveConflict,
    openConflictDiff,
    openRevisionDiff,
    closeDiffView,
    runSearch,
    applyProjectHead,
    applySourceBatch,
  } = useIdeStore();

  const ghStatus = useGitHubStore((s) => s.projectStatuses[projectId]);
  const ghChangeCount = ghStatus?.diffs?.length ?? 0;

  const [sidebarWidth, setSidebarWidth] = useState(260);
  const [quickOpen, setQuickOpen] = useState(false);
  const [showBottomPanel, setShowBottomPanel] = useState(false);
  const [diagState, setDiagState] = useState<{ key: string; items: IdeLSPDiagnostic[] }>({ key: "", items: [] });
  const [copiedPath, setCopiedPath] = useState<string | null>(null);
  const [cursorPos, setCursorPos] = useState<{ line: number; col: number }>({ line: 1, col: 1 });
  const [revealLine, setRevealLine] = useState<{ path: string; line: number } | null>(null);
  const [diffLayout, setDiffLayout] = useState<"split" | "unified">("split");
  const [docView, setDocView] = useState<DocViewMode>("code");
  const { workspaceTab, openWorkspaceTab } = useIdeWorkspaceTabs();
  const [previewAutoStartNonce, setPreviewAutoStartNonce] = useState(0);

  const activeProjectId = project?.id ?? "";
  useEffect(() => () => useDependencyStore.getState().reset(), [activeProjectId]);
  const handleRevealDependencyFile = (filePath: string, line?: number) => {
    openWorkspaceTab("code");
    void openFile(filePath);
    if (line && line > 0) setRevealLine({ path: filePath, line });
  };
  const {
    capabilities,
    lspServers,
    workload,
    workspace,
    workspaceError,
    selectedComponent,
    setSelectedComponent,
    jobs,
    activeJob,
    startingJob,
    taskError,
    clearTaskError,
    startTask,
    selectJob,
    cancelJob,
    telemetryLoading,
  } = useIdeTelemetry(activeProjectId, mode, showBottomPanel);

  useEffect(() => {
    if (projectsStatus === "unknown") {
      void loadProjects();
    }
  }, [projectsStatus, loadProjects]);

  useEffect(() => {
    if (!activeProjectId) return;
    void enterProject(activeProjectId, mode);
    return () => {
      disposeProject();
    };
  }, [activeProjectId, mode, enterProject, disposeProject]);

  useEffect(() => {
    if (!activeProjectId) return;
    let ghRefreshTimer: ReturnType<typeof setTimeout> | null = null;
    const scheduleGitHubRefresh = () => {
      if (!useGitHubStore.getState().projectStatuses[activeProjectId]) return;
      if (ghRefreshTimer) clearTimeout(ghRefreshTimer);
      ghRefreshTimer = setTimeout(() => {
        void useGitHubStore.getState().loadProjectStatus(activeProjectId, true);
      }, 350);
    };
    const unsub = subscribeProjectSync(activeProjectId, {
      ownedResources: ["source", "model"],
      resourcesByCallback: {
        reconcile: ["source", "model"],
        sourceUpdated: ["source"],
        projectUpdated: ["model"],
      },
      onReconcile: async (head, reason) => {
        if (mode !== "highcode") return { base: "skipped", source: "skipped", model: "skipped" };
        let sourceOutcome: SyncResourceResult;
        try {
          sourceOutcome = await applyProjectHead(head, reason);
        } catch (error) {
          sourceOutcome = syncErrorResult(error);
        }
        const modelOutcome = await reconcileIdeProjectModel(activeProjectId, head, reason);
        return {
          base: combineProjectSyncOutcomes(sourceOutcome, modelOutcome),
          source: sourceOutcome,
          model: modelOutcome,
        };
      },
      onProjectUpdated: async (event) => {
        if (typeof event.version !== "number") return "skipped";
        const outcome = await useProjectsStore
          .getState()
          .handleRemoteProjectEvent(activeProjectId, { type: "updated", version: event.version });
        return outcome === "conflict" ? "conflict" : outcome === "synced" ? "synced" : "skipped";
      },
      onSourceUpdated: (batch) => {
        if (mode !== "highcode") return "skipped";
        scheduleGitHubRefresh();
        return applySourceBatch(batch);
      },
      onDeleted: () => {
        void useProjectsStore.getState().handleRemoteProjectEvent(activeProjectId, { type: "deleted" });
        navigate("/projects");
      },
    });
    return () => {
      if (ghRefreshTimer) clearTimeout(ghRefreshTimer);
      unsub();
    };
  }, [activeProjectId, mode, applyProjectHead, applySourceBatch, navigate]);

  useEffect(() => {
    if (sidebarTab === "history" && mode === "highcode" && activeProjectId) {
      void loadHistory(activeProjectId);
    }
  }, [sidebarTab, mode, activeProjectId, loadHistory]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      if (!mod) return;
      if (e.key.toLowerCase() === "p" && !e.shiftKey) {
        e.preventDefault();
        setQuickOpen(true);
      } else if (e.key.toLowerCase() === "f" && e.shiftKey) {
        e.preventDefault();
        setSidebarTab("search");
      } else if (e.key.toLowerCase() === "g" && e.shiftKey) {
        e.preventDefault();
        setSidebarTab(sidebarTab === "source-control" ? "explorer" : "source-control");
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [setSidebarTab, sidebarTab]);

  const dirty = hasUnsavedChanges(openTabs);
  const {
    conflictPath,
    setConflictPath,
    openFileDiff: handleOpenGitHubDiff,
    discardFile: handleDiscardGitHubFile,
    refreshAfterResolve,
  } = useIdeGitHubActions(project?.id, mode, revision, dirty, () => openWorkspaceTab("code"));

  const activeTab = useMemo(
    () => openTabs.find((t) => t.path === activeTabPath) ?? null,
    [openTabs, activeTabPath],
  );
  const activeTabPathForLsp = activeTab?.path ?? "";
  const activeTabContentForLsp = activeTab?.content ?? "";
  const activeTabBinaryForLsp = activeTab?.binary ?? true;

  const bufferDigest = useMemo(() => {
    let h = 0x811c9dc5;
    for (let i = 0; i < activeTabContentForLsp.length; i++) {
      h ^= activeTabContentForLsp.charCodeAt(i);
      h = Math.imul(h, 0x01000193);
    }
    return `${activeTabContentForLsp.length}:${(h >>> 0).toString(16)}`;
  }, [activeTabContentForLsp]);

  const lspEligible = Boolean(activeProjectId && mode === "highcode" && activeTabPathForLsp && !activeTabBinaryForLsp);
  const diagKey = lspEligible ? `${activeProjectId}:${activeTabPathForLsp}:${revision}:${bufferDigest}:${selectedComponent}` : "";

  useEffect(() => {
    if (!activeProjectId || !lspEligible) return;
    const lang = detectLanguage(activeTabPathForLsp);
    if (lang !== "go" && lang !== "rust" && lang !== "typescript") return;
    const ac = new AbortController();
    const timer = window.setTimeout(() => {
      void getIdeLspDiagnosticsApi(activeProjectId, lang, activeTabPathForLsp, activeTabContentForLsp, ac.signal, selectedComponent).then((res) => {
        if (res.ok) setDiagState({ key: diagKey, items: res.data });
      });
    }, 500);
    return () => {
      window.clearTimeout(timer);
      ac.abort();
    };
  }, [activeProjectId, lspEligible, diagKey, activeTabPathForLsp, activeTabContentForLsp, selectedComponent]);

  const visibleDiagnostics = lspEligible && diagState.key === diagKey ? diagState.items : [];
  const activeSnapshot = useMemo(
    () => snapshots.find((s) => s.generationId === selectedGenerationId) ?? null,
    [snapshots, selectedGenerationId],
  );

  if (!project) {
    if (projectsStatus === "unknown" || projectsStatus === "loading") {
      return <StudioShellSkeleton label="Loading Project IDE..." />;
    }
    return <Navigate to="/projects" replace />;
  }

  const readOnly = mode !== "highcode";

  const handleProjectSwitch = (nextId: string) => {
    if (nextId === project.id) return;
    const nextProj = projects.find((p) => p.id === nextId);
    if (!nextProj) return;
    if (authoringModeOf(nextProj) === "highcode") {
      navigate(`/projects/${nextId}`);
    } else {
      navigate(`/projects/${nextId}/code`);
    }
  };

  const handleCopyFile = async () => {
    if (!activeTab || activeTab.binary) return;
    try {
      await navigator.clipboard.writeText(activeTab.content);
      setCopiedPath(activeTab.path);
      window.setTimeout(() => setCopiedPath(null), 1500);
    } catch {
      // Clipboard unavailable in restricted context
    }
  };

  const handleDownloadFile = () => {
    if (!activeTab || activeTab.binary) return;
    const blob = new Blob([activeTab.content], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = activeTab.path.split("/").pop() || "file.txt";
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <div className="flex h-dvh flex-col bg-background text-foreground">
      <header className="flex h-12 shrink-0 items-center gap-2 border-b border-border bg-card/85 px-2.5 backdrop-blur-md">
        <Button variant="ghost" size="sm" asChild aria-label="Projects">
          <Link to="/projects">
            <ArrowLeft className="size-4" />
            <span className="hidden md:inline">Projects</span>
          </Link>
        </Button>

        {mode === "lowcode" && (
          <Button variant="outline" size="sm" asChild className="h-7 gap-1 px-2 text-xs">
            <Link to={`/projects/${project.id}`}>
              <Code2 className="size-3.5" />
              <span className="hidden sm:inline">Visual Studio</span>
            </Link>
          </Button>
        )}

        <Select value={project.id} onValueChange={handleProjectSwitch}>
          <SelectTrigger aria-label="Select project" className="h-8 w-44 text-xs sm:w-56">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {projects.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                <span className="flex items-center gap-1.5">
                  <span className="truncate">{p.name}</span>
                  <span className="text-[10px] text-muted-foreground">
                    ({authoringModeOf(p) === "highcode" ? "High-Code" : "Low-Code"})
                  </span>
                </span>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Badge variant={mode === "highcode" ? "default" : "secondary"} className="hidden md:inline-flex">
          {mode === "highcode" ? "High-Code" : "Low-Code (Read-Only)"}
        </Badge>
        <Badge variant="outline" className="hidden lg:inline-flex">
          {kindLabel(project.kind)} · {techLabel(project)}
        </Badge>

        {mode === "highcode" ? (
          <Badge variant="outline" className="hidden font-mono text-[11px] sm:inline-flex" data-testid="ide-revision-badge">
            r{revision}
          </Badge>
        ) : activeSnapshot ? (
          <Badge variant={activeSnapshot.stale ? "destructive" : "outline"} className="hidden text-[11px] sm:inline-flex">
            {activeSnapshot.kind}
            {activeSnapshot.stale ? " (stale)" : ""}
          </Badge>
        ) : null}

        <div className="ml-auto flex items-center gap-1.5">
          {mode === "highcode" && (
            <Button
              type="button"
              variant={showBottomPanel ? "secondary" : "outline"}
              size="sm"
              onClick={() => setShowBottomPanel((v) => !v)}
              className="h-7 gap-1 px-2 text-xs"
            >
              <Terminal className="size-3.5" />
              <span className="hidden sm:inline">Terminal &amp; Diagnostics</span>
            </Button>
          )}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setQuickOpen(true)}
            className="h-7 gap-1 px-2 text-xs"
            title="Quick Open (Ctrl+P)"
          >
            <Search className="size-3.5" />
            <span className="hidden sm:inline">Quick Open</span>
          </Button>

          {mode === "highcode" && (
            <Button
              type="button"
              size="sm"
              disabled={!dirty || saving || Boolean(activeTab?.conflict)}
              onClick={() => void saveAllDirty()}
              className="h-7 gap-1 px-2.5 text-xs"
              data-testid="ide-save-all"
            >
              <Save className="size-3.5" />
              <span>{saving ? "Saving..." : "Save"}</span>
            </Button>
          )}

          <ThemeToggle />
          <UserMenu />
        </div>
      </header>

      <IdeStatusBanners bannerMessage={bannerMessage} error={error} onClearBanner={clearBanner} />

      <div className="flex min-h-0 flex-1 overflow-hidden">
        <IdeSidebar
          projectId={project.id}
          mode={mode}
          sidebarTab={sidebarTab}
          sidebarWidth={sidebarWidth}
          changeCount={ghChangeCount}
          loading={loading}
          readOnly={readOnly}
          dirty={dirty}
          entries={tree}
          activePath={activeTabPath}
          searchQuery={searchQuery}
          searchResults={searchResults}
          searching={searching}
          snapshots={snapshots}
          selectedGenerationId={selectedGenerationId}
          generatingDraft={generatingDraft}
          historyLoading={historyLoading}
          revision={revision}
          history={history}
          onSelectTab={setSidebarTab}
          onResizeSidebar={setSidebarWidth}
          onResetSidebarWidth={() => setSidebarWidth(260)}
          onSelectFile={(p) => void openFile(p)}
          onCreateFile={(p) => createFile(p)}
          onRenameFile={(oldP, newP) => renameFile(oldP, newP)}
          onDeleteFile={(p) => deleteFile(p)}
          onSearch={(q) => void runSearch(q)}
          onSelectMatch={(p, line) => {
            setRevealLine({ path: p, line });
            void openFile(p);
          }}
          onSynced={() => void enterProject(project.id, mode)}
          onOpenFileDiff={(p) => void handleOpenGitHubDiff(p)}
          onResolveConflict={(p) => setConflictPath(p)}
          onDiscardFile={mode === "highcode" ? handleDiscardGitHubFile : undefined}
          onSelectSnapshot={(id) => void selectSnapshot(id)}
          onGenerateDraft={() => void generateDraftSnapshot()}
          onOpenRevisionDiff={(fromRev, toRev) => void openRevisionDiff(fromRev, toRev)}
          onRevertRevision={(targetRev) => revertRevision(targetRev)}
          onOpenFile={handleRevealDependencyFile}
          onSaveDirty={() => void saveAllDirty()}
        />

        <main className="flex min-w-0 flex-1 flex-col overflow-hidden">
          {mode === "highcode" && (
            <IdeWorkspaceSwitcher
              tabs={workload?.applicableTabs ?? ["code"]}
              workspaceTab={workspaceTab}
              onOpenTab={openWorkspaceTab}
            />
          )}
          {workspaceTab === "preview" && mode === "highcode" && (
            <Suspense fallback={<CodeEditorSkeleton label="Loading preview..." />}>
              <IdePreviewPanel projectId={project.id} revision={revision} previewSupported={Boolean(workload?.preview.supported)} blockedReason={workload?.preview.reason} autoStartNonce={previewAutoStartNonce} />
            </Suspense>
          )}
          {workspaceTab === "api" && mode === "highcode" && (
            <Suspense fallback={<PanelListSkeleton rows={5} label="Loading API contract..." />}>
              <IdeApiTab projectId={project.id} />
            </Suspense>
          )}
          {workspaceTab === "sql" && mode === "highcode" && (
            <Suspense fallback={<PanelListSkeleton rows={5} label="Loading SQL explorer..." />}>
              <IdeSqlTab projectId={project.id} />
            </Suspense>
          )}
          {workspaceTab === "media" && mode === "highcode" && (
            <Suspense fallback={<PanelListSkeleton rows={4} label="Loading media renders..." />}>
              <IdeMediaTab projectId={project.id} />
            </Suspense>
          )}
          {workspaceTab === "code" && openTabs.length > 0 && (
            <div className="flex h-9 shrink-0 items-center overflow-x-auto border-b border-border bg-card/60">
              {openTabs.map((tab) => {
                const selected = tab.path === activeTabPath && !diffView;
                const tabDirty = isTabDirty(tab);
                return (
                  <div
                    key={tab.path}
                    className={`group flex h-full shrink-0 items-center gap-1.5 border-r border-border px-3 text-xs ${
                      selected ? "bg-background font-medium text-foreground" : "text-muted-foreground hover:bg-accent/40"
                    }`}
                  >
                    <button type="button" onClick={() => setActiveTab(tab.path)} className="flex items-center gap-1.5">
                      <span className="max-w-44 truncate font-mono">{tab.path.split("/").pop()}</span>
                      {tabDirty && <span className="size-1.5 rounded-full bg-amber-500" title="Unsaved changes" />}
                      {tab.conflict && <AlertTriangle className="size-3 text-destructive" />}
                    </button>
                    <button
                      type="button"
                      aria-label={`Close ${tab.path}`}
                      onClick={() => closeTab(tab.path)}
                      className="rounded p-0.5 opacity-60 hover:bg-accent hover:opacity-100"
                    >
                      <X className="size-3" />
                    </button>
                  </div>
                );
              })}
            </div>
          )}

          {workspaceTab === "code" && diffView ? (
            <div className="flex min-h-0 flex-1 flex-col">
              <div className="flex items-center justify-between gap-2 border-b border-border bg-card/40 px-3 py-1.5 text-xs">
                <span className="flex items-center gap-1.5 font-medium">
                  <GitCompare className="size-3.5" /> {diffView.title}
                </span>
                <div className="flex items-center gap-1.5">
                  <Button
                    type="button"
                    size="xs"
                    variant={diffLayout === "split" ? "secondary" : "ghost"}
                    onClick={() => setDiffLayout("split")}
                  >
                    Split
                  </Button>
                  <Button
                    type="button"
                    size="xs"
                    variant={diffLayout === "unified" ? "secondary" : "ghost"}
                    onClick={() => setDiffLayout("unified")}
                  >
                    Unified
                  </Button>
                  <Button type="button" size="xs" variant="outline" onClick={closeDiffView}>
                    Close Diff
                  </Button>
                </div>
              </div>
              <div className="min-h-0 flex-1">
                <Suspense fallback={<CodeEditorSkeleton label="Loading diff view..." />}>
                  <IdeDiffView original={diffView.original} modified={diffView.modified} layout={diffLayout} />
                </Suspense>
              </div>
            </div>
          ) : workspaceTab === "code" && activeTab ? (
            <div className="flex min-h-0 flex-1 flex-col">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-card/30 px-3 py-1 text-xs text-muted-foreground">
                <div className="flex min-w-0 items-center gap-1.5 font-mono">
                  {readOnly && <Lock className="size-3 shrink-0" />}
                  <span className="truncate">{activeTab.path}</span>
                  <span className="text-[11px]">({formatBytes(activeTab.size)})</span>
                </div>
                <div className="flex items-center gap-1">
                  {!activeTab.binary && isPreviewableDocPath(activeTab.path) && (
                    <IdeDocViewToggle value={docView} onChange={setDocView} />
                  )}
                  {mode === "highcode" && isTabDirty(activeTab) && !activeTab.conflict && (
                    <Button
                      type="button"
                      size="xs"
                      variant="secondary"
                      disabled={saving}
                      onClick={() => void saveTab(activeTab.path)}
                    >
                      Save File
                    </Button>
                  )}
                  <Button type="button" size="xs" variant="ghost" onClick={() => void handleCopyFile()} disabled={activeTab.binary}>
                    {copiedPath === activeTab.path ? <Check className="size-3" /> : <Copy className="size-3" />}
                    <span className="hidden sm:inline">Copy</span>
                  </Button>
                  <Button type="button" size="xs" variant="ghost" onClick={handleDownloadFile} disabled={activeTab.binary}>
                    <Download className="size-3" />
                    <span className="hidden sm:inline">Download</span>
                  </Button>
                </div>
              </div>

              {activeTab.conflict && (
                <div
                  role="alert"
                  className="flex flex-wrap items-center justify-between gap-2 border-b border-destructive/30 bg-destructive/10 px-3 py-2 text-xs"
                >
                  <span className="font-medium text-destructive">
                    {activeTab.conflict.remoteDeleted
                      ? `Conflict: file deleted remotely at r${activeTab.conflict.remoteRevision}. Your unsaved buffer is preserved.`
                      : `Conflict: remote updated to r${activeTab.conflict.remoteRevision}. Your unsaved buffer is preserved.`}
                  </span>
                  <div className="flex items-center gap-1.5">
                    <Button type="button" size="xs" variant="outline" onClick={() => openConflictDiff(activeTab.path)}>
                      View Diff
                    </Button>
                    <Button type="button" size="xs" variant="outline" onClick={() => resolveConflict(activeTab.path, "reload")}>
                      Reload Remote
                    </Button>
                    <Button type="button" size="xs" variant="default" onClick={() => resolveConflict(activeTab.path, "keep-local")}>
                      Keep Local & Retry Save
                    </Button>
                  </div>
                </div>
              )}

              {activeTab.truncated && (
                <div className="border-b border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs text-amber-700 dark:text-amber-300">
                  File exceeds 1 MiB preview cap; opened read-only and truncated.
                </div>
              )}

              {activeTab.loading ? (
                <CodeEditorSkeleton label={`Loading ${activeTab.path}...`} />
              ) : activeTab.error ? (
                <div role="alert" className="flex flex-1 flex-col items-center justify-center gap-2 text-xs text-destructive">
                  <span>{activeTab.error}</span>
                  <Button type="button" size="xs" variant="outline" onClick={() => void openFile(activeTab.path)}>Retry</Button>
                </div>
              ) : activeTab.binary ? (
                <div className="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-xs text-muted-foreground">
                  <Lock className="size-6 opacity-60" />
                  <p className="font-medium text-foreground">Binary file ({formatBytes(activeTab.size)})</p>
                  <p>Binary files are not editable in the text editor.</p>
                </div>
              ) : docView === "preview" && isPreviewableDocPath(activeTab.path) ? (
                <div className="min-h-0 flex-1">
                  <Suspense fallback={<CodeEditorSkeleton label="Loading markdown preview..." />}>
                    <IdeMarkdownPreview path={activeTab.path} content={activeTab.content} />
                  </Suspense>
                </div>
              ) : (
                <div className={docView === "split" && isPreviewableDocPath(activeTab.path) ? "grid min-h-0 flex-1 grid-cols-2 divide-x divide-border" : "min-h-0 flex-1"}>
                  <IdeCodeEditor
                    filePath={activeTab.path}
                    value={activeTab.content}
                    language={detectLanguage(activeTab.path)}
                    readOnly={readOnly || activeTab.truncated}
                    onChange={(next) => updateDraft(activeTab.path, next)}
                    onSave={() => void saveTab(activeTab.path)}
                    onCursorChange={(line, col) => setCursorPos({ line, col })}
                    diagnostics={visibleDiagnostics.filter((d) => d.path === activeTab.path)}
                    onHover={
                      mode === "highcode" && !activeTab.binary
                        ? async (line, col) => {
                            const lang = detectLanguage(activeTab.path);
                            if (lang !== "go" && lang !== "rust" && lang !== "typescript") return null;
                            const res = await getIdeLspHoverApi(project.id, lang, activeTab.path, activeTab.content, line, col, selectedComponent);
                            return res.ok && res.data.found ? (res.data.contents ?? null) : null;
                          }
                        : undefined
                    }
                    onComplete={
                      mode === "highcode" && !activeTab.binary
                        ? async (line, col) => {
                            const lang = detectLanguage(activeTab.path);
                            if (lang !== "go" && lang !== "rust" && lang !== "typescript") return [];
                            const res = await getIdeLspCompletionApi(project.id, lang, activeTab.path, activeTab.content, line, col, selectedComponent);
                            return res.ok ? res.data : [];
                          }
                        : undefined
                    }
                    onDefinition={
                      mode === "highcode" && !activeTab.binary
                        ? async (line, col) => {
                            const lang = detectLanguage(activeTab.path);
                            if (lang !== "go" && lang !== "rust" && lang !== "typescript") return;
                            const res = await getIdeLspDefinitionApi(project.id, lang, activeTab.path, activeTab.content, line, col, selectedComponent);
                            if (res.ok && res.data.length > 0) {
                              const loc = res.data[0];
                              await openFile(loc.path);
                              setRevealLine({ path: loc.path, line: loc.line + 1 });
                            }
                          }
                        : undefined
                    }
                    revealLine={revealLine?.path === activeTab.path ? revealLine.line : undefined}
                  />
                  {docView === "split" && isPreviewableDocPath(activeTab.path) && (
                    <Suspense fallback={<CodeEditorSkeleton label="Loading markdown preview..." />}>
                      <IdeMarkdownPreview path={activeTab.path} content={activeTab.content} />
                    </Suspense>
                  )}
                </div>
              )}
            </div>
          ) : workspaceTab === "code" ? (
            loading ? (
              <CodeEditorSkeleton label="Loading project files..." />
            ) : (
            <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
              {mode === "lowcode" && snapshots.length === 0 ? (
                <>
                  <Sparkles className="size-8 text-muted-foreground" />
                  <div className="space-y-1">
                    <p className="text-sm font-medium">No generated code snapshots yet</p>
                    <p className="max-w-md text-xs text-muted-foreground">
                      Generate an unverified draft snapshot from your saved Low-Code model to inspect generated files read-only.
                    </p>
                  </div>
                  <Button size="sm" disabled={generatingDraft} onClick={() => void generateDraftSnapshot()}>
                    {generatingDraft ? "Generating Draft..." : "Generate Draft Snapshot"}
                  </Button>
                </>
              ) : (
                <p className="text-xs text-muted-foreground">Select a file from the explorer or press Ctrl+P to quick open.</p>
              )}
            </div>
          )
          ) : null}
        </main>
      </div>

      {mode === "highcode" && showBottomPanel && (
        <Suspense fallback={<PanelListSkeleton rows={3} label="Loading jobs panel..." />}>
          <IdeJobsPanel
            projectId={project.id}
            revision={revision}
            jobs={jobs}
            activeJob={activeJob}
            diagnostics={visibleDiagnostics}
            workspace={workspace}
            workspaceError={workspaceError}
            selectedComponent={selectedComponent}
            onSelectComponent={setSelectedComponent}
            startingJob={startingJob}
            taskError={taskError}
            onClearTaskError={clearTaskError}
            onStartTask={(taskId) => void startTask(taskId)}
            onSelectJob={(jobId) => void selectJob(jobId)}
            onCancelJob={(jobId) => void cancelJob(jobId)}
            onEvictCache={() => void evictIdeCacheApi(project.id)}
            onPublished={() => {
              if (workload?.preview.supported) {
                setPreviewAutoStartNonce((n) => n + 1);
                openWorkspaceTab("preview");
              }
            }}
            onSelectDiagnostic={(p, line) => {
              void openFile(p);
              setRevealLine({ path: p, line });
            }}
            onClose={() => setShowBottomPanel(false)}
          />
        </Suspense>
      )}

      <IdeFooter
        projectId={project.id} mode={mode} revision={revision} capabilities={capabilities}
        lspServers={lspServers} telemetryLoading={telemetryLoading} activeTab={activeTab} cursorPos={cursorPos}
      />

      <QuickOpenDialog open={quickOpen} files={tree} onOpenChange={setQuickOpen} onSelect={(p) => void openFile(p)} />
      {conflictPath && (
        <Suspense fallback={null}>
          <GitHubConflictResolver open={Boolean(conflictPath)} projectId={project.id} filePath={conflictPath} revision={revision} dirtyLocal={dirty} authoringMode={mode} onClose={() => setConflictPath(null)} onResolved={refreshAfterResolve} />
        </Suspense>
      )}
    </div>
  );
}
