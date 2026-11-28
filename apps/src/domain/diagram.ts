import type { DiagramElement, EntityElement, RelationshipRoute } from "./model";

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
export function autoLayout(tables: readonly EntityElement[]): Record<string, Position> {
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

  const nextY = new Map<number, number>();
  const positions: Record<string, Position> = {};
  for (const table of tables) {
    const column = depth.get(table.id) ?? 0;
    const y = nextY.get(column) ?? MARGIN;
    positions[table.id] = { x: MARGIN + column * COLUMN_WIDTH, y };
    nextY.set(column, y + boxHeight(table) + GAP);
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
