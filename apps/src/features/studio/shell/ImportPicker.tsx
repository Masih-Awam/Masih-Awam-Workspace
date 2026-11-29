import { useState } from "react";
import { Search } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { diffKeys } from "@/domain/sharing";
import { cn } from "@/lib/utils";

/** Items shown per page of the list, so a source with thousands stays fast. */
const PAGE = 100;

export interface PickerItem {
  /** What identifies it across projects. */
  key: string;
  name: string;
  /** A word beside the name, such as "Static" or "3 operations". */
  note?: string;
}

/** A project, and what it offers to import. */
export interface PickerGroup {
  id: string;
  name: string;
  items: PickerItem[];
}

interface Props {
  title: string;
  description: string;
  /** What the projects are called in the list and the search ("Databases"), and what they hold ("Tables"). */
  groupsLabel: string;
  itemsLabel: string;
  /** Said when no project has anything to offer yet. */
  emptyMessage: string;
  /** Said above what is still used here, when a save would drop it. */
  blockedMessage: string;
  groups: PickerGroup[];
  /** The keys imported now. */
  current: readonly string[];
  /** Applies the change. Gives back where what was to be dropped is still used, or nothing when it went through. */
  onSave: (change: { add: string[]; remove: string[] }) => string[];
  onClose: () => void;
}

/**
 * Pick what this project uses of other projects: the projects on the left, what each offers on the right, with search,
 * Select all and Clear. Nothing changes until Save, and Cancel throws the choices away.
 */
export function ImportPicker({ title, description, groupsLabel, itemsLabel, emptyMessage, blockedMessage, groups, current, onSave, onClose }: Props) {
  const [draft, setDraft] = useState(() => new Set(current));
  const [query, setQuery] = useState("");
  const [activeId, setActiveId] = useState<string | null>(null);
  const [limit, setLimit] = useState(PAGE);
  const [blockedBy, setBlockedBy] = useState<string[]>([]);

  const needle = query.trim().toLowerCase();
  // A project is listed when its name or anything it offers matches.
  const listed = groups
    .map((group) => {
      const nameMatches = group.name.toLowerCase().includes(needle);
      return { ...group, items: group.items.filter((item) => nameMatches || item.name.toLowerCase().includes(needle)) };
    })
    .filter((group) => group.items.length > 0);
  const active = listed.find((group) => group.id === activeId) ?? listed[0];
  const shown = active?.items.slice(0, limit) ?? [];

  const changes = diffKeys(current, draft, groups.flatMap((group) => group.items.map((item) => item.key)));
  const dirty = changes.add.length + changes.remove.length > 0;

  const setKeys = (keys: readonly string[], on: boolean) => {
    setBlockedBy([]);
    setDraft((previous) => {
      const next = new Set(previous);
      for (const key of keys) {
        if (on) next.add(key);
        else next.delete(key);
      }
      return next;
    });
  };
  const save = () => {
    const uses = onSave(changes);
    if (uses.length > 0) setBlockedBy(uses);
    else onClose();
  };
  const selectedIn = (items: readonly PickerItem[]) => items.filter((item) => draft.has(item.key)).length;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-2xl">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <div className="relative">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              aria-label={`Search ${groupsLabel.toLowerCase()} and ${itemsLabel.toLowerCase()}`}
              placeholder={`Search ${groupsLabel.toLowerCase()} and ${itemsLabel.toLowerCase()}`}
              className="pl-8"
              value={query}
              onChange={(event) => {
                setQuery(event.target.value);
                setLimit(PAGE);
              }}
            />
          </div>
          {groups.length === 0 ? (
            <p className="text-sm text-muted-foreground">{emptyMessage}</p>
          ) : listed.length === 0 ? (
            <p className="text-sm text-muted-foreground">Nothing matches your search.</p>
          ) : (
            <div className="grid h-[26rem] grid-rows-[8rem_minmax(0,1fr)] gap-3 sm:h-72 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)] sm:grid-rows-1">
              <ul aria-label={groupsLabel} className="min-h-0 overflow-y-auto rounded-md border p-1">
                {listed.map((group) => (
                  <li key={group.id}>
                    <button
                      type="button"
                      aria-current={active?.id === group.id}
                      onClick={() => {
                        setActiveId(group.id);
                        setLimit(PAGE);
                      }}
                      className={cn(
                        "flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                        active?.id === group.id && "bg-accent",
                      )}
                    >
                      <span className="min-w-0 break-words">{group.name}</span>
                      <span className="shrink-0 text-xs text-muted-foreground">
                        {selectedIn(group.items)}/{group.items.length}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              <div className="flex min-h-0 flex-col rounded-md border">
                <div className="flex items-center justify-between border-b px-2 py-1">
                  <span className="min-w-0 text-xs break-words text-muted-foreground">
                    {active?.items.length} {itemsLabel.toLowerCase().replace(/s$/, "")}
                    {active?.items.length === 1 ? "" : "s"}
                  </span>
                  <span className="flex gap-1">
                    <Button variant="ghost" size="xs" onClick={() => active && setKeys(active.items.map((item) => item.key), true)}>
                      Select all
                    </Button>
                    <Button variant="ghost" size="xs" onClick={() => active && setKeys(active.items.map((item) => item.key), false)}>
                      Clear
                    </Button>
                  </span>
                </div>
                <ul aria-label={itemsLabel} className="min-h-0 flex-1 overflow-y-auto p-1">
                  {shown.map((item) => (
                    <li key={item.key}>
                      <label className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-sm hover:bg-accent">
                        <Checkbox aria-label={`${item.name} from ${active?.name}`} checked={draft.has(item.key)} onCheckedChange={(checked) => setKeys([item.key], checked === true)} />
                        <span className="min-w-0 break-words">{item.name}</span>
                        {item.note && <span className="text-xs text-muted-foreground">{item.note}</span>}
                      </label>
                    </li>
                  ))}
                  {active && active.items.length > shown.length && (
                    <li className="p-1">
                      <Button variant="outline" size="sm" className="w-full" onClick={() => setLimit(limit + PAGE)}>
                        Show more ({active.items.length - shown.length} left)
                      </Button>
                    </li>
                  )}
                </ul>
              </div>
            </div>
          )}
          {blockedBy.length > 0 && (
            <div role="alert" className="text-sm text-destructive">
              <p>{blockedMessage}</p>
              <ul className="list-disc pl-5">
                {blockedBy.map((use) => (
                  <li key={use}>{use}</li>
                ))}
              </ul>
            </div>
          )}
        </DialogBody>
        <DialogFooter className="items-center border-t px-6 py-4 sm:justify-between">
          <span className="text-xs text-muted-foreground">
            {draft.size} selected
            {dirty && ` · ${changes.add.length} to add, ${changes.remove.length} to remove`}
          </span>
          <span className="flex gap-2">
            <Button variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button onClick={save} disabled={!dirty}>
              Save
            </Button>
          </span>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
