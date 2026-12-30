import { useRef, useState } from "react";
import { Loader2, Plus, RotateCcw, Trash2, Upload } from "lucide-react";
import { assetPreviewUrl, uploadProjectAsset } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { quoteLiteral, unquoteLiteral } from "@/domain/expression";
import type { AssetElement, UiElement, Widget } from "@/domain/model";
import { duplicateWidget, patchWidget, removeWidget } from "@/domain/widgets";
import { useProjectsStore } from "@/shared/state/projects-store";
import { IMAGE_ACCEPT, MAX_PHOTO_BYTES, isSupportedImageFile } from "./photo-upload";

function readPlain(raw: string | undefined): string {
  const s = raw ?? "";
  return unquoteLiteral(s) ?? s;
}

function writePlain(prevRaw: string | undefined, next: string): string {
  return unquoteLiteral(prevRaw ?? "") !== null ? quoteLiteral(next) : next;
}

function LogoItemRow({
  projectId,
  ownerId,
  item,
  canRemove,
  onRemove,
}: {
  projectId: string;
  ownerId: string;
  item: Widget;
  canRemove: boolean;
  onRemove: () => void;
}) {
  const fileRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const project = useProjectsStore((s) => s.projects.find((p) => p.id === projectId));
  const addElement = useProjectsStore((s) => s.addElement);
  const updateElement = useProjectsStore((s) => s.updateElement);

  const nameWidget = item.children.find((c) => c.type === "text");
  const assets = (project?.elements ?? []).filter((e): e is AssetElement => e.kind === "asset");
  const matchedAsset = item.props.asset ? assets.find((a) => a.id === item.props.asset) : undefined;
  const assetUrl = matchedAsset ? assetPreviewUrl(projectId, matchedAsset) : "";
  const rawSrc = (item.props.src ?? "").trim().replace(/^"(.*)"$/, "$1");
  const previewUrl = assetUrl || (/^(https:\/\/|data:image\/|\/)/i.test(rawSrc) ? rawSrc : "");

  const handleUpload = async (file: File | undefined) => {
    if (!file) return;
    if (!isSupportedImageFile(file)) {
      setError("Use SVG, PNG, JPG, or WebP.");
      return;
    }
    if (file.size > MAX_PHOTO_BYTES) {
      setError("File exceeds 15 MB.");
      return;
    }
    setUploading(true);
    setError(null);
    const res = await uploadProjectAsset(projectId, file, file.name);
    setUploading(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    const created = addElement(projectId, "asset");
    if (!created) return;
    updateElement<AssetElement>(projectId, created.id, (cur) => ({
      ...cur,
      assetKind: "image",
      fileName: res.asset.fileName,
      mimeType: res.asset.mimeType,
      storageKey: res.asset.storageKey,
      size: res.asset.size,
      dataUrl: undefined,
      url: undefined,
    }));
    updateElement<UiElement>(projectId, ownerId, (cur) =>
      patchWidget(cur, item.id, { props: { asset: created.id, src: "", shellRole: "logo-item" } }),
    );
  };

  return (
    <div className="grid gap-1.5 rounded-md border border-border/60 bg-background/40 p-2">
      <input
        ref={fileRef}
        type="file"
        aria-label={`Upload SVG for ${item.name}`}
        accept={IMAGE_ACCEPT}
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          void handleUpload(f);
        }}
      />
      <div className="flex items-center gap-1.5">
        {previewUrl && <img src={previewUrl} alt="" className="h-5 w-8 shrink-0 rounded bg-muted/40 object-contain p-0.5" />}
        <Input
          aria-label={nameWidget?.name || item.name}
          className="h-7 flex-1 text-xs"
          value={nameWidget ? readPlain(nameWidget.props.text) : ""}
          onChange={(e) => {
            if (!nameWidget) return;
            const nextVal = writePlain(nameWidget.props.text, e.target.value);
            updateElement<UiElement>(projectId, ownerId, (cur) => patchWidget(cur, nameWidget.id, { props: { text: nextVal } }));
          }}
        />
        <Button type="button" variant="outline" size="xs" disabled={uploading} onClick={() => fileRef.current?.click()} title="Upload custom SVG/PNG">
          {uploading ? <Loader2 className="size-3 animate-spin" /> : <Upload className="size-3" />}
          <span className="ml-1">SVG</span>
        </Button>
        {previewUrl && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            title="Reset to default logo"
            onClick={() => updateElement<UiElement>(projectId, ownerId, (cur) => patchWidget(cur, item.id, { props: { asset: "", src: "" } }))}
          >
            <RotateCcw className="size-3" />
          </Button>
        )}
        {canRemove && (
          <Button type="button" variant="ghost" size="icon-xs" aria-label={`Remove ${item.name}`} onClick={onRemove}>
            <Trash2 className="size-3" />
          </Button>
        )}
      </div>
      {error && <p className="text-[11px] text-destructive">{error}</p>}
    </div>
  );
}

/** Inline sidebar editor for Logo Cloud caption, brand names, custom SVG/PNG uploads, and adding/removing logos. */
export function LogoCloudContentsEditor({ projectId, ownerId, widget }: { projectId: string; ownerId: string; widget: Widget }) {
  const updateElement = useProjectsStore((s) => s.updateElement);
  const captionWidget = widget.children.find((c) => c.type === "text");
  const rowWidget = widget.children.find((c) => c.type === "container");
  const items = rowWidget?.children ?? [];

  return (
    <div className="grid gap-3 border-b border-border/70 px-4 py-3">
      {captionWidget && (
        <div className="grid gap-1">
          <span className="text-[11px] font-medium text-muted-foreground">Caption</span>
          <Input
            aria-label="Caption"
            className="h-7 text-xs"
            value={readPlain(captionWidget.props.text)}
            onChange={(e) => {
              const nextVal = writePlain(captionWidget.props.text, e.target.value);
              updateElement<UiElement>(projectId, ownerId, (cur) => patchWidget(cur, captionWidget.id, { props: { text: nextVal } }));
            }}
          />
        </div>
      )}

      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-semibold text-foreground">
          Logos <span className="font-normal text-muted-foreground">({items.length})</span>
        </span>
        {items.length > 0 && (
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() =>
              updateElement<UiElement>(projectId, ownerId, (cur) => duplicateWidget(cur, items[items.length - 1].id).owner)
            }
          >
            <Plus className="size-3" /> Add logo
          </Button>
        )}
      </div>

      <div className="grid gap-2">
        {items.map((item) => (
          <LogoItemRow
            key={item.id}
            projectId={projectId}
            ownerId={ownerId}
            item={item}
            canRemove={items.length > 1}
            onRemove={() => updateElement<UiElement>(projectId, ownerId, (cur) => removeWidget(cur, item.id))}
          />
        ))}
      </div>
    </div>
  );
}
