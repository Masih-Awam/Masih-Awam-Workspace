import { useRef, useState } from "react";
import { ImagePlus, Loader2, Trash2, Upload } from "lucide-react";
import { uploadProjectAsset, type UploadedAssetMeta } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { IMAGE_ACCEPT, MAX_PHOTO_BYTES, isSupportedImageFile } from "./photo-upload";

/** Drag-and-drop photo uploader with live thumbnail preview and change/remove controls. */
export function PhotoUploadField({
  projectId,
  previewUrl,
  label = "Photo",
  hint,
  imageFit = "cover",
  onUploaded,
  onRemove,
}: {
  projectId: string;
  previewUrl: string;
  label?: string;
  hint?: string;
  imageFit?: "cover" | "contain";
  onUploaded: (asset: UploadedAssetMeta) => void;
  onRemove?: () => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleFile = async (file: File | undefined) => {
    if (!file) return;
    if (!isSupportedImageFile(file)) {
      setError("Please choose a photo (PNG, JPG, WebP, GIF, SVG, or AVIF).");
      return;
    }
    if (file.size > MAX_PHOTO_BYTES) {
      setError("Photo exceeds the 15 MB upload limit.");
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
    onUploaded(res.asset);
  };

  return (
    <div className="grid gap-2 border-b border-border/70 px-4 py-3.5 text-xs">
      <div className="flex items-center justify-between">
        <span className="text-[11px] font-medium text-muted-foreground">{label}</span>
        {uploading && (
          <span className="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
            <Loader2 className="size-3 animate-spin" aria-hidden="true" />
            Uploading...
          </span>
        )}
      </div>

      <input
        ref={inputRef}
        type="file"
        aria-label={label}
        disabled={uploading}
        accept={IMAGE_ACCEPT}
        className="hidden"
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          void handleFile(file);
        }}
      />

      <div
        onDragOver={(event) => {
          event.preventDefault();
          if (!uploading) setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(event) => {
          event.preventDefault();
          setDragging(false);
          if (!uploading) void handleFile(event.dataTransfer.files?.[0]);
        }}
        className={cn(
          "rounded-lg border transition-colors",
          dragging ? "border-primary bg-primary/5" : previewUrl ? "border-border bg-muted/20 p-2" : "border-dashed border-border bg-muted/20",
        )}
      >
        {previewUrl ? (
          <div className="grid gap-2">
            <div className="h-28 w-full overflow-hidden rounded-md border border-border bg-background">
              <img
                src={previewUrl}
                alt={label}
                className={imageFit === "contain" ? "size-full object-contain p-2" : "size-full object-cover"}
              />
            </div>
            <div className="flex items-center gap-1.5">
              <Button
                type="button"
                variant="outline"
                size="xs"
                className="flex-1"
                disabled={uploading}
                onClick={() => inputRef.current?.click()}
              >
                <Upload className="size-3.5" aria-hidden="true" />
                Change Photo
              </Button>
              {onRemove && (
                <Button
                  type="button"
                  variant="ghost"
                  size="xs"
                  disabled={uploading}
                  aria-label="Remove photo"
                  onClick={onRemove}
                >
                  <Trash2 className="size-3.5 text-destructive" aria-hidden="true" />
                </Button>
              )}
            </div>
          </div>
        ) : (
          <button
            type="button"
            disabled={uploading}
            onClick={() => inputRef.current?.click()}
            className="flex w-full cursor-pointer flex-col items-center justify-center gap-1.5 px-4 py-4 text-center transition-colors hover:bg-muted/40 disabled:pointer-events-none"
          >
            <div className="flex size-8 items-center justify-center rounded-full border border-border bg-background text-muted-foreground shadow-xs">
              <ImagePlus className="size-4" aria-hidden="true" />
            </div>
            <span className="text-xs font-medium leading-snug text-foreground">
              {dragging ? "Drop photo here" : "Drop a photo here or click to upload"}
            </span>
            <span className="text-[11px] leading-relaxed text-muted-foreground">PNG, JPG, WebP, GIF, SVG, AVIF · Max 15 MB</span>
          </button>
        )}
      </div>

      {hint && <p className="text-[11px] leading-relaxed text-muted-foreground">{hint}</p>}

      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}
