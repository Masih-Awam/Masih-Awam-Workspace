import { isServerLogicElement, type ExposedServiceElement, type ModelElement, type Parameter, type ServerLogicElement, type ServiceOperation, type StructureElement } from "./model";
import type { Project, ProjectKind, ServiceImport } from "./project";
import { structuresIn } from "./types";

/**
 * A Frontend or Full-stack project calls the Exposed Services of a Backend or Full-stack project. That is how a
 * frontend reaches a backend: through the API the backend offers, never into its logic.
 */
export function canImportService(source: ProjectKind, target: ProjectKind): boolean {
  return (source === "backend" || source === "fullstack") && (target === "frontend" || target === "fullstack");
}

export const serviceImportKey = (ref: ServiceImport): string => `${ref.projectId}:${ref.serviceId}`;

/** A service of another project, used here by reference. */
export interface SharedService {
  ref: ServiceImport;
  service: ExposedServiceElement;
  source: Project;
}

const exposedServices = (elements: readonly ModelElement[]): ExposedServiceElement[] =>
  elements.filter((element): element is ExposedServiceElement => element.kind === "exposedService");

function sharedService(ref: ServiceImport, projects: readonly Project[]): SharedService | null {
  const source = projects.find((project) => project.id === ref.projectId);
  const service = source ? exposedServices(source.elements).find((entry) => entry.id === ref.serviceId) : undefined;
  return source && service ? { ref, service, source } : null;
}

/** The imports of a project that still lead to a service and are allowed. A project never imports from itself. */
export function importedServices(project: Project, projects: readonly Project[]): SharedService[] {
  return (project.serviceImports ?? []).flatMap((ref) => {
    const shared = sharedService(ref, projects);
    return shared && shared.source.id !== project.id && canImportService(shared.source.kind, project.kind) ? [shared] : [];
  });
}

/** Every service the project could import: those of the other projects that offer them, when it may import. */
export function importableServices(project: Project, projects: readonly Project[]): SharedService[] {
  return projects
    .filter((source) => source.id !== project.id && canImportService(source.kind, project.kind))
    .flatMap((source) => exposedServices(source.elements).map((service) => ({ ref: { projectId: source.id, serviceId: service.id }, service, source })));
}

/** A service a Client Action can call, and whose project it is. */
export interface ServiceChoice {
  service: ExposedServiceElement;
  source: Project;
  /** Its own: a Full-stack project calls the services it exposes itself. */
  own: boolean;
}

/** The services a project's Client Actions can call: its own when it is Full-stack, then the imported ones. */
export function servicesFor(project: Project, projects: readonly Project[]): ServiceChoice[] {
  const own = project.kind === "fullstack" ? exposedServices(project.elements).map((service) => ({ service, source: project, own: true })) : [];
  return [...own, ...importedServices(project, projects).map(({ service, source }) => ({ service, source, own: false }))];
}

/** One operation of a service, with the Server Action it runs: its inputs and outputs are the request and response. */
export interface OperationTarget {
  service: ExposedServiceElement;
  operation: ServiceOperation;
  source: Project;
  own: boolean;
  action: ServerLogicElement | undefined;
}

export function operationTarget(project: Project, projects: readonly Project[], serviceId: string | undefined, operationId: string | undefined): OperationTarget | null {
  const choice = servicesFor(project, projects).find((entry) => entry.service.id === serviceId);
  const operation = choice?.service.operations.find((entry) => entry.id === operationId);
  if (!choice || !operation) return null;
  const action = choice.source.elements.find((element): element is ServerLogicElement => isServerLogicElement(element) && element.id === operation.actionId);
  return { service: choice.service, operation, source: choice.source, own: choice.own, action };
}

const structureIds = (parameter: Pick<Parameter, "refStructureId" | "item">): string[] => [parameter.refStructureId, parameter.item?.refStructureId].filter((id): id is string => !!id);

/**
 * The structures an imported service's operations use for what they take in and give back, and the ones those
 * use in turn. They keep their ids, so a variable typed with one works, and they belong to the project they came from.
 */
export function importedStructures(project: Project, projects: readonly Project[]): StructureElement[] {
  const found = new Map<string, StructureElement>();
  for (const { service, source } of importedServices(project, projects)) {
    const available = structuresIn(source.elements);
    const queue = service.operations.flatMap((operation) => {
      const action = source.elements.find((element): element is ServerLogicElement => isServerLogicElement(element) && element.id === operation.actionId);
      return action ? [...action.inputs, ...action.outputs].flatMap(structureIds) : [];
    });
    while (queue.length > 0) {
      const id = queue.shift() as string;
      const structure = available.find((entry) => entry.id === id);
      if (!structure || found.has(id)) continue;
      found.set(id, structure);
      queue.push(...structure.attributes.flatMap(structureIds));
    }
  }
  return [...found.values()];
}

/** Own structures followed by the imported ones, to pick a type from. */
export function structuresFor(project: Project, projects: readonly Project[]): StructureElement[] {
  const own = structuresIn(project.elements);
  const ids = new Set(own.map((structure) => structure.id));
  return [...own, ...importedStructures(project, projects).filter((structure) => !ids.has(structure.id))];
}

/** Where a project calls a service: the Call Service Operation nodes of its Client Actions. */
export function usesOfService(project: Project, serviceId: string): string[] {
  return project.elements.flatMap((element) =>
    element.kind === "clientAction"
      ? element.nodes.filter((node) => node.type === "callServiceOperation" && node.props.serviceId === serviceId).map((node) => `Node "${node.name}" of ${element.name}`)
      : [],
  );
}

/** Problems with the service imports of a project, for the validation list. */
export function serviceImportProblems(project: Project, projects: readonly Project[]): string[] {
  return (project.serviceImports ?? []).flatMap((ref) => {
    const source = projects.find((candidate) => candidate.id === ref.projectId);
    if (!source) return ["An imported service's project no longer exists."];
    if (source.id === project.id) return ["A project does not import its own services."];
    if (!canImportService(source.kind, project.kind)) return [`${source.name} is a ${source.kind} project, and its services cannot be imported into a ${project.kind} project.`];
    return exposedServices(source.elements).some((service) => service.id === ref.serviceId) ? [] : [`An imported service of ${source.name} no longer exists.`];
  });
}
