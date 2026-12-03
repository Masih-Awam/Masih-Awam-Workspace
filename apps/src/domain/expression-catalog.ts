import type { Project } from "./project";
import { nodeOutputs } from "./flow";
import type { FlowElement, Parameter, StructureElement, UiElement } from "./model";
import { listItemType } from "./preview";
import { widgetPath } from "./widgets";
import { structuresFor } from "./service-imports";

export interface CatalogItem {
  label: string;
  /** Text inserted into the expression. */
  insert: string;
  /** What it holds, when that is known: a list, text, a number, or the record a loop is on. */
  type?: "list" | "text" | "number" | "item";
}

interface CatalogGroup {
  title: string;
  items: CatalogItem[];
}

const fn = (name: string, args: string): CatalogItem => ({ label: `${name}(${args})`, insert: `${name}(${args})` });

export const BUILT_IN_FUNCTIONS: readonly CatalogGroup[] = [
  {
    title: "Text",
    items: [
      fn("Length", "Text"),
      fn("Substr", "Text, Start, Length"),
      fn("Index", "Text, Search"),
      fn("Trim", "Text"),
      fn("ToUpper", "Text"),
      fn("ToLower", "Text"),
      fn("Replace", "Text, Find, ReplaceWith"),
    ],
  },
  {
    title: "Math",
    items: [fn("Abs", "Number"), fn("Round", "Number, Decimals"), fn("Min", "A, B"), fn("Max", "A, B"), fn("Mod", "A, B")],
  },
  {
    title: "Date and Time",
    items: [
      fn("CurrDate", ""),
      fn("CurrDateTime", ""),
      fn("AddDays", "Date, Days"),
      fn("DiffDays", "From, To"),
      fn("NewDate", "Year, Month, Day"),
    ],
  },
  {
    title: "Conversion",
    items: [
      fn("IntegerToText", "Value"),
      fn("TextToInteger", "Text"),
      fn("TextToDecimal", "Text"),
      fn("DecimalToText", "Value"),
      fn("BooleanToText", "Value"),
    ],
  },
  {
    title: "Logic",
    items: [fn("If", "Condition, WhenTrue, WhenFalse"), fn("IsEmail", "Text"), fn("NullIdentifier", "")],
  },
];

/** The operators of an expression. Each is written with the spaces it reads best with. */
export const OPERATORS: readonly CatalogItem[] = [
  ...["=", "<>", "<", ">", "<=", ">=", "+", "-", "*", "/"].map((operator) => ({ label: operator, insert: ` ${operator} ` })),
  { label: "and", insert: " and " },
  { label: "or", insert: " or " },
  { label: "not", insert: "not " },
];

export interface ScopeGroup {
  title: string;
  items: CatalogItem[];
}

type Typed = Pick<Parameter, "name" | "dataType" | "refStructureId">;

/** A variable and, for a structure, every field inside it as a path: Created, Created.id, Created.data.year. */
function dataItems(list: readonly Typed[], structures: readonly StructureElement[]): CatalogItem[] {
  const items: CatalogItem[] = [];
  const walk = (path: string, type: Pick<Parameter, "dataType" | "refStructureId">, depth: number) => {
    items.push({ label: path, insert: path, ...(type.dataType === "list" ? { type: "list" as const } : {}) });
    if (type.dataType !== "structure" || depth >= 4) return;
    const structure = structures.find((entry) => entry.id === type.refStructureId);
    for (const field of structure?.attributes ?? []) walk(`${path}.${field.name}`, field, depth + 1);
  };
  for (const entry of list) walk(entry.name, entry, 0);
  return items;
}

/**
 * What an expression inside a Server or Repository Action can refer to. With a node given, the results of the nodes
 * before it only, since the flow runs from top to bottom and a node cannot read what comes after it.
 */
export function scopeFor(project: Project, action: FlowElement | null, nodeId?: string, projects: readonly Project[] = [project]): ScopeGroup[] {
  const structures = structuresFor(project, projects);
  // In the browser: the Client Variables, and never the Server Variables or the Environments, which stay on the server.
  const inBrowser = action?.kind === "clientAction";
  const groups: ScopeGroup[] = [];
  if (action) {
    groups.push({ title: "Input Parameters", items: dataItems(action.inputs, structures) });
    groups.push({ title: "Output Parameters", items: dataItems(action.outputs, structures) });
    groups.push({ title: "Local Variables", items: dataItems(action.locals, structures) });
    groups.push({ title: "Node Results", items: nodeOutputs(action, nodeId) });
    // Which scheduled run this is, so a poll can look at how many times it has tried.
    if (action.kind === "serverAction") groups.push({ title: "Scheduled run", items: [{ label: "Attempt", insert: "Attempt", type: "number" }] });
  }
  if (inBrowser) {
    // A Screen Action or Block Action reads what its screen or block keeps, which a shared one cannot see.
    const owner = action?.kind === "clientAction" && action.ownerId ? project.elements.find((element) => element.id === action.ownerId) : undefined;
    if (owner?.kind === "screen" || owner?.kind === "block") {
      const label = owner.kind === "screen" ? "Screen" : "Block";
      groups.push({ title: `${label} Inputs`, items: dataItems(owner.inputs, structures) });
      groups.push({ title: `${label} Variables`, items: dataItems(owner.locals, structures) });
    }
    groups.push({ title: "Client Variables", items: dataItems(project.elements.filter((element) => element.kind === "clientVariable") as unknown as Typed[], structures) });
    groups.push({ title: "Session Variables", items: dataItems(project.elements.filter((element) => element.kind === "sessionVariable") as unknown as Typed[], structures) });
    return groups.filter((group) => group.items.length > 0);
  }
  groups.push({
    title: "Server Variables",
    items: dataItems(project.elements.filter((element) => element.kind === "serverVariable") as unknown as Typed[], structures),
  });
  groups.push({
    title: "Environments",
    items: project.elements.filter((element) => element.kind === "siteProperty").map((entry) => ({ label: entry.name, insert: entry.name, type: "text" as const })),
  });
  return groups.filter((group) => group.items.length > 0);
}

/**
 * Inserts text into an expression, replacing the current selection. A name or function that would run into the
 * word before it gets a space first, and an operator written with spaces around it does not double them.
 */
export function insertAtCursor(
  text: string,
  selectionStart: number,
  selectionEnd: number,
  insert: string,
): { text: string; cursor: number } {
  const before = text.slice(0, selectionStart);
  const placed = /(^|[\s(])$/.test(before) ? insert.replace(/^ +/, "") : /[\w"')]$/.test(before) && /^[\w"'(]/.test(insert) ? ` ${insert}` : insert;
  return { text: before + placed + text.slice(selectionEnd), cursor: selectionStart + placed.length };
}

/**
 * What an expression of a widget can read: the screen's or block's inputs and variables, the Client Variables, and
 * inside a List the item it is on, as Current and Index, with the fields of its type when the list is a variable.
 */
export function scopeForWidget(project: Project, owner: UiElement, widgetId: string, projects: readonly Project[] = [project]): ScopeGroup[] {
  const structures = structuresFor(project, projects);
  const label = owner.kind === "screen" ? "Screen" : "Block";
  const groups: ScopeGroup[] = [
    { title: `${label} Inputs`, items: dataItems(owner.inputs, structures) },
    { title: `${label} Variables`, items: dataItems(owner.locals, structures) },
    { title: "Client Variables", items: dataItems(project.elements.filter((element) => element.kind === "clientVariable") as unknown as Typed[], structures) },
    { title: "Session Variables", items: dataItems(project.elements.filter((element) => element.kind === "sessionVariable") as unknown as Typed[], structures) },
  ];
  // Every List above the widget gives it an item: the closest one is what Current means.
  const lists = widgetPath(owner.widgets, widgetId).filter((widget) => widget.type === "list" && widget.id !== widgetId).reverse();
  if (lists.length > 0) {
    const item = listItemType(project, owner, lists[0].props.source ?? "");
    const typed = item ? dataItems([{ name: "Current", dataType: item.dataType, refStructureId: item.refStructureId }], structures) : [{ label: "Current", insert: "Current" }];
    groups.push({ title: "List Item", items: [...typed, { label: "Index", insert: "Index", type: "number" as const }] });
  }
  return groups.filter((group) => group.items.length > 0);
}
