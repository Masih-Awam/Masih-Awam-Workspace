import { createId, uniqueName } from "./ids";
import type { ModelElement } from "./model";
import type { TableImport } from "./project";

/** How many folders may sit inside one another. Two reads well even in a narrow panel or on a phone. */
export const MAX_FOLDER_DEPTH = 2;

export const IMPORTED_TABLES_SCOPE = "imported-tables";

/** A folder the user made in a tree section, to group its elements, for example "Users". */
export interface ProjectFolder {
  id: string;
  name: string;
  /** The tree section it belongs to, such as "server-actions". Elements only go into folders of their own section. */
  scope: string;
  parentId?: string;
}

/** A folder whose parent has gone is treated as top level, so nothing is ever lost from view. */
function parentIdOf(folders: readonly ProjectFolder[], folder: ProjectFolder): string | undefined {
  return folder.parentId && folders.some((entry) => entry.id === folder.parentId && entry.scope === folder.scope)
    ? folder.parentId
    : undefined;
}

/** 1 for a top level folder, 2 for one inside it. 0 when the folder does not exist. */
export function depthOf(folders: readonly ProjectFolder[], id: string): number {
  let depth = 0;
  let current = folders.find((folder) => folder.id === id);
  while (current && depth <= MAX_FOLDER_DEPTH + 1) {
    depth += 1;
    const parent = parentIdOf(folders, current);
    current = parent ? folders.find((folder) => folder.id === parent) : undefined;
  }
  return current ? 0 : depth;
}

export function canAddFolder(folders: readonly ProjectFolder[], parentId?: string): boolean {
  return parentId === undefined || depthOf(folders, parentId) < MAX_FOLDER_DEPTH;
}

export function childFolders(folders: readonly ProjectFolder[], scope: string, parentId?: string): ProjectFolder[] {
  return folders.filter((folder) => folder.scope === scope && parentIdOf(folders, folder) === parentId);
}

/** The folder an element sits in, or undefined at top level (also when its folder no longer exists). */
export function folderOfElement(folders: readonly ProjectFolder[], element: ModelElement, scope: string): string | undefined {
  return folders.some((folder) => folder.id === element.folderId && folder.scope === scope) ? element.folderId : undefined;
}

/** The folder an imported table sits in, or undefined at top level. */
export function folderOfImport(folders: readonly ProjectFolder[], ref: Pick<TableImport, "folderId">): string | undefined {
  return ref.folderId && folders.some((folder) => folder.id === ref.folderId && folder.scope === IMPORTED_TABLES_SCOPE)
    ? ref.folderId
    : undefined;
}

/** Adds an empty folder with a name unique among its siblings. Returns null when it would be nested too deep. */
export function addFolder(
  folders: readonly ProjectFolder[],
  scope: string,
  parentId?: string,
): { folders: ProjectFolder[]; folder: ProjectFolder } | null {
  if (!canAddFolder(folders, parentId)) return null;
  const siblings = childFolders(folders, scope, parentId).map((folder) => folder.name);
  const folder: ProjectFolder = { id: createId(), name: uniqueName("Folder", siblings), scope, ...(parentId ? { parentId } : {}) };
  return { folders: [...folders, folder], folder };
}

export function renameFolder(folders: readonly ProjectFolder[], id: string, name: string): ProjectFolder[] {
  return folders.map((folder) => (folder.id === id ? { ...folder, name } : folder));
}

/** Removes a folder. What was inside moves up one level, so deleting a folder never deletes an element or import. */
export function removeFolder(
  folders: readonly ProjectFolder[],
  elements: readonly ModelElement[],
  id: string,
  imports?: readonly TableImport[],
): { folders: ProjectFolder[]; elements: ModelElement[]; imports: TableImport[] } {
  const removed = folders.find((folder) => folder.id === id);
  if (!removed) return { folders: [...folders], elements: [...elements], imports: [...(imports ?? [])] };
  const parent = parentIdOf(folders, removed);
  return {
    folders: folders.filter((folder) => folder.id !== id).map((folder) => (folder.parentId === id ? { ...folder, parentId: parent } : folder)),
    elements: elements.map((element) => (element.folderId === id ? { ...element, folderId: parent } : element)),
    imports: (imports ?? []).map((ref) => {
      if (ref.folderId !== id) return ref;
      if (parent) return { ...ref, folderId: parent };
      return { projectId: ref.projectId, entityId: ref.entityId };
    }),
  };
}

/** Moves an element into a folder of its own section, or to the top level with no folder id. */
export function moveElement(
  folders: readonly ProjectFolder[],
  elements: readonly ModelElement[],
  elementId: string,
  folderId: string | undefined,
  scope: string,
): ModelElement[] {
  if (folderId !== undefined && !folders.some((folder) => folder.id === folderId && folder.scope === scope)) return [...elements];
  return elements.map((element) => (element.id === elementId ? { ...element, folderId } : element));
}

/** Moves an imported table into an Imported Tables folder, or to the top level. */
export function moveImport(
  folders: readonly ProjectFolder[],
  imports: readonly TableImport[],
  ref: Pick<TableImport, "projectId" | "entityId">,
  folderId: string | undefined,
): TableImport[] {
  if (folderId !== undefined && !folders.some((folder) => folder.id === folderId && folder.scope === IMPORTED_TABLES_SCOPE)) {
    return [...imports];
  }
  return imports.map((item) => {
    if (item.projectId !== ref.projectId || item.entityId !== ref.entityId) return item;
    if (folderId) return { ...item, folderId };
    return { projectId: item.projectId, entityId: item.entityId };
  });
}

/** Every folder of a section as a flat list for a "Move to" menu, named by its path, such as "Users / Admin". */
export function folderChoices(folders: readonly ProjectFolder[], scope: string): { id: string; label: string }[] {
  const out: { id: string; label: string }[] = [];
  const walk = (parentId: string | undefined, path: string) => {
    for (const folder of childFolders(folders, scope, parentId)) {
      const label = path ? `${path} / ${folder.name}` : folder.name;
      out.push({ id: folder.id, label });
      walk(folder.id, label);
    }
  };
  walk(undefined, "");
  return out;
}
