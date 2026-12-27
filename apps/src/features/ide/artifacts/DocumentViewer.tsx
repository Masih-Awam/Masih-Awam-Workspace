import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight, Download, FileText, ZoomIn, ZoomOut } from "lucide-react";
import { getIdeArtifactPreviewApi } from "@/adapters/ide-artifacts-api";
import { InlineStatusSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import type { IdeArtifactRecord, IdeDocumentPreview } from "@/domain/artifacts";

export function DocumentViewer({ artifact }: { artifact: IdeArtifactRecord }) {
  const [preview, setPreview] = useState<IdeDocumentPreview | null>(null);
  const [loading, setLoading] = useState(true);
  const [errMsg, setErrMsg] = useState("");
  const [pageIdx, setPageIdx] = useState(0);
  const [zoomPct, setZoomPct] = useState(100);

  useEffect(() => {
    const ac = new AbortController();
    setLoading(true);
    setErrMsg("");
    setPreview(null);
    setPageIdx(0);

    void getIdeArtifactPreviewApi(artifact.projectId, artifact.id, ac.signal).then((res) => {
      if (ac.signal.aborted) return;
      setLoading(false);
      if (!res.ok) {
        setErrMsg(res.message);
        return;
      }
      setPreview(res.data);
    });

    return () => ac.abort();
  }, [artifact.projectId, artifact.id]);

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded border border-border bg-muted/20 px-2.5 py-1.5">
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          <FileText className="size-3.5" />
          <span className="font-mono">
            {preview?.kind?.toUpperCase() || artifact.mediaType} · {preview?.pageCount ?? artifact.metadata.pageCount ?? 1}{" "}
            {preview?.kind === "pptx" ? "slide" : "page"}
            {(preview?.pageCount ?? artifact.metadata.pageCount ?? 1) === 1 ? "" : "s"}
          </span>
        </div>

        <div className="flex items-center gap-1.5">
          {preview?.kind === "pdf" && (preview.pages?.length ?? 0) > 0 && (
            <>
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Zoom out"
                disabled={zoomPct <= 75}
                onClick={() => setZoomPct((z) => Math.max(75, z - 25))}
              >
                <ZoomOut className="size-3" />
              </Button>
              <span className="font-mono text-[11px]">{zoomPct}%</span>
              <Button
                type="button"
                size="icon-xs"
                variant="ghost"
                aria-label="Zoom in"
                disabled={zoomPct >= 150}
                onClick={() => setZoomPct((z) => Math.min(150, z + 25))}
              >
                <ZoomIn className="size-3" />
              </Button>
            </>
          )}
          {artifact.downloadUrl && (
            <a
              href={artifact.downloadUrl}
              download={artifact.filename}
              className="inline-flex h-6 items-center gap-1 rounded border border-border px-2 text-xs hover:bg-accent"
            >
              <Download className="size-3" /> Download
            </a>
          )}
        </div>
      </div>

      {loading && <InlineStatusSkeleton label={`Rendering ${artifact.filename} preview...`} />}

      {errMsg && (
        <div role="alert" className="rounded border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          {errMsg}
        </div>
      )}

      {preview?.warning && (
        <div role="status" className="rounded border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
          {preview.warning}
        </div>
      )}

      {preview?.kind === "pdf" && preview.pages && preview.pages.length > 0 && (
        <div className="space-y-2">
          {preview.pages.length > 1 && (
            <div className="flex items-center justify-center gap-2">
              <Button
                type="button"
                size="xs"
                variant="outline"
                disabled={pageIdx <= 0}
                onClick={() => setPageIdx((i) => Math.max(0, i - 1))}
              >
                <ChevronLeft className="size-3" /> Prev
              </Button>
              <span className="font-mono text-xs">
                Page {pageIdx + 1} / {preview.pages.length}
              </span>
              <Button
                type="button"
                size="xs"
                variant="outline"
                disabled={pageIdx >= preview.pages.length - 1}
                onClick={() => setPageIdx((i) => Math.min((preview.pages?.length ?? 1) - 1, i + 1))}
              >
                Next <ChevronRight className="size-3" />
              </Button>
            </div>
          )}
          <div className="flex max-h-[420px] justify-center overflow-auto rounded border border-border bg-muted/10 p-3">
            <img
              src={preview.pages[pageIdx]}
              alt={`${artifact.filename} page ${pageIdx + 1}`}
              style={{ width: `${zoomPct}%`, maxWidth: "760px" }}
              className="h-auto rounded bg-white shadow"
            />
          </div>
        </div>
      )}

      {preview?.kind === "docx" && (
        <div className="max-h-[420px] space-y-3 overflow-y-auto rounded border border-border bg-card p-5 text-sm leading-relaxed">
          {(preview.blocks?.length ?? 0) === 0 ? (
            <p className="text-xs text-muted-foreground">Document contains no readable text blocks.</p>
          ) : (
            preview.blocks?.map((b, i) => {
              if (b.type === "heading") {
                return (
                  <h4 key={i} className="text-base font-semibold tracking-tight">
                    {b.text}
                  </h4>
                );
              }
              if (b.type === "table" && b.rows) {
                return (
                  <div key={i} className="overflow-x-auto rounded border border-border">
                    <table className="w-full border-collapse text-xs">
                      <tbody>
                        {b.rows.map((row, ri) => (
                          <tr key={ri} className="border-b border-border last:border-0">
                            {row.map((cell, ci) => (
                              <td key={ci} className="border-r border-border px-2.5 py-1.5 last:border-0">
                                {cell}
                              </td>
                            ))}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                );
              }
              return (
                <p key={i} className="whitespace-pre-wrap text-xs text-foreground/90">
                  {b.text}
                </p>
              );
            })
          )}
        </div>
      )}

      {preview?.kind === "pptx" && preview.slides && (
        <div className="space-y-2.5">
          {preview.slides.length === 0 ? (
            <p className="text-xs text-muted-foreground">Presentation contains no readable slides.</p>
          ) : (
            <>
              <div className="flex min-h-[240px] flex-col justify-between rounded-md border border-border bg-gradient-to-br from-slate-900 to-slate-950 p-6 text-slate-100 shadow-inner">
                <div className="space-y-3">
                  <span className="font-mono text-[10px] uppercase tracking-wider text-slate-400">
                    Slide {preview.slides[pageIdx]?.index ?? pageIdx + 1} / {preview.slides.length}
                  </span>
                  <h4 className="text-lg font-semibold text-white">
                    {preview.slides[pageIdx]?.title}
                  </h4>
                  {(preview.slides[pageIdx]?.bullets?.length ?? 0) > 0 && (
                    <ul className="list-disc space-y-1.5 pl-5 text-xs text-slate-200">
                      {preview.slides[pageIdx].bullets.map((pt, bi) => (
                        <li key={bi}>{pt}</li>
                      ))}
                    </ul>
                  )}
                </div>
              </div>

              {preview.slides.length > 1 && (
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={pageIdx <= 0}
                    onClick={() => setPageIdx((i) => Math.max(0, i - 1))}
                  >
                    <ChevronLeft className="size-3" /> Prev Slide
                  </Button>
                  <div className="flex flex-wrap gap-1">
                    {preview.slides.map((s, si) => (
                      <Button
                        key={s.index}
                        type="button"
                        size="xs"
                        variant={si === pageIdx ? "secondary" : "ghost"}
                        onClick={() => setPageIdx(si)}
                      >
                        {si + 1}
                      </Button>
                    ))}
                  </div>
                  <Button
                    type="button"
                    size="xs"
                    variant="outline"
                    disabled={pageIdx >= preview.slides.length - 1}
                    onClick={() => setPageIdx((i) => Math.min((preview.slides?.length ?? 1) - 1, i + 1))}
                  >
                    Next Slide <ChevronRight className="size-3" />
                  </Button>
                </div>
              )}
            </>
          )}
        </div>
      )}
    </div>
  );
}
