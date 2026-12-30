import { useMemo, useState } from "react";
import { FileCode2, Search } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type { IdeFileEntry } from "@/features/ide/domain/ide";
import { cn } from "@/lib/utils";

interface QuickOpenDialogProps {
  open: boolean;
  files: IdeFileEntry[];
  onOpenChange: (open: boolean) => void;
  onSelect: (path: string) => void;
}

export function QuickOpenDialog({ open, files, onOpenChange, onSelect }: QuickOpenDialogProps) {
  const [query, setQuery] = useState("");
  const [cursor, setCursor] = useState(0);

  const matches = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = q ? files.filter((f) => f.path.toLowerCase().includes(q)) : files;
    return list.slice(0, 40);
  }, [files, query]);

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setQuery("");
      setCursor(0);
    }
    onOpenChange(next);
  };

  const selectIndex = (idx: number) => {
    const target = matches[idx];
    if (!target) return;
    onSelect(target.path);
    handleOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="p-0 sm:max-w-lg">
        <DialogHeader className="sr-only">
          <DialogTitle>Quick Open File</DialogTitle>
          <DialogDescription>Type a file path to open it in the editor.</DialogDescription>
        </DialogHeader>
        <div className="flex items-center border-b border-border px-3 py-2">
          <Search className="mr-2 size-4 text-muted-foreground" />
          <Input
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setCursor(0);
            }}
            onKeyDown={(e) => {
              if (e.key === "ArrowDown") {
                e.preventDefault();
                setCursor((c) => Math.min(c + 1, Math.max(0, matches.length - 1)));
              } else if (e.key === "ArrowUp") {
                e.preventDefault();
                setCursor((c) => Math.max(0, c - 1));
              } else if (e.key === "Enter") {
                e.preventDefault();
                selectIndex(cursor);
              }
            }}
            placeholder="Quick open file by path..."
            aria-label="Quick open file"
            className="border-0 px-0 shadow-none focus-visible:ring-0"
            autoFocus
          />
        </div>
        <div className="max-h-72 overflow-y-auto p-1.5">
          {matches.length === 0 ? (
            <p className="py-6 text-center text-xs text-muted-foreground">No matching files.</p>
          ) : (
            matches.map((f, idx) => (
              <button
                key={f.path}
                type="button"
                onClick={() => selectIndex(idx)}
                className={cn(
                  "flex w-full items-center gap-2 rounded px-2.5 py-1.5 text-left text-xs",
                  idx === cursor ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/50",
                )}
              >
                <FileCode2 className="size-3.5 shrink-0" />
                <span className="truncate font-mono">{f.path}</span>
              </button>
            ))
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
