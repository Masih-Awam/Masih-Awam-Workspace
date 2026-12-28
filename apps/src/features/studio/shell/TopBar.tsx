import { lazy, Suspense, useState } from "react";
import { DialogOverlaySkeleton } from "@/components/PageSkeletons";
import { ArrowLeft, Check, ChevronLeft, ChevronRight, CircleAlert, Code2, ExternalLink, Loader2, MoreVertical, Redo2, Undo2, Wrench, X } from "lucide-react";
import { useStore } from "zustand";
import { Link } from "react-router-dom";
import { viewAppApi } from "@/adapters/runtime-api";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { kindLabel, techLabel, type Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { ProjectSyncStatus } from "./ProjectSyncStatus";

const ToolchainsDialog = lazy(() =>
  import("./ToolchainsDialog").then((module) => ({ default: module.ToolchainsDialog })),
);

function IconButton({
  label,
  disabled,
  onClick,
  children,
}: {
  label: string;
  disabled?: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label={label} disabled={disabled} onClick={onClick}>
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}

/** A Frontend project on React is an app that 1-Click Publish builds and runs. */
const isApp = (project: Project) => project.kind === "frontend" && project.stackId === "react";

function PublishActionButton({
  publishState,
  onPublish,
  viewApp,
}: {
  publishState: PublishButtonState;
  onPublish: () => void;
  /** Set for a project that is a running app: once published with nothing new, the button opens it. */
  viewApp?: () => void;
}) {
  if (publishState.status === "publishing") {
    return (
      <Button size="sm" disabled className="rounded-full bg-primary px-3 font-medium text-primary-foreground shadow-none sm:px-4">
        <Loader2 className="size-3.5 animate-spin" />
        <span>Publishing…</span>
      </Button>
    );
  }

  if (publishState.status === "up_to_date" && viewApp) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <Button size="sm" onClick={viewApp} className="rounded-full bg-primary px-3 font-medium text-primary-foreground shadow-none hover:bg-primary/90 sm:px-4 dark:hover:bg-[#EAFFD8]">
            <ExternalLink className="size-3.5" />
            <span>Open app</span>
          </Button>
        </TooltipTrigger>
        <TooltipContent>Published. Open the running app in a new tab.</TooltipContent>
      </Tooltip>
    );
  }

  if (publishState.status === "checking") {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span tabIndex={0} className="inline-flex">
            <Button size="sm" variant="outline" disabled className="rounded-full px-3 font-medium shadow-none sm:px-4">
              <Loader2 className="size-3.5 animate-spin" />
              <span className="sm:hidden">Publish</span>
              <span className="hidden sm:inline">Checking...</span>
            </Button>
          </span>
        </TooltipTrigger>
        <TooltipContent>Checking database sync status...</TooltipContent>
      </Tooltip>
    );
  }

  if (publishState.status === "up_to_date") {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span tabIndex={0} className="inline-flex">
            <Button size="sm" variant="outline" disabled className="rounded-full px-3 font-medium shadow-none sm:px-4">
              <Check className="size-3.5 text-success" />
              <span>Published</span>
            </Button>
          </span>
        </TooltipTrigger>
        <TooltipContent>No changes to publish</TooltipContent>
      </Tooltip>
    );
  }

  if (publishState.status === "errors") {
    const errPlural = publishState.errorCount === 1 ? "" : "s";
    const warnSuffix = publishState.warningCount
      ? `, ${publishState.warningCount} warning${publishState.warningCount === 1 ? "" : "s"}`
      : "";
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            size="sm"
            onClick={onPublish}
            className="rounded-full bg-destructive px-3 font-medium text-white shadow-none hover:bg-destructive/90 sm:px-4 dark:bg-red-600 dark:hover:bg-red-500"
          >
            <CircleAlert className="size-3.5" />
            <span className="sm:hidden">Publish</span>
            <span className="hidden sm:inline">1-Click Publish</span>
          </Button>
        </TooltipTrigger>
        <TooltipContent>{`${publishState.errorCount} error${errPlural}${warnSuffix} in TrueChange. Click to review.`}</TooltipContent>
      </Tooltip>
    );
  }

  const changeCount = publishState.changeCount;
  const tooltipText = changeCount
    ? `Publish ${changeCount} schema change${changeCount === 1 ? "" : "s"} to database`
    : "Publish changes";

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          size="sm"
          onClick={onPublish}
          className="rounded-full bg-primary px-3 font-medium text-primary-foreground shadow-none hover:bg-primary/90 sm:px-4 dark:hover:bg-[#EAFFD8]"
        >
          <span className="sm:hidden">Publish</span>
          <span className="hidden sm:inline">1-Click Publish</span>
        </Button>
      </TooltipTrigger>
      <TooltipContent>{tooltipText}</TooltipContent>
    </Tooltip>
  );
}

export function TopBar({
  project,
  publishState,
  onPublish,
}: {
  project: Project;
  publishState: PublishButtonState;
  onPublish: () => void;
}) {
  const canGoBack = useStudioStore((state) => state.cursor > 0);
  const canGoForward = useStudioStore((state) => state.cursor < state.history.length - 1);
  const back = useStudioStore((state) => state.back);
  const forward = useStudioStore((state) => state.forward);
  const temporal = useProjectsStore.temporal;
  const canUndo = useStore(temporal, (state) => state.pastStates.length > 0);
  const canRedo = useStore(temporal, (state) => state.futureStates.length > 0);
  const [toolsOpen, setToolsOpen] = useState(false);
  const [viewError, setViewError] = useState<{ message: string; url?: string } | null>(null);

  const handleViewApp = async () => {
    setViewError(null);
    const res = await viewAppApi(project.id);
    if (!res.ok) setViewError({ message: res.message, url: res.url });
  };

  return (
    <header className="flex h-12 shrink-0 items-center gap-2 overflow-x-clip border-b border-border bg-card/85 px-2 backdrop-blur-md md:px-3">
      <Button variant="ghost" size="sm" asChild aria-label="Projects">
        <Link to="/projects">
          <ArrowLeft className="size-4" /> <span className="hidden md:inline">Projects</span>
        </Link>
      </Button>
      <div className="hidden items-center gap-2 md:flex">
        <Separator orientation="vertical" className="mx-1 h-5" />
        <IconButton label="Back" disabled={!canGoBack} onClick={back}>
          <ChevronLeft className="size-4" />
        </IconButton>
        <IconButton label="Forward" disabled={!canGoForward} onClick={forward}>
          <ChevronRight className="size-4" />
        </IconButton>
        <Separator orientation="vertical" className="mx-1 h-5" />
        <IconButton label="Undo" disabled={!canUndo} onClick={() => temporal.getState().undo()}>
          <Undo2 className="size-4" />
        </IconButton>
        <IconButton label="Redo" disabled={!canRedo} onClick={() => temporal.getState().redo()}>
          <Redo2 className="size-4" />
        </IconButton>
        <Separator orientation="vertical" className="mx-1 h-5" />
      </div>
      <span className="min-w-0 truncate font-medium" title={project.name}>{project.name}</span>
      <Badge variant="secondary" className="hidden lg:inline-flex">{kindLabel(project.kind)}</Badge>
      <Badge variant="outline" className="hidden lg:inline-flex">{techLabel(project)}</Badge>
      <div className="ml-auto flex shrink-0 items-center gap-1 md:gap-2">
        {/* Back, Forward, Undo and Redo fit in a menu where the bar has no room for them. */}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-sm" className="md:hidden" aria-label="More actions">
              <MoreVertical className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem disabled={!canGoBack} onSelect={back}>
              <ChevronLeft className="size-4" /> Back
            </DropdownMenuItem>
            <DropdownMenuItem disabled={!canGoForward} onSelect={forward}>
              <ChevronRight className="size-4" /> Forward
            </DropdownMenuItem>
            <DropdownMenuItem disabled={!canUndo} onSelect={() => temporal.getState().undo()}>
              <Undo2 className="size-4" /> Undo
            </DropdownMenuItem>
            <DropdownMenuItem disabled={!canRedo} onSelect={() => temporal.getState().redo()}>
              <Redo2 className="size-4" /> Redo
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Button
          variant="outline"
          size="sm"
          asChild
          className="h-8 gap-1.5 px-2.5 text-xs"
          aria-label="Inspect Code"
        >
          <Link to={`/projects/${project.id}/code`}>
            <Code2 className="size-3.5" />
            <span className="hidden sm:inline">Code</span>
          </Link>
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => setToolsOpen(true)}
          className="h-8 gap-1.5 px-2.5 text-xs"
          aria-label="Sandbox Tools"
        >
          <Wrench className="size-3.5" />
          <span className="hidden sm:inline">Tools</span>
        </Button>
        <ProjectSyncStatus projectId={project.id} />
        <PublishActionButton publishState={publishState} onPublish={onPublish} viewApp={isApp(project) ? () => void handleViewApp() : undefined} />
        <ThemeToggle />
        <UserMenu />
      </div>
      {viewError && (
        <div
          role="alert"
          className="fixed top-14 right-3 z-50 flex max-w-sm items-center gap-2 rounded-md border border-destructive/40 bg-background px-3 py-2 text-xs text-destructive shadow-md"
        >
          <CircleAlert className="size-3.5 shrink-0" />
          <span className="flex-1">{viewError.message}</span>
          {viewError.url && (
            <a
              href={viewError.url}
              target="_blank"
              rel="noopener noreferrer"
              onClick={() => setViewError(null)}
              className="shrink-0 font-medium underline underline-offset-2"
            >
              Open app
            </a>
          )}
          <button
            type="button"
            aria-label="Dismiss error"
            onClick={() => setViewError(null)}
            className="rounded p-0.5 hover:bg-muted"
          >
            <X className="size-3" />
          </button>
        </div>
      )}
      {toolsOpen && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <ToolchainsDialog open={toolsOpen} onClose={() => setToolsOpen(false)} />
        </Suspense>
      )}
    </header>
  );
}
