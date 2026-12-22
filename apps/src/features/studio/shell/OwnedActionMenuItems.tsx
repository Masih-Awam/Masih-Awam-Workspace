import { MousePointerClick } from "lucide-react";
import { ContextMenuItem } from "@/components/ui/context-menu";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useAddOwnedAction } from "./use-add-owned-action";

/** The same "Add Screen Action" in the + menu of a screen or block, and in its right-click menu. */
export function AddOwnedActionDropdownItem({ project, owner }: { project: Project; owner: UiElement }) {
  const add = useAddOwnedAction(project, owner);
  return (
    <DropdownMenuItem onSelect={add}>
      <MousePointerClick className="size-4 text-muted-foreground" /> Add {owner.kind === "screen" ? "Screen" : "Block"} Action
    </DropdownMenuItem>
  );
}

export function AddOwnedActionMenuItem({ project, owner }: { project: Project; owner: UiElement }) {
  const add = useAddOwnedAction(project, owner);
  return (
    <ContextMenuItem onSelect={add}>
      <MousePointerClick className="size-4 text-muted-foreground" /> Add {owner.kind === "screen" ? "Screen" : "Block"} Action
    </ContextMenuItem>
  );
}
