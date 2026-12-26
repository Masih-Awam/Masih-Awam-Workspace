import { useMemo, useState } from "react";
import { Check, ChevronsUpDown, Globe, Lock, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import type { GitHubRepository } from "@/domain/github";
import { cn } from "@/lib/utils";

interface GitHubRepoComboboxProps {
  repos: GitHubRepository[];
  value: string;
  onChange: (fullName: string) => void;
  onSearchChange?: (query: string) => void;
  loading?: boolean;
  placeholder?: string;
}

export function GitHubRepoCombobox({
  repos,
  value,
  onChange,
  onSearchChange,
  loading = false,
  placeholder = "Select repository...",
}: GitHubRepoComboboxProps) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");

  const selected = useMemo(() => repos.find((r) => r.fullName === value) ?? null, [repos, value]);
  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return repos;
    return repos.filter((r) => r.fullName.toLowerCase().includes(q));
  }, [repos, search]);

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) {
          setSearch("");
          onSearchChange?.("");
        }
      }}
    >
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="outline"
          role="combobox"
          aria-expanded={open}
          disabled={loading || (repos.length === 0 && !search)}
          className="h-8 w-full justify-between px-2.5 text-xs font-normal"
        >
          <span className="flex min-w-0 items-center gap-2 truncate">
            {loading ? (
              <span className="text-muted-foreground">Loading repositories...</span>
            ) : selected ? (
              <>
                {selected.private ? (
                  <Lock className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                ) : (
                  <Globe className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                )}
                <span className="truncate">{selected.fullName}</span>
              </>
            ) : (
              <span className="text-muted-foreground">
                {repos.length === 0 ? "No accessible repositories" : placeholder}
              </span>
            )}
          </span>
          <ChevronsUpDown className="size-3.5 shrink-0 opacity-50" aria-hidden="true" />
        </Button>
      </PopoverTrigger>

      <PopoverContent align="start" className="w-[var(--radix-popover-trigger-width)] p-0">
        <div className="flex items-center gap-2 border-b border-border px-2.5 py-2">
          <Search className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          <input
            type="text"
            value={search}
            onChange={(e) => {
              const next = e.target.value;
              setSearch(next);
              onSearchChange?.(next);
            }}
            placeholder="Search repositories..."
            autoFocus
            className="w-full bg-transparent text-xs text-foreground outline-none placeholder:text-muted-foreground"
          />
        </div>

        <div className="max-h-56 overflow-y-auto p-1">
          {filtered.length === 0 ? (
            <p className="px-2 py-4 text-center text-xs text-muted-foreground">No repositories found.</p>
          ) : (
            filtered.map((repo) => {
              const isSelected = repo.fullName === value;
              return (
                <button
                  key={repo.id}
                  type="button"
                  onClick={() => {
                    onChange(repo.fullName);
                    setOpen(false);
                  }}
                  className={cn(
                    "flex w-full items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent hover:text-accent-foreground",
                    isSelected && "bg-accent/70 font-medium",
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2 truncate">
                    {repo.private ? (
                      <Lock className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                    ) : (
                      <Globe className="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                    )}
                    <span className="truncate">{repo.fullName}</span>
                  </span>
                  <span className="flex shrink-0 items-center gap-1.5">
                    <span className="text-[10px] text-muted-foreground">
                      {repo.private ? "Private" : "Public"}
                    </span>
                    <Check className={cn("size-3.5", isSelected ? "opacity-100" : "opacity-0")} aria-hidden="true" />
                  </span>
                </button>
              );
            })
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
