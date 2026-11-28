import { useRef, useState } from "react";
import { Upload, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import {
  SECRET_SLOTS,
  SLOT_LABELS,
  acceptedExtensions,
  validateCertFileMeta,
  type CertFile,
  type SslSlot,
} from "@/domain/database-ssl";

interface Props {
  slot: SslSlot;
  required: boolean;
  file: CertFile | undefined;
  error: string | undefined;
  onChange: (file: CertFile | undefined) => void;
}

export function CertInput({ slot, required, file, error, onChange }: Props) {
  const input = useRef<HTMLInputElement>(null);
  const [pasting, setPasting] = useState(false);
  const [fileError, setFileError] = useState<string | null>(null);
  const label = SLOT_LABELS[slot];
  const secret = SECRET_SLOTS.includes(slot);
  const canPaste = slot !== "wallet";

  const pick = (chosen: File | undefined) => {
    if (!chosen) return;
    const problem = validateCertFileMeta(slot, chosen.name, chosen.size);
    setFileError(problem);
    if (problem) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") onChange({ name: chosen.name, content: reader.result });
    };
    if (slot === "wallet") reader.readAsDataURL(chosen);
    else reader.readAsText(chosen);
    setPasting(false);
  };

  const shown = fileError ?? error;
  return (
    <div className="grid gap-1.5">
      <Label>
        {label}
        <span className="font-normal text-muted-foreground">{required ? " (required)" : " (optional)"}</span>
      </Label>

      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" size="sm" onClick={() => input.current?.click()}>
          <Upload className="size-4" /> Upload file
        </Button>
        {canPaste && (
          <Button type="button" variant="ghost" size="sm" onClick={() => setPasting(!pasting)}>
            {pasting ? "Hide text box" : "Paste PEM text"}
          </Button>
        )}
        {file && (
          <>
            <span className="truncate text-xs">
              {file.name}
              {file.content === "" && (
                <span className="text-muted-foreground"> (not saved, select it again to test)</span>
              )}
            </span>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="size-6"
              aria-label={`Remove ${label.toLowerCase()}`}
              onClick={() => {
                onChange(undefined);
                setFileError(null);
              }}
            >
              <X className="size-3" />
            </Button>
          </>
        )}
        <input
          ref={input}
          type="file"
          className="hidden"
          aria-label={`${label} file`}
          accept={acceptedExtensions(slot).join(",")}
          onChange={(e) => {
            pick(e.target.files?.[0]);
            e.target.value = "";
          }}
        />
      </div>

      {pasting && canPaste && (
        <Textarea
          aria-label={`${label} PEM text`}
          className="h-28 font-mono text-xs"
          placeholder="-----BEGIN ...-----"
          value={file?.content ?? ""}
          onChange={(e) =>
            onChange(e.target.value === "" ? undefined : { name: "Pasted text", content: e.target.value })
          }
        />
      )}

      {shown && (
        <p role="alert" className="text-xs text-destructive">
          {shown}
        </p>
      )}
      {secret && (
        <p className="text-xs text-muted-foreground">
          Used for testing only. It is not saved with the project.
        </p>
      )}
    </div>
  );
}
