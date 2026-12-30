import type { ClientActionElement, UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";

/** Adds a Screen Action or Block Action: a Client Action that belongs to the screen or block and can see what it keeps. */
export function useAddOwnedAction(project: Project, owner: UiElement) {
  const addElement = useProjectsStore((state) => state.addElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const openElement = useStudioStore((state) => state.openElement);
  return () => {
    const created = addElement(project.id, "clientAction");
    if (!created) return;
    updateElement<ClientActionElement>(project.id, created.id, (current) => ({ ...current, ownerId: owner.id }));
    openElement(created.id);
  };
}
