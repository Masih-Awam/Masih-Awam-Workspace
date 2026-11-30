import { AlertCircle, Database, Loader2, MoreHorizontal, RotateCw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { kindLabel, techLabel, type Project } from "@/domain/project";
import { ProjectIcon } from "./ProjectIcon";

interface Props {
  project: Project;
  checking?: boolean;
  openError?: string | null;
  onOpen: () => void;
  onRename: () => void;
  onDelete: () => void;
  onConfigureDatabase?: () => void;
}

export function ProjectCard({
  project,
  checking = false,
  openError = null,
  onOpen,
  onRename,
  onDelete,
  onConfigureDatabase,
}: Props) {
  return (
    <Card className="group relative gap-3 p-4 transition-colors hover:border-ring/60">
      <div className="flex items-start gap-3">
        <ProjectIcon name={project.name} colorId={project.colorId} logo={project.logo} />
        <div className="min-w-0 flex-1">
          <button
            type="button"
            disabled={checking}
            onClick={onOpen}
            className="block max-w-full text-left break-words font-medium after:absolute after:inset-0 focus-visible:outline-none disabled:cursor-wait"
          >
            {project.name}
          </button>
          <p className="line-clamp-2 min-h-8 text-xs text-muted-foreground">
            {project.description || "No description"}
          </p>
        </div>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`Actions for ${project.name}`}
              className="relative z-10"
            >
              <MoreHorizontal className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem disabled={checking} onSelect={onOpen}>
              Open
            </DropdownMenuItem>
            {onConfigureDatabase && (
              <DropdownMenuItem onSelect={onConfigureDatabase}>Database settings</DropdownMenuItem>
            )}
            <DropdownMenuItem onSelect={onRename}>Rename</DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onSelect={onDelete}>
              Delete
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <div className="flex items-center gap-2">
        <Badge variant="secondary">{kindLabel(project.kind)}</Badge>
        <Badge variant="outline">{techLabel(project)}</Badge>
        <span className="ml-auto text-xs text-muted-foreground">
          {new Date(project.updatedAt).toLocaleDateString("en-US", {
            month: "short",
            day: "numeric",
          })}
        </span>
      </div>
      {checking && (
        <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Loader2 className="size-3.5 animate-spin" />
          <span>Checking database connection...</span>
        </div>
      )}
      {!checking && openError && (
        <div
          role="alert"
          className="relative z-10 space-y-2 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs text-destructive"
        >
          <div className="flex items-start gap-1.5">
            <AlertCircle className="mt-0.5 size-3.5 shrink-0" />
            <span className="min-w-0 break-words">{openError}</span>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button type="button" variant="outline" size="xs" onClick={onOpen}>
              <RotateCw className="size-3" /> Retry
            </Button>
            {onConfigureDatabase && (
              <Button type="button" variant="outline" size="xs" onClick={onConfigureDatabase}>
                <Database className="size-3" /> Configure DB
              </Button>
            )}
          </div>
        </div>
      )}
    </Card>
  );
}
