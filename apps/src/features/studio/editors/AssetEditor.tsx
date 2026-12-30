import { useRef, useState } from "react";
import { Box, FileText, Film, Globe, Image as ImageIcon, Type, Upload } from "lucide-react";
import { assetPreviewUrl, deleteProjectAsset, uploadProjectAsset } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { AssetElement, AssetKind } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";
import { IMAGE_ACCEPT, isSupportedImageFile } from "../shell/photo-upload";
import { EditableTitle } from "./EditableTitle";

function formatBytes(bytes: number | undefined): string {
  if (!bytes || bytes <= 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function inferAssetKind(mimeType: string, fallback: AssetKind): AssetKind {
  const m = mimeType.toLowerCase();
  if (m.startsWith("image/")) return "image";
  if (m.startsWith("font/") || m.includes("font")) return "font";
  if (m.startsWith("video/")) return "video";
  if (m.startsWith("model/")) return "model";
  return fallback;
}

/** What the file picker offers and what the hint says, for each kind of asset. */
const ACCEPT: Partial<Record<AssetKind, string>> = {
  font: ".woff2,.woff,.ttf,.otf,font/woff2,font/woff,font/ttf,font/otf",
  video: ".mp4,.webm,video/mp4,video/webm",
  model: ".glb,.gltf,model/gltf-binary,model/gltf+json",
};
const HINT: Partial<Record<AssetKind, string>> = {
  image: "PNG, JPG, WebP, GIF, SVG, AVIF · Max 15 MB",
  video: "MP4 or WebM · Max 50 MB",
  model: "GLB or glTF · Max 50 MB",
};

export function AssetEditor({ project, element }: { project: Project; element: AssetElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState<number | null>(null);
  const [dragging, setDragging] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sourceMode, setSourceMode] = useState<"file" | "url">(
    element.url && !element.storageKey && !element.dataUrl ? "url" : "file",
  );

  const update = (change: (current: AssetElement) => AssetElement) =>
    updateElement<AssetElement>(project.id, element.id, change);

  const previewUrl = assetPreviewUrl(project.id, element);
  const hasFile = Boolean(element.storageKey || element.dataUrl);

  const handleFileChange = async (file: File | undefined) => {
    if (!file) return;
    if (element.assetKind === "image" && !isSupportedImageFile(file)) {
      setError("Please choose a photo (PNG, JPG, WebP, GIF, SVG, or AVIF).");
      return;
    }
    setUploading(true);
    setError(null);
    const oldKey = element.storageKey;
    const res = await uploadProjectAsset(project.id, file, file.name, { onProgress: setProgress });
    setUploading(false);
    setProgress(null);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    if (oldKey && oldKey !== res.asset.storageKey) {
      void deleteProjectAsset(project.id, oldKey);
    }
    update((current) => ({
      ...current,
      assetKind: inferAssetKind(res.asset.mimeType, current.assetKind),
      fileName: res.asset.fileName,
      mimeType: res.asset.mimeType,
      storageKey: res.asset.storageKey,
      size: res.asset.size,
      dataUrl: undefined,
      url: undefined,
    }));
  };

  return (
    <div className="relative h-full overflow-y-auto">
      <div className="mx-auto grid max-w-3xl gap-8 px-6 py-8">
        <header className="grid gap-2">
          <EditableTitle
            projectId={project.id}
            elementId={element.id}
            name={element.name}
            className="text-3xl font-bold tracking-tight"
          />
          <p className="text-sm text-muted-foreground">
            Bundle images, fonts, videos, 3D models, or files into your app&apos;s <code className="font-mono">public/assets/</code> directory or reference an external URL.
          </p>
        </header>

        <section className="divide-y rounded-lg border">
          <div className="grid grid-cols-[10rem_minmax(0,1fr)] items-center gap-4 px-4 py-3">
            <Label htmlFor="asset-kind">Kind</Label>
            <Select
              value={element.assetKind}
              onValueChange={(value) => update((current) => ({ ...current, assetKind: value as AssetKind }))}
            >
              <SelectTrigger id="asset-kind" size="sm" className="w-48">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="image">Image</SelectItem>
                <SelectItem value="font">Font</SelectItem>
                <SelectItem value="video">Video</SelectItem>
                <SelectItem value="model">3D model</SelectItem>
                <SelectItem value="file">File</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div className="grid grid-cols-[10rem_minmax(0,1fr)] items-center gap-4 px-4 py-3">
            <Label>Source</Label>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant={sourceMode === "file" ? "default" : "outline"}
                onClick={() => setSourceMode("file")}
              >
                <Upload className="size-3.5" /> Uploaded File
              </Button>
              <Button
                type="button"
                size="sm"
                variant={sourceMode === "url" ? "default" : "outline"}
                onClick={() => setSourceMode("url")}
              >
                <Globe className="size-3.5" /> External URL
              </Button>
            </div>
          </div>

          {sourceMode === "file" ? (
            <div className="grid grid-cols-[10rem_minmax(0,1fr)] items-start gap-4 px-4 py-3">
              <Label>File</Label>
              <div className="grid gap-2">
                <input
                  ref={fileInputRef}
                  type="file"
                  aria-label="Upload asset file"
                  className="hidden"
                  accept={element.assetKind === "image" ? IMAGE_ACCEPT : (ACCEPT[element.assetKind] ?? "*/*")}
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = "";
                    void handleFileChange(file);
                  }}
                />
                <div
                  onDragOver={(event) => {
                    if (element.assetKind !== "image") return;
                    event.preventDefault();
                    if (!uploading) setDragging(true);
                  }}
                  onDragLeave={() => setDragging(false)}
                  onDrop={(event) => {
                    if (element.assetKind !== "image") return;
                    event.preventDefault();
                    setDragging(false);
                    if (!uploading) void handleFileChange(event.dataTransfer.files?.[0]);
                  }}
                  className={
                    element.assetKind === "image"
                      ? `flex flex-wrap items-center gap-2 rounded-lg border border-dashed p-3 transition-colors ${
                          dragging ? "border-primary bg-primary/5" : "border-border bg-muted/20"
                        }`
                      : "flex flex-wrap items-center gap-2"
                  }
                >
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={uploading}
                    onClick={() => fileInputRef.current?.click()}
                  >
                    <Upload className="size-3.5" />
                    {uploading ? (progress !== null && progress > 0 ? `Uploading ${Math.round(progress * 100)}%` : "Uploading...") : hasFile ? "Replace Photo" : element.assetKind === "image" ? "Choose or Drop Photo" : "Choose File"}
                  </Button>
                  {!hasFile && HINT[element.assetKind] && <span className="text-xs text-muted-foreground">{HINT[element.assetKind]}</span>}
                  {hasFile && (
                    <span className="text-xs text-muted-foreground">
                      <span className="font-mono text-foreground">{element.fileName || "asset"}</span>
                      {element.mimeType ? ` · ${element.mimeType}` : ""}
                      {element.size ? ` · ${formatBytes(element.size)}` : ""}
                    </span>
                  )}
                </div>
                {error && (
                  <p role="alert" className="text-xs text-destructive">
                    {error}
                  </p>
                )}
              </div>
            </div>
          ) : (
            <div className="grid grid-cols-[10rem_minmax(0,1fr)] items-center gap-4 px-4 py-3">
              <Label htmlFor="asset-url">URL</Label>
              <Input
                id="asset-url"
                placeholder="https://example.com/image.png"
                className="h-8 font-mono text-xs"
                value={element.url ?? ""}
                onChange={(event) => {
                  const nextUrl = event.target.value;
                  const oldKey = element.storageKey;
                  if (oldKey) void deleteProjectAsset(project.id, oldKey);
                  update((current) => ({
                    ...current,
                    url: nextUrl,
                    storageKey: undefined,
                    dataUrl: undefined,
                    size: undefined,
                  }));
                }}
              />
            </div>
          )}
        </section>

        <section className="grid gap-3">
          <h2 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide">Preview</h2>
          <div className="flex min-h-48 items-center justify-center rounded-lg border bg-muted/30 p-6">
            {!previewUrl ? (
              <div className="grid justify-items-center gap-2 text-center text-sm text-muted-foreground">
                {element.assetKind === "image" ? (
                  <ImageIcon className="size-8 opacity-50" />
                ) : element.assetKind === "font" ? (
                  <Type className="size-8 opacity-50" />
                ) : element.assetKind === "video" ? (
                  <Film className="size-8 opacity-50" />
                ) : element.assetKind === "model" ? (
                  <Box className="size-8 opacity-50" />
                ) : (
                  <FileText className="size-8 opacity-50" />
                )}
                <span>Upload a file or enter an external URL to preview this asset.</span>
              </div>
            ) : element.assetKind === "image" ? (
              <img
                src={previewUrl}
                alt={element.name}
                loading="lazy"
                decoding="async"
                className="max-h-72 max-w-full rounded border bg-background object-contain shadow-xs"
              />
            ) : element.assetKind === "video" ? (
              <video src={previewUrl} controls muted playsInline preload="metadata" className="max-h-72 max-w-full rounded border bg-background shadow-xs" />
            ) : element.assetKind === "model" ? (
              <div className="grid justify-items-center gap-1 text-center">
                <Box className="size-8 text-muted-foreground" />
                <p className="text-sm font-medium">{element.fileName || element.name}</p>
                <p className="font-mono text-xs text-muted-foreground">{element.mimeType || "3D model"}</p>
              </div>
            ) : element.assetKind === "font" ? (
              <div className="grid gap-2 text-center">
                <p className="text-lg font-medium">{element.fileName || element.name}</p>
                <p className="font-mono text-xs text-muted-foreground">{previewUrl}</p>
              </div>
            ) : (
              <div className="grid justify-items-center gap-1 text-center">
                <FileText className="size-8 text-muted-foreground" />
                <p className="text-sm font-medium">{element.fileName || element.name}</p>
                <p className="font-mono text-xs text-muted-foreground">{element.mimeType || "file"}</p>
              </div>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
