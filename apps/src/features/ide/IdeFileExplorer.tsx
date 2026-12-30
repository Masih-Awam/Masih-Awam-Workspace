import { useMemo, useRef, useState } from "react";
import { ChevronDown, ChevronRight, FileCode2, FilePlus2, Folder, FolderOpen, Pencil, Trash2 } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { buildFileTree, formatBytes, type IdeFileEntry, type IdeTreeNode } from "@/features/ide/domain/ide";
import { cn } from "@/lib/utils";

interface IdeFileExplorerProps {
  entries: IdeFileEntry[];
  loading?: boolean;
  activePath: string | null;
  readOnly: boolean;
  onSelectFile: (path: string) => void;
  onCreateFile: (path: string) => Promise<{ ok: boolean; message?: string }>;
  onRenameFile: (oldPath: string, newPath: string) => Promise<{ ok: boolean; message?: string }>;
  onDeleteFile: (path: string) => Promise<{ ok: boolean; message?: string }>;
}

export function IdeFileExplorer({
  entries,
  loading = false,
  activePath,
  readOnly,
  onSelectFile,
  onCreateFile,
  onRenameFile,
  onDeleteFile,
}: IdeFileExplorerProps) {
  const [filter, setFilter] = useState("");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [createOpen, setCreateOpen] = useState(false);
  const [newPath, setNewPath] = useState("");
  const [highlightIdx, setHighlightIdx] = useState(0);
  const createInputRef = useRef<HTMLInputElement>(null);
  const [renamingPath, setRenamingPath] = useState<string | null>(null);
  const [renameTarget, setRenameTarget] = useState("");
  const [deletingPath, setDeletingPath] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const filteredEntries = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return entries;
    return entries.filter((e) => e.path.toLowerCase().includes(q));
  }, [entries, filter]);

  const tree = useMemo(() => buildFileTree(filteredEntries), [filteredEntries]);

  const existingFolders = useMemo(() => {
    const dirs = new Set<string>();
    for (const e of entries) {
      const parts = e.path.split("/");
      for (let i = 1; i < parts.length; i++) {
        dirs.add(parts.slice(0, i).join("/"));
      }
    }
    return Array.from(dirs).sort((a, b) => a.localeCompare(b));
  }, [entries]);

  const folderSuggestions = useMemo(() => {
    const q = newPath.trim().toLowerCase().replace(/^\/+/, "");
    if (!q) return existingFolders.slice(0, 8);
    if (q.endsWith("/")) {
      const prefix = q.slice(0, -1);
      return existingFolders
        .filter((d) => d.toLowerCase().startsWith(`${prefix}/`) && !d.slice(prefix.length + 1).includes("/"))
        .slice(0, 8);
    }
    const prefixMatches = existingFolders.filter((d) => d.toLowerCase().startsWith(q) && `${d.toLowerCase()}/` !== q);
    const subMatches = existingFolders.filter((d) => !d.toLowerCase().startsWith(q) && d.toLowerCase().includes(q));
    return [...prefixMatches, ...subMatches].slice(0, 8);
  }, [existingFolders, newPath]);

  const newParentDir = useMemo(() => {
    const trimmed = newPath.trim().replace(/^\/+/, "");
    const idx = trimmed.lastIndexOf("/");
    if (idx <= 0) return null;
    const dir = trimmed.slice(0, idx);
    return existingFolders.includes(dir) ? null : dir;
  }, [existingFolders, newPath]);

  const pickFolderSuggestion = (dir: string) => {
    setNewPath(`${dir}/`);
    setHighlightIdx(0);
    setTimeout(() => createInputRef.current?.focus(), 0);
  };

  const toggleDir = (dirPath: string) => {
    setExpanded((prev) => ({ ...prev, [dirPath]: !(prev[dirPath] ?? true) }));
  };

  const submitCreate = async () => {
    if (!newPath.trim() || busy) return;
    setBusy(true);
    setActionError(null);
    const res = await onCreateFile(newPath.trim());
    setBusy(false);
    if (!res.ok) {
      setActionError(res.message ?? "Failed to create file.");
      return;
    }
    setCreateOpen(false);
    setNewPath("");
  };

  const submitRename = async () => {
    if (!renamingPath || !renameTarget.trim() || busy) return;
    setBusy(true);
    setActionError(null);
    const res = await onRenameFile(renamingPath, renameTarget.trim());
    setBusy(false);
    if (!res.ok) {
      setActionError(res.message ?? "Failed to rename file.");
      return;
    }
    setRenamingPath(null);
  };

  const confirmDelete = async () => {
    if (!deletingPath || busy) return;
    setBusy(true);
    setActionError(null);
    const res = await onDeleteFile(deletingPath);
    setBusy(false);
    if (!res.ok) {
      setActionError(res.message ?? "Failed to delete file.");
      return;
    }
    setDeletingPath(null);
  };

  const renderNode = (node: IdeTreeNode, depth: number) => {
    if (node.isDir) {
      const isOpen = filter.trim() ? true : (expanded[node.path] ?? true);
      return (
        <div key={node.path}>
          <div className="group flex items-center rounded pr-1 hover:bg-accent/60">
            <button
              type="button"
              onClick={() => toggleDir(node.path)}
              style={{ paddingLeft: `${depth * 12 + 8}px` }}
              className="flex min-w-0 flex-1 items-center gap-1.5 py-1 pr-1 text-left text-xs text-muted-foreground group-hover:text-foreground"
            >
              {isOpen ? <ChevronDown className="size-3.5 shrink-0" /> : <ChevronRight className="size-3.5 shrink-0" />}
              {isOpen ? <FolderOpen className="size-3.5 shrink-0 text-amber-500" /> : <Folder className="size-3.5 shrink-0 text-amber-500" />}
              <span className="truncate font-medium">{node.name}</span>
            </button>
            {!readOnly && (
              <button
                type="button"
                aria-label={`New file in ${node.path}`}
                title={`New file in ${node.path}/`}
                onClick={() => {
                  setActionError(null);
                  setNewPath(`${node.path}/`);
                  setHighlightIdx(0);
                  setCreateOpen(true);
                }}
                className="hidden rounded p-0.5 text-muted-foreground hover:bg-background hover:text-foreground group-hover:block group-focus-within:block"
              >
                <FilePlus2 className="size-3" />
              </button>
            )}
          </div>
          {isOpen && node.children?.map((child) => renderNode(child, depth + 1))}
        </div>
      );
    }

    const selected = activePath === node.path;
    return (
      <div
        key={node.path}
        className={cn(
          "group flex items-center gap-1 rounded pr-1 text-xs",
          selected ? "bg-accent text-foreground font-medium" : "text-muted-foreground hover:bg-accent/50 hover:text-foreground",
        )}
      >
        <button
          type="button"
          onClick={() => onSelectFile(node.path)}
          style={{ paddingLeft: `${depth * 12 + 20}px` }}
          className="flex min-w-0 flex-1 items-center gap-1.5 py-1 text-left"
          title={`${node.path} (${formatBytes(node.size ?? 0)})`}
        >
          <FileCode2 className="size-3.5 shrink-0 opacity-75" />
          <span className="truncate">{node.name}</span>
        </button>
        {!readOnly && (
          <div className="hidden shrink-0 items-center gap-0.5 group-hover:flex group-focus-within:flex">
            <button
              type="button"
              aria-label={`Rename ${node.path}`}
              onClick={() => {
                setActionError(null);
                setRenamingPath(node.path);
                setRenameTarget(node.path);
              }}
              className="rounded p-0.5 hover:bg-background"
            >
              <Pencil className="size-3" />
            </button>
            <button
              type="button"
              aria-label={`Delete ${node.path}`}
              onClick={() => {
                setActionError(null);
                setDeletingPath(node.path);
              }}
              className="rounded p-0.5 text-destructive hover:bg-destructive/10"
            >
              <Trash2 className="size-3" />
            </button>
          </div>
        )}
      </div>
    );
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-1.5 border-b border-border p-2">
        <Input
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter files..."
          aria-label="Filter files"
          className="h-7 text-xs"
        />
        {!readOnly && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="New file"
            title="New file"
            onClick={() => {
              setActionError(null);
              setNewPath("");
              setCreateOpen(true);
            }}
          >
            <FilePlus2 className="size-4" />
          </Button>
        )}
      </div>
      <div className="flex-1 overflow-y-auto p-1.5">
        {loading && entries.length === 0 ? (
          <PanelListSkeleton rows={6} label="Loading project files..." />
        ) : tree.length === 0 ? (
          <p className="px-2 py-4 text-center text-xs text-muted-foreground">
            {entries.length === 0 ? "No files in this view." : "No matching files."}
          </p>
        ) : (
          tree.map((node) => renderNode(node, 0))
        )}
      </div>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create File</DialogTitle>
            <DialogDescription>
              Type a path (e.g., <span className="font-mono">src/main.ts</span>). New folders are created automatically.
            </DialogDescription>
          </DialogHeader>
          <div className="relative">
            <Input
              ref={createInputRef}
              value={newPath}
              onChange={(e) => {
                setNewPath(e.target.value);
                setHighlightIdx(0);
              }}
              placeholder="src/index.ts"
              autoFocus
              onKeyDown={(e) => {
                if (folderSuggestions.length > 0) {
                  if (e.key === "ArrowDown") {
                    e.preventDefault();
                    setHighlightIdx((i) => (i + 1) % folderSuggestions.length);
                    return;
                  }
                  if (e.key === "ArrowUp") {
                    e.preventDefault();
                    setHighlightIdx((i) => (i - 1 + folderSuggestions.length) % folderSuggestions.length);
                    return;
                  }
                  if (e.key === "Tab") {
                    e.preventDefault();
                    pickFolderSuggestion(folderSuggestions[highlightIdx] ?? folderSuggestions[0]);
                    return;
                  }
                }
                if (e.key === "Enter") {
                  void submitCreate();
                }
              }}
            />
            {folderSuggestions.length > 0 && (
              <div
                role="listbox"
                aria-label="Folder suggestions"
                className="mt-1.5 max-h-40 overflow-y-auto rounded-md border border-border bg-popover p-1 shadow-sm"
              >
                {folderSuggestions.map((dir, idx) => (
                  <button
                    key={dir}
                    type="button"
                    role="option"
                    aria-selected={idx === highlightIdx}
                    onMouseDown={(e) => {
                      e.preventDefault();
                      pickFolderSuggestion(dir);
                    }}
                    className={cn(
                      "flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-xs",
                      idx === highlightIdx ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-1.5 truncate font-mono">
                      <Folder className="size-3.5 shrink-0 text-amber-500" />
                      <span className="truncate">{dir}/</span>
                    </span>
                    <span className="shrink-0 rounded border border-border px-1 text-[10px] text-muted-foreground">Tab</span>
                  </button>
                ))}
              </div>
            )}
            {newParentDir && (
              <p className="mt-1.5 flex items-center gap-1 text-[11px] text-muted-foreground">
                <Folder className="size-3 text-amber-500" />
                New folder: <span className="font-mono text-foreground">{newParentDir}/</span>
              </p>
            )}
          </div>
          {actionError && <p className="text-xs text-destructive">{actionError}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button disabled={busy || !newPath.trim()} onClick={() => void submitCreate()}>
              Create
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(renamingPath)} onOpenChange={(open) => !open && setRenamingPath(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Rename File</DialogTitle>
            <DialogDescription>Move or rename {renamingPath}.</DialogDescription>
          </DialogHeader>
          <Input
            value={renameTarget}
            onChange={(e) => setRenameTarget(e.target.value)}
            autoFocus
            onKeyDown={(e) => e.key === "Enter" && void submitRename()}
          />
          {actionError && <p className="text-xs text-destructive">{actionError}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setRenamingPath(null)}>Cancel</Button>
            <Button disabled={busy || !renameTarget.trim()} onClick={() => void submitRename()}>
              Rename
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={Boolean(deletingPath)} onOpenChange={(open) => !open && setDeletingPath(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete File</DialogTitle>
            <DialogDescription>
              Are you sure you want to delete <span className="font-mono text-foreground">{deletingPath}</span>? This creates a new source revision and can be reverted later.
            </DialogDescription>
          </DialogHeader>
          {actionError && <p className="text-xs text-destructive">{actionError}</p>}
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeletingPath(null)}>Cancel</Button>
            <Button variant="destructive" disabled={busy} onClick={() => void confirmDelete()}>
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
