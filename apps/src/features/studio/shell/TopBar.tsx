import { ArrowLeft, Check, ChevronLeft, ChevronRight, CircleAlert, Loader2, MoreVertical, Redo2, Undo2 } from "lucide-react";
import { useStore } from "zustand";
import { Link } from "react-router-dom";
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

function PublishActionButton({
  publishState,
  onPublish,
}: {
  publishState: PublishButtonState;
  onPublish: () => void;
}) {
  if (publishState.status === "checking") {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span tabIndex={0} className="inline-flex">
            <Button size="sm" variant="outline" disabled className="rounded-sm px-3 font-semibold sm:px-4 shadow-none">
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
            <Button size="sm" variant="outline" disabled className="rounded-sm px-3 font-semibold sm:px-4 shadow-none">
              <Check className="size-3.5 text-emerald-600 dark:text-emerald-400" />
              <span>Published</span>
            </Button>
          </span>
        </TooltipTrigger>
        <TooltipContent>No changes to publish</TooltipContent>
      </Tooltip>
    );
  }

  if (publishState.status === "errors") {
    const plural = publishState.errorCount === 1 ? "" : "s";
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            size="sm"
            onClick={onPublish}
            className="rounded-sm bg-destructive px-3 font-semibold sm:px-4 text-white shadow-none hover:bg-destructive/90"
          >
            <CircleAlert className="size-3.5" />
            <span className="sm:hidden">Publish</span>
            <span className="hidden sm:inline">1-Click Publish</span>
          </Button>
        </TooltipTrigger>
        <TooltipContent>{`${publishState.errorCount} error${plural} in TrueChange. Click to review.`}</TooltipContent>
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
          className="rounded-sm bg-emerald-600 px-3 font-semibold sm:px-4 text-white shadow-none hover:bg-emerald-700"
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

  return (
    <header className="flex h-12 shrink-0 items-center gap-2 border-b px-2 md:px-3">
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
        <PublishActionButton publishState={publishState} onPublish={onPublish} />
        <ThemeToggle />
        <UserMenu />
      </div>
    </header>
  );
}
