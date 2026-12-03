import { useState } from "react";
import { ExternalLink, Monitor, Smartphone, Tablet } from "lucide-react";
import type { ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useStudioStore } from "@/store/studio-store";
import { EditableTitle } from "../EditableTitle";
import { UiuxPreviewFrame } from "./UiuxPreviewFrame";
import { resolveUiuxScreenByHref } from "./uiux-navigation";

type PreviewViewport = "desktop" | "tablet" | "mobile";

/**
 * Full-width live preview canvas for UI/UX Prototype (`kind === "uiux"`) screens.
 * Raw HTML/CSS/JS editing lives in the right Properties panel under the HTML tab.
 */
export function UiuxHtmlEditor({ project, element }: { project: Project; element: ScreenElement }) {
  const openElement = useStudioStore((state) => state.openElement);
  const [viewport, setViewport] = useState<PreviewViewport>("desktop");

  const html = element.html ?? "";

  const previewWidthClass =
    viewport === "mobile"
      ? "w-[390px] max-w-full rounded-xl border border-[#E0E2E0] shadow-xs"
      : viewport === "tablet"
        ? "w-[768px] max-w-full rounded-xl border border-[#E0E2E0] shadow-xs"
        : "w-full h-full";

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      {/* Toolbar */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-card px-4 py-2">
        <div className="flex min-w-0 items-center gap-3">
          <EditableTitle projectId={project.id} elementId={element.id} name={element.name} />
          <span className="rounded-md border border-border bg-muted/50 px-2 py-0.5 font-mono text-[11px] text-muted-foreground">
            {element.route || "/"}
          </span>
        </div>

        <div className="flex items-center gap-2">
          {/* Viewport Switcher */}
          <div className="inline-flex items-center rounded-md border border-border bg-muted/40 p-0.5">
            {(
              [
                { id: "desktop", label: "Desktop", Icon: Monitor },
                { id: "tablet", label: "Tablet", Icon: Tablet },
                { id: "mobile", label: "Mobile", Icon: Smartphone },
              ] as const
            ).map(({ id, label, Icon }) => (
              <button
                key={id}
                type="button"
                title={label}
                onClick={() => setViewport(id)}
                className={`inline-flex h-6 items-center justify-center rounded px-2 text-xs transition-colors ${
                  viewport === id
                    ? "bg-background text-foreground shadow-xs"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Icon className="size-3.5" />
              </button>
            ))}
          </div>

          <a
            href={`/projects/${project.id}/preview?screen=${encodeURIComponent(element.id)}`}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
          >
            <ExternalLink className="size-3.5" />
            Full UI
          </a>
        </div>
      </div>

      {/* Live Preview Canvas */}
      <div
        className={`flex min-h-0 flex-1 items-start justify-center overflow-auto bg-[#F0F4F9] ${
          viewport === "desktop" ? "p-0" : "p-6"
        }`}
      >
        <div
          className={`overflow-hidden bg-white ${previewWidthClass} ${
            viewport === "desktop" ? "h-full" : "min-h-[640px] h-full"
          }`}
        >
          <UiuxPreviewFrame
            html={html}
            title={`${element.name} preview`}
            className="h-full w-full border-0 bg-white"
            onNavigateHref={(href) => {
              const target = resolveUiuxScreenByHref(project, href);
              if (target) openElement(target.id);
            }}
          />
        </div>
      </div>
    </div>
  );
}
