import { entitiesOf, isVariableKind, type EntityElement, type ModelElement, type VariableElement } from "./model";
import type { Project, ProjectKind, TableImport } from "./project";
import { importedServices } from "./service-imports";

/**
 * Only a Database project shares tables, and only Backend and Full-stack projects can use them.
 * Backend and Full-stack data stays private to the project that owns it.
 */
export function canImport(source: ProjectKind, target: ProjectKind): boolean {
  return source === "database" && (target === "backend" || target === "fullstack");
}

/** A table of another project, used here by reference. */
export interface SharedTable {
  ref: TableImport;
  entity: EntityElement;
  source: Project;
}

function sharedTable(ref: TableImport, projects: readonly Project[]): SharedTable | null {
  const source = projects.find((project) => project.id === ref.projectId);
  const entity = source ? entitiesOf(source.elements).find((table) => table.id === ref.entityId) : undefined;
  return source && entity ? { ref, entity, source } : null;
}

/** The imports of a project that still lead to a table and are allowed. */
export function importedTables(project: Project, projects: readonly Project[]): SharedTable[] {
  return (project.imports ?? []).flatMap((ref) => {
    const table = sharedTable(ref, projects);
    return table && canImport(table.source.kind, project.kind) ? [table] : [];
  });
}

/** Database projects with configured connections referenced by this project's imported tables, in unique order. */
export function linkedDatabaseProjects(project: Project, projects: readonly Project[]): Project[] {
  const seen = new Set<string>();
  const sources: Project[] = [];
  for (const table of importedTables(project, projects)) {
    if (!seen.has(table.source.id) && table.source.database) {
      seen.add(table.source.id);
      sources.push(table.source);
    }
  }
  return sources;
}

/** Every table the project could import: the tables of all Database projects, when it may import. */
export function importableTables(project: Project, projects: readonly Project[]): SharedTable[] {
  return projects
    .filter((source) => canImport(source.kind, project.kind))
    .flatMap((source) =>
      entitiesOf(source.elements).map((entity) => ({
        ref: { projectId: source.id, entityId: entity.id },
        entity,
        source,
      })),
    );
}

/** Own tables followed by the imported ones. Imported tables keep their id, so references to them work. */
export function entitiesFor(project: Project, projects: readonly Project[]): EntityElement[] {
  return [...entitiesOf(project.elements), ...importedTables(project, projects).map((table) => table.entity)];
}

/** Elements that can be named in a flow: the project's own and the imported tables. */
export function elementsFor(project: Project, projects: readonly Project[]): ModelElement[] {
  return [...project.elements, ...importedTables(project, projects).map((table) => table.entity), ...importedServices(project, projects).map(({ service }) => service)];
}

/** Tables to pick from, with the source project named on imported ones so same-named tables stay apart. */
export function entityChoices(project: Project, projects: readonly Project[]): { id: string; name: string }[] {
  return [
    ...entitiesOf(project.elements).map(({ id, name }) => ({ id, name })),
    ...importedTables(project, projects).map(({ entity, source }) => ({
      id: entity.id,
      name: `${entity.name} (${source.name})`,
    })),
  ];
}

/** Projects that import something from the given project. */
export function importersOfProject(projects: readonly Project[], projectId: string): Project[] {
  return projects.filter((project) => project.imports?.some((ref) => ref.projectId === projectId) || project.designSystemId === projectId);
}

/** Projects that import the given table. */
export function importersOfTable(projects: readonly Project[], projectId: string, entityId: string): Project[] {
  return projects.filter((project) =>
    project.imports?.some((ref) => ref.projectId === projectId && ref.entityId === entityId),
  );
}

/** Whether a type names the table, as an Identifier or a Record, on its own or as the items of a list. */
function typeUsesTable(type: { dataType: string; refEntityId?: string; item?: { dataType: string; refEntityId?: string } }, entityId: string): boolean {
  const named = (ref: { dataType: string; refEntityId?: string } | undefined) => (ref?.dataType === "identifier" || ref?.dataType === "record") && ref.refEntityId === entityId;
  return named(type) || (type.dataType === "list" && named(type.item));
}

/** Where the project uses a table: columns, parameters, variables, and Table Action nodes. */
export function usesOfTable(project: Project, entityId: string): string[] {
  const uses: string[] = [];
  for (const element of project.elements) {
    if (element.kind === "entity") {
      for (const column of element.attributes) {
        if (column.dataType === "identifier" && column.refEntityId === entityId) {
          uses.push(`Column "${column.name}" of ${element.name}`);
        }
      }
    } else if (element.kind === "structure") {
      for (const field of element.attributes) {
        if (typeUsesTable(field, entityId)) uses.push(`Field "${field.name}" of ${element.name}`);
      }
    } else if (isVariableKind(element.kind)) {
      if ((element as VariableElement).dataType === "identifier" && (element as VariableElement).refEntityId === entityId) uses.push(`Variable "${element.name}"`);
    } else if (element.kind === "serverAction" || element.kind === "workflow" || element.kind === "repositoryAction") {
      for (const parameter of [...element.inputs, ...element.outputs, ...element.locals]) {
        if (typeUsesTable(parameter, entityId)) uses.push(`Parameter "${parameter.name}" of ${element.name}`);
      }
      for (const node of element.nodes) {
        if (node.type === "entityAction" && node.props.entityId === entityId) {
          uses.push(`Node "${node.name}" of ${element.name}`);
        }
      }
    }
  }
  return uses;
}

/** Problems with the imports of a project, for the validation list. */
export function importProblems(project: Project, projects: readonly Project[]): string[] {
  return (project.imports ?? []).flatMap((ref) => {
    const source = projects.find((candidate) => candidate.id === ref.projectId);
    if (!source) return ["An imported Database project no longer exists."];
    if (!canImport(source.kind, project.kind)) {
      return [`${source.name} is a ${source.kind} project, and its tables cannot be imported into a ${project.kind} project.`];
    }
    const table = entitiesOf(source.elements).find((entity) => entity.id === ref.entityId);
    return table ? [] : [`An imported table of ${source.name} no longer exists.`];
  });
}

export function importKey(ref: TableImport): string {
  return `${ref.projectId}:${ref.entityId}`;
}

/** What saving a new set of imports changes, compared with the current one. `known` is everything that could be imported. */
export function diffKeys(current: readonly string[], next: ReadonlySet<string>, known: readonly string[]): { add: string[]; remove: string[] } {
  const have = new Set(current);
  return {
    add: known.filter((key) => next.has(key) && !have.has(key)),
    remove: current.filter((key) => !next.has(key)),
  };
}
