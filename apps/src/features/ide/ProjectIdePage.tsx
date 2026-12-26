import { useEffect, useMemo, useState } from "react";
import {
  AlertTriangle, ArrowLeft, Check, Code2, Copy, Download, Files,
  GitCompare, History, Lock, Save, Search, Sparkles, Terminal, X,
} from "lucide-react";
import { Link, Navigate, useNavigate, useParams } from "react-router-dom";
import {
  cancelIdeJobApi,
  evictIdeCacheApi,
  getIdeCapabilitiesApi, getIdeJobApi, getIdeLspCompletionApi,
  getIdeLspDefinitionApi, getIdeLspDiagnosticsApi, getIdeLspHoverApi,
  getIdeLspStatusApi, listIdeJobsApi, startIdeJobApi,
} from "@/adapters/ide-api";
import { getIdeWorkloadApi } from "@/adapters/ide-workloads-api";
import { subscribeProjectEvents } from "@/adapters/projects-api";
import { StudioShellSkeleton } from "@/components/PageSkeletons";
import { GitHubToolbarButton } from "@/components/GitHubToolbarButton";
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
  type IdeCapabilityReport,
  type IdeJobDetail,
  type IdeJobRecord,
  type IdeLSPDiagnostic,
  type IdeLSPServerStatus,
  type IdeWorkloadDescriptor,
} from "@/domain/ide";
import { authoringModeOf, kindLabel, techLabel } from "@/domain/project";
import { PanelResizeHandle } from "@/features/studio/frontend/PanelResizeHandle";
import { useIdeStore } from "@/store/ide-store";
import { useProjectsStore } from "@/store/projects-store";
import { IdeCodeEditor } from "./IdeCodeEditor";
import { IdeDiffView } from "./IdeDiffView";
import { IdeFileExplorer } from "./IdeFileExplorer";
import { IdeJobsPanel } from "./IdeJobsPanel";
import { IdeDocViewToggle, IdeMarkdownPreview, type DocViewMode } from "./IdeMarkdownPreview";
import { IdePreviewPanel } from "./IdePreviewPanel";
import { IdeHistoryPanel, IdeSearchPanel } from "./IdeSidePanels";
import { IdeApiTab, IdeMediaTab, IdeSqlTab } from "./IdeWorkloadTabs";
import { QuickOpenDialog } from "./QuickOpenDialog";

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
    saving,
    tree,
    openTabs,
    activeTabPath,
    sidebarTab,
    searchQuery,
    searchResults,
    searching,
    diffView,
    sseStatus,
    bannerMessage,
    enterProject,
    disposeProject,
    setSidebarTab,
    setSseStatus,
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
    handleSourceUpdated,
    reconcileRemote,
  } = useIdeStore();

  const [sidebarWidth, setSidebarWidth] = useState(260);
  const [quickOpen, setQuickOpen] = useState(false);
  const [showBottomPanel, setShowBottomPanel] = useState(false);
  const [capabilities, setCapabilities] = useState<IdeCapabilityReport | null>(null);
  const [lspServers, setLspServers] = useState<IdeLSPServerStatus[]>([]);
  const [jobs, setJobs] = useState<IdeJobRecord[]>([]);
  const [activeJob, setActiveJob] = useState<IdeJobDetail | null>(null);
  const [startingJob, setStartingJob] = useState(false);
  const [diagState, setDiagState] = useState<{ key: string; items: IdeLSPDiagnostic[] }>({ key: "", items: [] });
  const [copiedPath, setCopiedPath] = useState<string | null>(null);
  const [cursorPos, setCursorPos] = useState<{ line: number; col: number }>({ line: 1, col: 1 });
  const [revealLine, setRevealLine] = useState<{ path: string; line: number } | null>(null);
  const [diffLayout, setDiffLayout] = useState<"split" | "unified">("split");
  const [docView, setDocView] = useState<DocViewMode>("code");
  const [workload, setWorkload] = useState<IdeWorkloadDescriptor | null>(null);
  const [workspaceTab, setWorkspaceTab] = useState<"code" | "preview" | "api" | "sql" | "media">("code");
  const [previewAutoStartNonce, setPreviewAutoStartNonce] = useState(0);

  useEffect(() => {
    if (projectsStatus === "unknown") {
      void loadProjects();
    }
  }, [projectsStatus, loadProjects]);

  const activeProjectId = project?.id;

  useEffect(() => {
    if (!activeProjectId) return;
    void enterProject(activeProjectId, mode);
    return () => {
      disposeProject();
    };
  }, [activeProjectId, mode, enterProject, disposeProject]);

  useEffect(() => {
    if (!activeProjectId) return;
    let sawError = false;
    const unsub = subscribeProjectEvents(activeProjectId, {
      onConnected: () => {
        setSseStatus("connected");
        if (sawError) {
          sawError = false;
          void reconcileRemote();
        }
      },
      onError: () => {
        sawError = true;
        setSseStatus("error");
      },
      onSourceUpdated: (payload) => {
        void handleSourceUpdated(payload.revision, payload.changedPaths);
      },
      onDeleted: () => {
        navigate("/projects");
      },
    });
    return () => unsub();
  }, [activeProjectId, setSseStatus, handleSourceUpdated, reconcileRemote, navigate]);

  useEffect(() => {
    if (!activeProjectId || mode !== "highcode") return;
    const ac = new AbortController();
    void getIdeCapabilitiesApi(activeProjectId, ac.signal).then((res) => {
      if (res.ok) setCapabilities(res.data.capabilities);
    });
    void getIdeLspStatusApi(activeProjectId, ac.signal).then((res) => {
      if (res.ok) setLspServers(res.data);
    });
    void listIdeJobsApi(activeProjectId, ac.signal).then((res) => {
      if (res.ok) setJobs(res.data);
    });
    void getIdeWorkloadApi(activeProjectId, ac.signal).then((res) => {
      if (res.ok) setWorkload(res.data);
    });
    return () => ac.abort();
  }, [activeProjectId, mode]);

  useEffect(() => {
    if (!activeProjectId || !activeJob || activeJob.done) return;
    const timer = window.setInterval(() => {
      void getIdeJobApi(activeProjectId, activeJob.job.id, 0).then((res) => {
        if (res.ok) {
          setActiveJob(res.data);
          setJobs((prev) => prev.map((j) => (j.id === res.data.job.id ? res.data.job : j)));
        }
      });
    }, 600);
    return () => window.clearInterval(timer);
  }, [activeProjectId, activeJob]);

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
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [setSidebarTab]);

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
  const diagKey = lspEligible ? `${activeProjectId}:${activeTabPathForLsp}:${revision}:${bufferDigest}` : "";

  useEffect(() => {
    if (!activeProjectId || !lspEligible) return;
    const lang = detectLanguage(activeTabPathForLsp);
    if (lang !== "go" && lang !== "rust" && lang !== "typescript") return;
    const ac = new AbortController();
    const timer = window.setTimeout(() => {
      void getIdeLspDiagnosticsApi(activeProjectId, lang, activeTabPathForLsp, activeTabContentForLsp, ac.signal).then((res) => {
        if (res.ok) setDiagState({ key: diagKey, items: res.data });
      });
    }, 500);
    return () => {
      window.clearTimeout(timer);
      ac.abort();
    };
  }, [activeProjectId, lspEligible, diagKey, activeTabPathForLsp, activeTabContentForLsp]);

  const visibleDiagnostics = lspEligible && diagState.key === diagKey ? diagState.items : [];
  const activeSnapshot = useMemo(
    () => snapshots.find((s) => s.generationId === selectedGenerationId) ?? null,
    [snapshots, selectedGenerationId],
  );
  const dirty = hasUnsavedChanges(openTabs);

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

          <GitHubToolbarButton projectId={project.id} dirtyLocal={dirty} onSynced={() => void enterProject(project.id, mode)} />
          <ThemeToggle />
          <UserMenu />
        </div>
      </header>

      {bannerMessage && (
        <div
          role="status"
          className="flex items-center justify-between gap-2 border-b border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs text-amber-700 dark:text-amber-300"
        >
          <span className="flex items-center gap-1.5">
            <AlertTriangle className="size-3.5 shrink-0" />
            {bannerMessage}
          </span>
          <button type="button" onClick={clearBanner} aria-label="Dismiss notice" className="rounded p-0.5 hover:bg-amber-500/20">
            <X className="size-3.5" />
          </button>
        </div>
      )}

      {error && (
        <div role="alert" className="border-b border-destructive/30 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
          {error}
        </div>
      )}

      <div className="flex min-h-0 flex-1 overflow-hidden">
        <nav
          aria-label="IDE sidebar sections"
          className="flex w-11 shrink-0 flex-col items-center gap-1 border-r border-border bg-card py-2"
        >
          <Button
            type="button"
            variant={sidebarTab === "explorer" ? "secondary" : "ghost"}
            size="icon-sm"
            aria-label="Explorer"
            title="Explorer"
            onClick={() => setSidebarTab("explorer")}
          >
            <Files className="size-4" />
          </Button>
          <Button
            type="button"
            variant={sidebarTab === "search" ? "secondary" : "ghost"}
            size="icon-sm"
            aria-label="Search"
            title="Search (Ctrl+Shift+F)"
            onClick={() => setSidebarTab("search")}
          >
            <Search className="size-4" />
          </Button>
          <Button
            type="button"
            variant={sidebarTab === "history" ? "secondary" : "ghost"}
            size="icon-sm"
            aria-label={mode === "highcode" ? "Revision History" : "Snapshots"}
            title={mode === "highcode" ? "Revision History" : "Snapshots"}
            onClick={() => setSidebarTab("history")}
          >
            <History className="size-4" />
          </Button>
        </nav>

        <aside style={{ width: sidebarWidth }} className="flex min-h-0 shrink-0 flex-col border-r border-border bg-card/40">
          {sidebarTab === "explorer" && (
            <IdeFileExplorer
              entries={tree}
              activePath={activeTabPath}
              readOnly={readOnly}
              onSelectFile={(p) => void openFile(p)}
              onCreateFile={(p) => createFile(p)}
              onRenameFile={(oldP, newP) => renameFile(oldP, newP)}
              onDeleteFile={(p) => deleteFile(p)}
            />
          )}
          {sidebarTab === "search" && (
            <IdeSearchPanel
              query={searchQuery}
              results={searchResults}
              searching={searching}
              onSearch={(q) => void runSearch(q)}
              onSelectMatch={(p, line) => {
                setRevealLine({ path: p, line });
                void openFile(p);
              }}
            />
          )}
          {sidebarTab === "history" && (
            <IdeHistoryPanel
              mode={mode}
              snapshots={snapshots}
              selectedGenerationId={selectedGenerationId}
              generatingDraft={generatingDraft}
              onSelectSnapshot={(id) => void selectSnapshot(id)}
              onGenerateDraft={() => void generateDraftSnapshot()}
              revision={revision}
              history={history}
              onOpenDiff={(fromRev, toRev) => void openRevisionDiff(fromRev, toRev)}
              onRevert={(targetRev) => revertRevision(targetRev)}
            />
          )}
        </aside>

        <PanelResizeHandle
          side="left"
          label="Resize file explorer"
          width={sidebarWidth}
          min={180}
          max={480}
          onResize={setSidebarWidth}
          onCommit={setSidebarWidth}
          onReset={() => setSidebarWidth(260)}
        />

        <main className="flex min-w-0 flex-1 flex-col overflow-hidden">
          {mode === "highcode" && (workload?.applicableTabs?.length ?? 0) > 1 && (
            <div className="flex h-8 shrink-0 items-center gap-1 border-b border-border bg-card/70 px-2">
              {(workload?.applicableTabs ?? ["code"]).map((t) => (
                <Button key={t} type="button" size="xs" variant={workspaceTab === t ? "secondary" : "ghost"} onClick={() => setWorkspaceTab(t as typeof workspaceTab)}>
                  {t.toUpperCase()}
                </Button>
              ))}
            </div>
          )}
          {workspaceTab === "preview" && mode === "highcode" && (
            <IdePreviewPanel projectId={project.id} revision={revision} previewSupported={Boolean(workload?.preview.supported)} blockedReason={workload?.preview.reason} autoStartNonce={previewAutoStartNonce} />
          )}
          {workspaceTab === "api" && mode === "highcode" && <IdeApiTab projectId={project.id} />}
          {workspaceTab === "sql" && mode === "highcode" && <IdeSqlTab projectId={project.id} />}
          {workspaceTab === "media" && mode === "highcode" && <IdeMediaTab projectId={project.id} />}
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
                <IdeDiffView original={diffView.original} modified={diffView.modified} layout={diffLayout} />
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
                <div className="flex flex-1 items-center justify-center text-xs text-muted-foreground">Loading file...</div>
              ) : activeTab.error ? (
                <div className="flex flex-1 items-center justify-center text-xs text-destructive">{activeTab.error}</div>
              ) : activeTab.binary ? (
                <div className="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-xs text-muted-foreground">
                  <Lock className="size-6 opacity-60" />
                  <p className="font-medium text-foreground">Binary file ({formatBytes(activeTab.size)})</p>
                  <p>Binary files are not editable in the text editor.</p>
                </div>
              ) : docView === "preview" && isPreviewableDocPath(activeTab.path) ? (
                <div className="min-h-0 flex-1"><IdeMarkdownPreview path={activeTab.path} content={activeTab.content} /></div>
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
                            const res = await getIdeLspHoverApi(project.id, lang, activeTab.path, activeTab.content, line, col);
                            return res.ok && res.data.found ? (res.data.contents ?? null) : null;
                          }
                        : undefined
                    }
                    onComplete={
                      mode === "highcode" && !activeTab.binary
                        ? async (line, col) => {
                            const lang = detectLanguage(activeTab.path);
                            if (lang !== "go" && lang !== "rust" && lang !== "typescript") return [];
                            const res = await getIdeLspCompletionApi(project.id, lang, activeTab.path, activeTab.content, line, col);
                            return res.ok ? res.data : [];
                          }
                        : undefined
                    }
                    onDefinition={
                      mode === "highcode" && !activeTab.binary
                        ? async (line, col) => {
                            const lang = detectLanguage(activeTab.path);
                            if (lang !== "go" && lang !== "rust" && lang !== "typescript") return;
                            const res = await getIdeLspDefinitionApi(project.id, lang, activeTab.path, activeTab.content, line, col);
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
                    <IdeMarkdownPreview path={activeTab.path} content={activeTab.content} />
                  )}
                </div>
              )}
            </div>
          ) : workspaceTab === "code" ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
              {loading ? (
                <p className="text-xs text-muted-foreground">Loading project files...</p>
              ) : mode === "lowcode" && snapshots.length === 0 ? (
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
          ) : null}
        </main>
      </div>

      {mode === "highcode" && showBottomPanel && (
        <IdeJobsPanel
          projectId={project.id} revision={revision}
          jobs={jobs} activeJob={activeJob} diagnostics={visibleDiagnostics}
          startingJob={startingJob}
          onStartTask={(taskId) => {
            setStartingJob(true);
            void startIdeJobApi(project.id, taskId).then((res) => {
              setStartingJob(false);
              if (res.ok) {
                setJobs((prev) => [res.data, ...prev.filter((j) => j.id !== res.data.id)]);
                setActiveJob({ job: res.data, output: "", nextOffset: 0, done: false });
              }
            });
          }}
          onSelectJob={(jobId) => void getIdeJobApi(project.id, jobId, 0).then((res) => { if (res.ok) setActiveJob(res.data); })}
          onCancelJob={(jobId) => void cancelIdeJobApi(project.id, jobId).then((res) => { if (res.ok) void getIdeJobApi(project.id, jobId, 0).then((det) => { if (det.ok) setActiveJob(det.data); }); })}
          onEvictCache={() => void evictIdeCacheApi(project.id)}
          onPublished={() => { if (workload?.preview.supported) { setPreviewAutoStartNonce((n) => n + 1); setWorkspaceTab("preview"); } }}
          onSelectDiagnostic={(p, line) => { void openFile(p); setRevealLine({ path: p, line }); }} onClose={() => setShowBottomPanel(false)}
        />
      )}

      <footer className="flex h-6 shrink-0 items-center justify-between border-t border-border bg-card px-3 text-[11px] text-muted-foreground">
        <div className="flex items-center gap-3">
          <span>{mode === "highcode" ? `High-Code · r${revision}` : "Low-Code · Read-Only Inspection"}</span>
          <span className="hidden sm:inline">SSE: {sseStatus}</span>
          <span className="hidden md:inline">
            {mode === "highcode"
              ? `Sandbox: ${capabilities?.strictReady ? capabilities.sandbox.activeDriver : "blocked"} · LSP: ${
                  lspServers.filter((s) => s.status === "supported").map((s) => s.server).join(", ") || "unavailable"
                }`
              : "Read-only artifact browser"}
          </span>
        </div>
        {activeTab && !activeTab.binary && (
          <span className="font-mono">
            Ln {cursorPos.line}, Col {cursorPos.col}
          </span>
        )}
      </footer>

      <QuickOpenDialog
        open={quickOpen}
        files={tree}
        onOpenChange={setQuickOpen}
        onSelect={(p) => void openFile(p)}
      />
    </div>
  );
}
