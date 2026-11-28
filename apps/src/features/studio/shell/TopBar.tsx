import { ArrowLeft, ChevronLeft, ChevronRight, Redo2, Undo2 } from "lucide-react";
import { useStore } from "zustand";
import { Link } from "react-router-dom";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { kindLabel, type Project } from "@/domain/project";
import { stackDisplay } from "@/domain/stacks";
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

export function TopBar({ project, onPublish }: { project: Project; onPublish: () => void }) {
  const canGoBack = useStudioStore((state) => state.cursor > 0);
  const canGoForward = useStudioStore((state) => state.cursor < state.history.length - 1);
  const back = useStudioStore((state) => state.back);
  const forward = useStudioStore((state) => state.forward);
  const temporal = useProjectsStore.temporal;
  const canUndo = useStore(temporal, (state) => state.pastStates.length > 0);
  const canRedo = useStore(temporal, (state) => state.futureStates.length > 0);

  return (
    <header className="flex h-12 shrink-0 items-center gap-2 border-b px-3">
      <Button variant="ghost" size="sm" asChild>
        <Link to="/projects">
          <ArrowLeft className="size-4" /> Projects
        </Link>
      </Button>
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
      <span className="truncate font-medium">{project.name}</span>
      <Badge variant="secondary">{kindLabel(project.kind)}</Badge>
      <Badge variant="outline">{stackDisplay(project.stackId, project.frameworkId)}</Badge>
      <div className="ml-auto flex items-center gap-2">
        {/* Flat, text-only and green, like the 1-Click Publish button in Service Studio. */}
        <Button
          size="sm"
          onClick={onPublish}
          className="rounded-sm bg-emerald-600 px-4 font-semibold text-white shadow-none hover:bg-emerald-700"
        >
          1-Click Publish
        </Button>
        <ThemeToggle />
        <UserMenu />
      </div>
    </header>
  );
}
