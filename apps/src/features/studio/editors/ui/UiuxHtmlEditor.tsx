import { useState } from "react";
import { ExternalLink, Film, Layers, Monitor, Smartphone, Tablet, X } from "lucide-react";
import type { ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { composeUiuxHtml } from "@/domain/uiux-shell";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { EditableTitle } from "../EditableTitle";
import { ExportVideoDialog } from "./ExportVideoDialog";
import { UiuxPreviewFrame } from "./UiuxPreviewFrame";
import { resolveUiuxScreenByHref } from "./uiux-navigation";

type PreviewViewport = "desktop" | "tablet" | "mobile";

/**
 * Full-width live preview canvas for UI/UX Prototype (`kind === "uiux"`) screens.
 * Raw HTML/CSS/JS editing lives in the right Properties panel under the HTML tab.
 */
export function UiuxHtmlEditor({ project, element }: { project: Project; element: ScreenElement }) {
  const openElement = useStudioStore((state) => state.openElement);
  const setUiuxShell = useProjectsStore((state) => state.setUiuxShell);
  const [viewport, setViewport] = useState<PreviewViewport>("desktop");
  const [exportVideoOpen, setExportVideoOpen] = useState(false);
  const [shellEditorOpen, setShellEditorOpen] = useState(false);
  const [shellDraft, setShellDraft] = useState("");

  const composedHtml = composeUiuxHtml(element, project.uiuxShell);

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
          {element.shell === "app" && (
            <span className="inline-flex items-center gap-1 rounded-md border border-primary/30 bg-primary/10 px-2 py-0.5 text-[11px] font-medium text-primary">
              <Layers className="size-3" />
              App Shell
            </span>
          )}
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

          {project.uiuxShell && (
            <button
              type="button"
              onClick={() => {
                setShellDraft(project.uiuxShell ?? "");
                setShellEditorOpen(true);
              }}
              className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
            >
              <Layers className="size-3.5" />
              Edit Shell
            </button>
          )}
          <button
            type="button"
            onClick={() => setExportVideoOpen(true)}
            className="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-background px-2.5 text-xs font-medium text-foreground transition-colors hover:bg-muted"
          >
            <Film className="size-3.5" />
            Export Video
          </button>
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
            html={composedHtml}
            title={`${element.name} preview`}
            className="h-full w-full border-0 bg-white"
            onNavigateHref={(href) => {
              const target = resolveUiuxScreenByHref(project, href);
              if (target) openElement(target.id);
            }}
          />
        </div>
      </div>
      {shellEditorOpen && (
        <div role="dialog" aria-modal="true" aria-label="Edit Shared App Shell" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <div className="flex h-[min(680px,85vh)] w-full max-w-3xl flex-col overflow-hidden rounded-lg border bg-background shadow-xl">
            <div className="flex items-center justify-between border-b px-4 py-2.5">
              <div>
                <h2 className="text-sm font-semibold">Shared App Shell</h2>
                <p className="text-[11px] text-muted-foreground">
                  Applies to every screen with <code className="font-mono">shell="app"</code>. Keep <code className="font-mono">&lt;!-- @slot:content --&gt;</code> where page content injects.
                </p>
              </div>
              <button
                type="button"
                aria-label="Close shell editor"
                onClick={() => setShellEditorOpen(false)}
                className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <X className="size-4" />
              </button>
            </div>
            <div className="min-h-0 flex-1 p-3">
              <textarea
                aria-label="Shared App Shell HTML"
                spellCheck={false}
                value={shellDraft}
                onChange={(e) => setShellDraft(e.target.value)}
                className="h-full w-full resize-none rounded-md border border-border bg-muted/30 p-3 font-mono text-xs leading-relaxed focus:border-ring focus:outline-none"
              />
            </div>
            <div className="flex items-center justify-end gap-2 border-t px-4 py-2.5">
              <button
                type="button"
                onClick={() => setShellEditorOpen(false)}
                className="inline-flex h-8 items-center rounded-md border border-border px-3 text-xs font-medium hover:bg-muted"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={!shellDraft.trim()}
                onClick={() => {
                  setUiuxShell(project.id, shellDraft);
                  setShellEditorOpen(false);
                }}
                className="inline-flex h-8 items-center rounded-md bg-primary px-3 text-xs font-medium text-primary-foreground hover:opacity-90 disabled:opacity-50"
              >
                Save Shell
              </button>
            </div>
          </div>
        </div>
      )}
      {exportVideoOpen && (
        <ExportVideoDialog
          open={exportVideoOpen}
          onClose={() => setExportVideoOpen(false)}
          projectId={project.id}
          screenId={element.id}
          screenName={element.name}
          screenHtml={composedHtml}
        />
      )}
    </div>
  );
}
