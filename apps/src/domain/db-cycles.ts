import { entitySchema, supportsSchemas } from "./database";
import type { EntityElement } from "./model";
import type { Project } from "./project";

export interface TableCycle {
  entityIds: string[];
  labels: string[];
  attributeIds: string[];
  allMandatory: boolean;
}

export interface SchemaCycle {
  schemas: string[];
  edgeIds: string[];
  attributeIds: string[];
}

export interface DatabaseCycleAnalysis {
  mandatoryTableCycles: TableCycle[];
  optionalTableCycles: TableCycle[];
  schemaCycles: SchemaCycle[];
  edgeSeverityByAttributeId: Map<string, "error" | "warning">;
  entitySeverityById: Map<string, "error" | "warning">;
  cyclicSchemaEdgeIds: Set<string>;
  cyclicSchemas: Set<string>;
}

function addAdjEdge(adj: Map<string, Set<string>>, from: string, to: string) {
  let neighbors = adj.get(from);
  if (!neighbors) {
    neighbors = new Set<string>();
    adj.set(from, neighbors);
  }
  neighbors.add(to);
}

function addAttrEdge(map: Map<string, string[]>, key: string, attrId: string) {
  const list = map.get(key);
  if (list) list.push(attrId);
  else map.set(key, [attrId]);
}

function setSeverity(
  map: Map<string, "error" | "warning">,
  key: string,
  severity: "error" | "warning",
) {
  const current = map.get(key);
  if (current === "error") return;
  if (severity === "error" || !current) map.set(key, severity);
}

/** Tarjan's strongly connected components algorithm. */
function findSccs(
  nodes: readonly string[],
  adj: ReadonlyMap<string, ReadonlySet<string>>,
): string[][] {
  let index = 0;
  const indices = new Map<string, number>();
  const lowlink = new Map<string, number>();
  const onStack = new Set<string>();
  const stack: string[] = [];
  const sccs: string[][] = [];

  const strongConnect = (v: string) => {
    indices.set(v, index);
    lowlink.set(v, index);
    index += 1;
    stack.push(v);
    onStack.add(v);

    const neighbors = adj.get(v);
    if (neighbors) {
      for (const w of neighbors) {
        if (!indices.has(w)) {
          strongConnect(w);
          lowlink.set(v, Math.min(lowlink.get(v) ?? 0, lowlink.get(w) ?? 0));
        } else if (onStack.has(w)) {
          lowlink.set(v, Math.min(lowlink.get(v) ?? 0, indices.get(w) ?? 0));
        }
      }
    }

    if (lowlink.get(v) === indices.get(v)) {
      const scc: string[] = [];
      while (stack.length > 0) {
        const w = stack.pop()!;
        onStack.delete(w);
        scc.push(w);
        if (w === v) break;
      }
      sccs.push(scc);
    }
  };

  for (const node of nodes) {
    if (!indices.has(node)) strongConnect(node);
  }
  return sccs;
}

/**
 * Extracts bounded canonical simple cycles from a strongly connected component.
 * Each cycle starts at its lexicographically smallest node so duplicates are never emitted.
 */
function extractSimpleCycles(
  scc: readonly string[],
  adj: ReadonlyMap<string, ReadonlySet<string>>,
  maxCycles = 25,
): string[][] {
  const sorted = [...scc].sort((a, b) => a.localeCompare(b));
  const sccSet = new Set(sorted);
  const results: string[][] = [];

  for (const start of sorted) {
    if (results.length >= maxCycles) break;
    const path = [start];
    const visited = new Set<string>([start]);

    const dfs = (current: string) => {
      if (results.length >= maxCycles) return;
      const neighbors = adj.get(current);
      if (!neighbors) return;
      for (const next of [...neighbors].sort((a, b) => a.localeCompare(b))) {
        if (results.length >= maxCycles) return;
        if (!sccSet.has(next) || next < start) continue;
        if (next === start) {
          results.push([...path]);
        } else if (!visited.has(next)) {
          visited.add(next);
          path.push(next);
          dfs(next);
          path.pop();
          visited.delete(next);
        }
      }
    };

    dfs(start);
  }

  return results;
}

/**
 * Analyzes a project's database entities for:
 * - Mandatory table FK cycles (Error, blocks publish)
 * - Optional/nullable multi-table FK cycles (Warning)
 * - Cross-schema cyclic dependencies on multi-schema projects (Warning)
 * Optional self-references (e.g. ParentId trees) are valid and ignored.
 */
export function analyzeDatabaseCycles(project: Project): DatabaseCycleAnalysis {
  const entities = project.elements.filter((el): el is EntityElement => el.kind === "entity");
  const entityById = new Map(entities.map((e) => [e.id, e]));
  const multiSchema = supportsSchemas(project);

  const entityLabel = (entity: EntityElement) =>
    multiSchema ? `${entitySchema(entity, project)}.${entity.name}` : entity.name;

  const mandatoryTableCycles: TableCycle[] = [];
  const optionalTableCycles: TableCycle[] = [];
  const schemaCycles: SchemaCycle[] = [];
  const edgeSeverityByAttributeId = new Map<string, "error" | "warning">();
  const entitySeverityById = new Map<string, "error" | "warning">();
  const cyclicSchemaEdgeIds = new Set<string>();
  const cyclicSchemas = new Set<string>();

  const mandatoryAdj = new Map<string, Set<string>>();
  const mandatoryAttrIdsByPair = new Map<string, string[]>();
  const allAdj = new Map<string, Set<string>>();
  const allAttrIdsByPair = new Map<string, string[]>();
  const schemaAdj = new Map<string, Set<string>>();
  const schemaAttrIdsByPair = new Map<string, string[]>();

  for (const entity of entities) {
    const srcSchema = multiSchema ? entitySchema(entity, project) : "";
    for (const attr of entity.attributes) {
      if (attr.dataType !== "identifier" || !attr.refEntityId) continue;
      const target = entityById.get(attr.refEntityId);
      if (!target) continue;

      if (target.id === entity.id) {
        if (attr.mandatory) {
          mandatoryTableCycles.push({
            entityIds: [entity.id],
            labels: [entityLabel(entity)],
            attributeIds: [attr.id],
            allMandatory: true,
          });
          setSeverity(edgeSeverityByAttributeId, attr.id, "error");
          setSeverity(entitySeverityById, entity.id, "error");
        }
        continue;
      }

      const pairKey = `${entity.id}->${target.id}`;
      addAdjEdge(allAdj, entity.id, target.id);
      addAttrEdge(allAttrIdsByPair, pairKey, attr.id);

      if (attr.mandatory) {
        addAdjEdge(mandatoryAdj, entity.id, target.id);
        addAttrEdge(mandatoryAttrIdsByPair, pairKey, attr.id);
      }

      if (multiSchema) {
        const dstSchema = entitySchema(target, project);
        if (srcSchema !== dstSchema) {
          addAdjEdge(schemaAdj, srcSchema, dstSchema);
          addAttrEdge(schemaAttrIdsByPair, `${srcSchema}->${dstSchema}`, attr.id);
        }
      }
    }
  }

  const entityIds = entities.map((e) => e.id);
  const mandatoryCycleKeys = new Set<string>();

  for (const scc of findSccs(entityIds, mandatoryAdj)) {
    if (scc.length < 2) continue;
    const sccSet = new Set(scc);
    for (const u of scc) {
      setSeverity(entitySeverityById, u, "error");
      const neighbors = mandatoryAdj.get(u);
      if (!neighbors) continue;
      for (const v of neighbors) {
        if (!sccSet.has(v)) continue;
        for (const attrId of mandatoryAttrIdsByPair.get(`${u}->${v}`) ?? []) {
          setSeverity(edgeSeverityByAttributeId, attrId, "error");
        }
      }
    }

    for (const cycleNodes of extractSimpleCycles(scc, mandatoryAdj)) {
      mandatoryCycleKeys.add(cycleNodes.join(">"));
      const attributeIds: string[] = [];
      for (let i = 0; i < cycleNodes.length; i++) {
        const u = cycleNodes[i];
        const v = cycleNodes[(i + 1) % cycleNodes.length];
        attributeIds.push(...(mandatoryAttrIdsByPair.get(`${u}->${v}`) ?? []));
      }
      mandatoryTableCycles.push({
        entityIds: cycleNodes,
        labels: cycleNodes.map((id) => entityLabel(entityById.get(id)!)),
        attributeIds,
        allMandatory: true,
      });
    }
  }

  for (const scc of findSccs(entityIds, allAdj)) {
    if (scc.length < 2) continue;
    const sccSet = new Set(scc);
    for (const u of scc) {
      setSeverity(entitySeverityById, u, "warning");
      const neighbors = allAdj.get(u);
      if (!neighbors) continue;
      for (const v of neighbors) {
        if (!sccSet.has(v) || u === v) continue;
        for (const attrId of allAttrIdsByPair.get(`${u}->${v}`) ?? []) {
          setSeverity(edgeSeverityByAttributeId, attrId, "warning");
        }
      }
    }

    for (const cycleNodes of extractSimpleCycles(scc, allAdj)) {
      if (mandatoryCycleKeys.has(cycleNodes.join(">"))) continue;
      let everyHopMandatory = true;
      const attributeIds: string[] = [];
      for (let i = 0; i < cycleNodes.length; i++) {
        const u = cycleNodes[i];
        const v = cycleNodes[(i + 1) % cycleNodes.length];
        const pairKey = `${u}->${v}`;
        if ((mandatoryAttrIdsByPair.get(pairKey)?.length ?? 0) === 0) {
          everyHopMandatory = false;
        }
        attributeIds.push(...(allAttrIdsByPair.get(pairKey) ?? []));
      }
      if (everyHopMandatory) continue;
      optionalTableCycles.push({
        entityIds: cycleNodes,
        labels: cycleNodes.map((id) => entityLabel(entityById.get(id)!)),
        attributeIds,
        allMandatory: false,
      });
    }
  }

  if (multiSchema) {
    const schemaNodes = new Set<string>(schemaAdj.keys());
    for (const targets of schemaAdj.values()) {
      for (const t of targets) schemaNodes.add(t);
    }
    for (const scc of findSccs([...schemaNodes], schemaAdj)) {
      if (scc.length < 2) continue;
      const sccSet = new Set(scc);
      for (const s of scc) cyclicSchemas.add(s);

      for (const [edgeId, attrIds] of schemaAttrIdsByPair.entries()) {
        const [s1, s2] = edgeId.split("->");
        if (sccSet.has(s1) && sccSet.has(s2)) {
          cyclicSchemaEdgeIds.add(edgeId);
          for (const attrId of attrIds) {
            setSeverity(edgeSeverityByAttributeId, attrId, "warning");
          }
        }
      }

      for (const cycleSchemas of extractSimpleCycles(scc, schemaAdj)) {
        const edgeIds: string[] = [];
        const attributeIds: string[] = [];
        for (let i = 0; i < cycleSchemas.length; i++) {
          const s1 = cycleSchemas[i];
          const s2 = cycleSchemas[(i + 1) % cycleSchemas.length];
          const edgeId = `${s1}->${s2}`;
          edgeIds.push(edgeId);
          attributeIds.push(...(schemaAttrIdsByPair.get(edgeId) ?? []));
        }
        schemaCycles.push({ schemas: cycleSchemas, edgeIds, attributeIds });
      }
    }
  }

  return {
    mandatoryTableCycles,
    optionalTableCycles,
    schemaCycles,
    edgeSeverityByAttributeId,
    entitySeverityById,
    cyclicSchemaEdgeIds,
    cyclicSchemas,
  };
}
