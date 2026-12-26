import { AlertCircle, Database, ExternalLink, Loader2, MoreHorizontal, RotateCw, Square } from "lucide-react";
import { appAddress, type RuntimeStatus } from "@/adapters/runtime-api";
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
import { authoringModeOf, kindLabel, techLabel, type Project } from "@/domain/project";
import { ProjectIcon } from "./ProjectIcon";

interface Props {
  project: Project;
  checking?: boolean;
  openError?: string | null;
  runtime?: RuntimeStatus | null;
  stopping?: boolean;
  onOpen: () => void;
  onInspectCode?: () => void;
  onRename: () => void;
  onDelete: () => void;
  onConfigureDatabase?: () => void;
  onStop?: () => void;
}

export function ProjectCard({
  project,
  checking = false,
  openError = null,
  runtime = null,
  stopping = false,
  onOpen,
  onInspectCode,
  onRename,
  onDelete,
  onConfigureDatabase,
  onStop,
}: Props) {
  const isHighCode = authoringModeOf(project) === "highcode";
  return (
    <Card className="workspace-tile group relative gap-3.5 rounded-2xl p-4 transition-colors hover:border-ring/45">
      <div className="flex items-start gap-3">
        <ProjectIcon name={project.name} colorId={project.colorId} logo={project.logo} />
        <div className="min-w-0 flex-1">
          <button
            type="button"
            disabled={checking}
            onClick={onOpen}
            className="block max-w-full text-left break-words font-medium tracking-[-0.015em] after:absolute after:inset-0 focus-visible:outline-none disabled:cursor-wait"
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
            {!isHighCode && onInspectCode && (
              <DropdownMenuItem onSelect={onInspectCode}>Inspect Code</DropdownMenuItem>
            )}
            {runtime?.running && onStop && (
              <DropdownMenuItem disabled={stopping} onSelect={onStop}>
                Stop server
              </DropdownMenuItem>
            )}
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
      <div className="flex flex-wrap items-center gap-2">
        {isHighCode && <Badge variant="default">High-Code</Badge>}
        <Badge variant="secondary">{kindLabel(project.kind)}</Badge>
        <Badge variant="outline">{techLabel(project)}</Badge>
        <span className="ml-auto font-mono text-[11px] text-muted-foreground tabular-nums">
          {new Date(project.updatedAt).toLocaleDateString("en-US", {
            month: "short",
            day: "numeric",
          })}
        </span>
      </div>
      {runtime?.running && (
        <div className="relative z-10 flex items-center justify-between gap-2 rounded-lg border border-ring/30 bg-success/10 px-2.5 py-1.5 text-xs">
          <div className="flex min-w-0 items-center gap-1.5 text-success">
            <span className="size-1.5 shrink-0 rounded-full bg-success" />
            <span className="font-medium">Running</span>
            {runtime.port > 0 && <span className="font-mono text-muted-foreground tabular-nums">:{runtime.port}</span>}
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <a
              href={appAddress(runtime)}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-6 items-center gap-1 rounded px-1.5 text-xs font-medium text-foreground hover:bg-muted"
            >
              <ExternalLink className="size-3" /> Open
            </a>
            {onStop && (
              <Button
                type="button"
                variant="ghost"
                size="xs"
                disabled={stopping}
                onClick={onStop}
                className="h-6 px-1.5 text-xs text-destructive hover:bg-destructive/10 hover:text-destructive"
              >
                {stopping ? <Loader2 className="size-3 animate-spin" /> : <Square className="size-3 fill-current" />}
                Stop
              </Button>
            )}
          </div>
        </div>
      )}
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
