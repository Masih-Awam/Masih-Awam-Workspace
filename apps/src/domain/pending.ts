import type { ModelElement } from "./model";
import type { Project } from "./project";

/** Each project as it was when last saved, kept from its first unsaved edit on. Keyed by project id. */
export type PendingEdits = Record<string, Project>;

/** Remembers the saved state of a project the first time it is edited. Later edits keep that snapshot. */
export function snapshotProject(pending: PendingEdits, projects: readonly Project[], projectId: string): PendingEdits {
  if (pending[projectId]) return pending;
  const project = projects.find((p) => p.id === projectId);
  return project ? { ...pending, [projectId]: project } : pending;
}

/** Puts the given projects (all pending ones when no ids are given) back to their saved state. */
export function revertPending(
  projects: Project[],
  pending: PendingEdits,
  ids: readonly string[] = Object.keys(pending),
): Project[] {
  return projects.map((project) => (ids.includes(project.id) && pending[project.id] ? pending[project.id] : project));
}

export function withoutPending(pending: PendingEdits, ids: readonly string[]): PendingEdits {
  return Object.fromEntries(Object.entries(pending).filter(([id]) => !ids.includes(id)));
}

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** The project's own settings: everything but its elements and the time it was touched. */
const withoutElements = (project: Project): Project => ({ ...project, elements: [], updatedAt: 0 });

/**
 * What differs from the saved project, for the unsaved bar: names of added, changed, and removed
 * elements, and "Project settings" when the project itself changed. Empty means nothing differs.
 */
export function changesSince(saved: Project, current: Project): string[] {
  const before = new Map<string, ModelElement>(saved.elements.map((e) => [e.id, e]));
  const after = new Map<string, ModelElement>(current.elements.map((e) => [e.id, e]));
  const names: string[] = [];
  for (const [id, element] of after) {
    const old = before.get(id);
    if (!old || !same(old, element)) names.push(element.name || "(unnamed)");
  }
  for (const [id, element] of before) if (!after.has(id)) names.push(element.name || "(unnamed)");
  if (!same(withoutElements(saved), withoutElements(current))) names.push("Project settings");
  return names;
}

/** Ids of the elements that are new or edited since the project was saved, for the dot on their tabs. */
export function changedElementIds(saved: Project, current: Project): string[] {
  const before = new Map<string, ModelElement>(saved.elements.map((e) => [e.id, e]));
  return current.elements.filter((e) => !same(before.get(e.id), e)).map((e) => e.id);
}

/** Rows added in a table's Data view. Their values are keyed by column id. */
export interface DraftRow {
  id: string;
  values: Record<string, string>;
}

type DraftRows = Record<string, DraftRow[]>;

/** Ids of the tables whose Data rows differ from the last saved ones. A table never saved has none. */
export function changedDraftTables(saved: DraftRows, current: DraftRows): string[] {
  return Object.keys(current).filter((id) => !same(saved[id] ?? [], current[id]));
}
