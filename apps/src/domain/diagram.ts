import { DEFAULT_CANVAS_GRID_SIZE } from "./canvas-grid";
import type { DiagramElement, EntityElement, RelationshipRoute } from "./model";

function ceilToGrid(value: number, gridSize: number): number {
  if (gridSize <= 0) return value;
  return Math.ceil(value / gridSize) * gridSize;
}

export interface Position {
  x: number;
  y: number;
}

const COLUMN_WIDTH = 330;
const GAP = 36;
const MARGIN = 40;
const ROW_HEIGHT = 24;
const HEADER_HEIGHT = 58;

/** Roughly how tall a table box is: its header plus the Id row and one row per column. */
function boxHeight(table: EntityElement): number {
  return HEADER_HEIGHT + ROW_HEIGHT * (table.attributes.length + 1);
}

/**
 * Where tables go before anyone has moved them. A table sits one column to the right of the
 * tables it points at, so references run short and left to right instead of criss-crossing.
 * A table that points at itself does not push itself aside.
 */
export function autoLayout(
  tables: readonly EntityElement[],
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): Record<string, Position> {
  const ids = new Set(tables.map((table) => table.id));
  const parentsOf = (table: EntityElement) => [
    ...new Set(
      table.attributes
        .filter(
          (column) =>
            column.dataType === "identifier" &&
            column.refEntityId !== undefined &&
            column.refEntityId !== table.id &&
            ids.has(column.refEntityId),
        )
        .map((column) => column.refEntityId as string),
    ),
  ];

  // Depth = the longest chain of references above a table. The loop is bounded so a cycle cannot hang it.
  const depth = new Map(tables.map((table) => [table.id, 0]));
  for (let pass = 0; pass < tables.length; pass++) {
    let changed = false;
    for (const table of tables) {
      for (const parent of parentsOf(table)) {
        const wanted = (depth.get(parent) ?? 0) + 1;
        if (wanted > (depth.get(table.id) ?? 0) && wanted < tables.length) {
          depth.set(table.id, wanted);
          changed = true;
        }
      }
    }
    if (!changed) break;
  }

  const margin = ceilToGrid(MARGIN, gridSize);
  const colStep = ceilToGrid(COLUMN_WIDTH, gridSize);
  const nextY = new Map<number, number>();
  const positions: Record<string, Position> = {};
  for (const table of tables) {
    const column = depth.get(table.id) ?? 0;
    const y = nextY.get(column) ?? margin;
    positions[table.id] = { x: margin + column * colStep, y };
    nextY.set(column, ceilToGrid(y + boxHeight(table) + GAP, gridSize));
  }
  return positions;
}

export function withPosition(
  diagram: DiagramElement,
  entityId: string,
  position: Position,
): DiagramElement {
  return { ...diagram, positions: { ...diagram.positions, [entityId]: position } };
}

export function withPositions(
  diagram: DiagramElement,
  updates: Readonly<Record<string, Position>>,
): DiagramElement {
  return { ...diagram, positions: { ...diagram.positions, ...updates } };
}

export const OVERVIEW_SCOPE = "__overview__";

const STUB_HEIGHT = 84;
const STUB_GAP = 28;
const OVERVIEW_WIDTH = 270;
const OVERVIEW_HEIGHT = 126;

export function withSchemaPosition(
  diagram: DiagramElement,
  scope: string,
  nodeId: string,
  position: Position,
): DiagramElement {
  const prevScope = diagram.schemaPositions?.[scope] ?? {};
  return {
    ...diagram,
    schemaPositions: {
      ...diagram.schemaPositions,
      [scope]: { ...prevScope, [nodeId]: position },
    },
  };
}

export function withSchemaPositions(
  diagram: DiagramElement,
  scope: string,
  updates: Readonly<Record<string, Position>>,
): DiagramElement {
  const prevScope = diagram.schemaPositions?.[scope] ?? {};
  return {
    ...diagram,
    schemaPositions: {
      ...diagram.schemaPositions,
      [scope]: { ...prevScope, ...updates },
    },
  };
}

export function clearSchemaPositions(diagram: DiagramElement, scope: string): DiagramElement {
  if (!diagram.schemaPositions || !(scope in diagram.schemaPositions)) return diagram;
  const rest = Object.fromEntries(Object.entries(diagram.schemaPositions).filter(([key]) => key !== scope));
  return { ...diagram, schemaPositions: rest };
}

export interface SchemaDiagramSlice {
  owned: EntityElement[];
  external: EntityElement[];
  schemaByEntityId: Map<string, string>;
}

/**
 * Splits a multi-schema project's tables for a single schema ERD: owned tables (shown in full)
 * and deduplicated external tables referenced via foreign keys (shown as compact stub nodes).
 */
export function buildSchemaSlice(
  entities: readonly EntityElement[],
  activeSchema: string,
  schemaOfEntity: (entity: EntityElement) => string,
  includeExternal: boolean,
): SchemaDiagramSlice {
  const schemaByEntityId = new Map<string, string>();
  const byId = new Map<string, EntityElement>();
  const owned: EntityElement[] = [];

  for (const entity of entities) {
    const schema = schemaOfEntity(entity);
    schemaByEntityId.set(entity.id, schema);
    byId.set(entity.id, entity);
    if (schema === activeSchema) owned.push(entity);
  }

  const externalMap = new Map<string, EntityElement>();
  if (includeExternal) {
    for (const source of owned) {
      for (const attr of source.attributes) {
        if (attr.dataType !== "identifier" || !attr.refEntityId) continue;
        const target = byId.get(attr.refEntityId);
        if (!target) continue;
        if (schemaByEntityId.get(target.id) === activeSchema) continue;
        externalMap.set(target.id, target);
      }
    }
  }

  const external = [...externalMap.values()].sort(
    (a, b) =>
      (schemaByEntityId.get(a.id) ?? "").localeCompare(schemaByEntityId.get(b.id) ?? "") ||
      a.name.localeCompare(b.name),
  );
  return { owned, external, schemaByEntityId };
}

/** Places external stub nodes in column 0 on the left and owned tables starting in column 1. */
export function autoLayoutSchema(
  owned: readonly EntityElement[],
  external: readonly EntityElement[],
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): Record<string, Position> {
  const ownedPositions = autoLayout(owned, gridSize);
  if (external.length === 0) return ownedPositions;

  const margin = ceilToGrid(MARGIN, gridSize);
  const colStep = ceilToGrid(COLUMN_WIDTH, gridSize);
  const stubStep = ceilToGrid(STUB_HEIGHT + STUB_GAP, gridSize);
  const positions: Record<string, Position> = {};
  let y = margin;
  for (const stub of external) {
    positions[stub.id] = { x: margin, y };
    y += stubStep;
  }
  for (const [id, pos] of Object.entries(ownedPositions)) {
    positions[id] = { x: pos.x + colStep, y: pos.y };
  }
  return positions;
}

export interface SchemaOverviewNode {
  schema: string;
  tableCount: number;
  staticCount: number;
  outgoingDeps: number;
  incomingDeps: number;
}

export interface SchemaOverviewEdge {
  id: string;
  sourceSchema: string;
  targetSchema: string;
  relationCount: number;
  examples: string[];
}

export function buildSchemaOverview(
  schemas: readonly string[],
  entities: readonly EntityElement[],
  schemaOfEntity: (entity: EntityElement) => string,
): { nodes: SchemaOverviewNode[]; edges: SchemaOverviewEdge[] } {
  const byId = new Map<string, { entity: EntityElement; schema: string }>();
  const counts = new Map<string, { tables: number; staticTables: number }>();

  for (const schema of schemas) {
    counts.set(schema, { tables: 0, staticTables: 0 });
  }
  for (const entity of entities) {
    const schema = schemaOfEntity(entity);
    byId.set(entity.id, { entity, schema });
    const entry = counts.get(schema) ?? { tables: 0, staticTables: 0 };
    entry.tables += 1;
    if (entity.isStatic) entry.staticTables += 1;
    counts.set(schema, entry);
  }

  const edgeMap = new Map<string, { source: string; target: string; count: number; examples: string[] }>();
  for (const entity of entities) {
    const sourceSchema = schemaOfEntity(entity);
    for (const attr of entity.attributes) {
      if (attr.dataType !== "identifier" || !attr.refEntityId) continue;
      const target = byId.get(attr.refEntityId);
      if (!target || target.schema === sourceSchema) continue;
      const key = `${sourceSchema}->${target.schema}`;
      const existing = edgeMap.get(key) ?? { source: sourceSchema, target: target.schema, count: 0, examples: [] };
      existing.count += 1;
      if (existing.examples.length < 5) {
        existing.examples.push(`${entity.name} → ${target.entity.name}`);
      }
      edgeMap.set(key, existing);
    }
  }

  const outgoing = new Map<string, number>();
  const incoming = new Map<string, number>();
  const edges: SchemaOverviewEdge[] = [];
  for (const [id, entry] of edgeMap.entries()) {
    outgoing.set(entry.source, (outgoing.get(entry.source) ?? 0) + entry.count);
    incoming.set(entry.target, (incoming.get(entry.target) ?? 0) + entry.count);
    edges.push({
      id,
      sourceSchema: entry.source,
      targetSchema: entry.target,
      relationCount: entry.count,
      examples: entry.examples,
    });
  }

  const nodes: SchemaOverviewNode[] = [...counts.entries()].map(([schema, c]) => ({
    schema,
    tableCount: c.tables,
    staticCount: c.staticTables,
    outgoingDeps: outgoing.get(schema) ?? 0,
    incomingDeps: incoming.get(schema) ?? 0,
  }));

  return { nodes, edges };
}

export function autoLayoutOverview(
  nodes: readonly SchemaOverviewNode[],
  edges: readonly SchemaOverviewEdge[],
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): Record<string, Position> {
  const depth = new Map(nodes.map((n) => [n.schema, 0]));
  for (let pass = 0; pass < nodes.length; pass++) {
    let changed = false;
    for (const edge of edges) {
      const wanted = (depth.get(edge.targetSchema) ?? 0) + 1;
      if (wanted > (depth.get(edge.sourceSchema) ?? 0) && wanted < nodes.length) {
        depth.set(edge.sourceSchema, wanted);
        changed = true;
      }
    }
    if (!changed) break;
  }

  const maxPerCol = 6;
  const colRows = new Map<number, number>();
  const positions: Record<string, Position> = {};
  const margin = ceilToGrid(MARGIN, gridSize);
  const colStep = ceilToGrid(OVERVIEW_WIDTH + 60, gridSize);
  const rowStep = ceilToGrid(OVERVIEW_HEIGHT + GAP, gridSize);

  for (const node of nodes) {
    let col = depth.get(node.schema) ?? 0;
    while ((colRows.get(col) ?? 0) >= maxPerCol) col += 1;
    const row = colRows.get(col) ?? 0;
    colRows.set(col, row + 1);
    positions[node.schema] = {
      x: margin + col * colStep,
      y: margin + row * rowStep,
    };
  }
  return positions;
}

/** Store diagram-only routing preferences without changing the table relationship itself. */
export function withRelationshipRoute(
  diagram: DiagramElement,
  attributeId: string,
  route: RelationshipRoute,
): DiagramElement {
  return {
    ...diagram,
    relationshipRoutes: {
      ...diagram.relationshipRoutes,
      [attributeId]: route,
    },
  };
}

/** Store multiple diagram-only routing preferences in one update (e.g. Auto-route). */
export function withRelationshipRoutes(
  diagram: DiagramElement,
  routes: Record<string, RelationshipRoute>,
): DiagramElement {
  return {
    ...diagram,
    relationshipRoutes: {
      ...diagram.relationshipRoutes,
      ...routes,
    },
  };
}
