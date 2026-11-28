import { MoreHorizontal } from "lucide-react";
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
import { kindLabel, type Project } from "@/domain/project";
import { stackDisplay } from "@/domain/stacks";
import { ProjectIcon } from "./ProjectIcon";

interface Props {
  project: Project;
  onOpen: () => void;
  onRename: () => void;
  onDelete: () => void;
}

export function ProjectCard({ project, onOpen, onRename, onDelete }: Props) {
  return (
    <Card className="group relative gap-3 p-4 transition-colors hover:border-ring/60">
      <div className="flex items-start gap-3">
        <ProjectIcon name={project.name} colorId={project.colorId} logo={project.logo} />
        <div className="min-w-0 flex-1">
          <button
            type="button"
            onClick={onOpen}
            className="block max-w-full truncate text-left font-medium after:absolute after:inset-0 focus-visible:outline-none"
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
            <DropdownMenuItem onSelect={onOpen}>Open</DropdownMenuItem>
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
        <Badge variant="outline">{stackDisplay(project.stackId, project.frameworkId)}</Badge>
        <span className="ml-auto text-xs text-muted-foreground">
          {new Date(project.updatedAt).toLocaleDateString("en-US", {
            month: "short",
            day: "numeric",
          })}
        </span>
      </div>
    </Card>
  );
}
