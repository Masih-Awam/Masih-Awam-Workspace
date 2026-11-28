import type { Project } from "./project";
import type { FlowElement } from "./model";

export interface CatalogItem {
  label: string;
  /** Text inserted into the expression. */
  insert: string;
}

export interface CatalogGroup {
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
      fn("DecimalToText", "Value"),
      fn("BooleanToText", "Value"),
    ],
  },
  {
    title: "Logic",
    items: [fn("If", "Condition, WhenTrue, WhenFalse"), fn("IsEmail", "Text"), fn("NullIdentifier", "")],
  },
];

export const OPERATORS: readonly CatalogItem[] = [
  "+", "-", "*", "/", "=", "<>", "<", ">", "<=", ">=", "and", "or", "not",
].map((operator) => ({ label: operator, insert: ` ${operator} ` }));

export interface ScopeGroup {
  title: string;
  items: CatalogItem[];
}

const names = (list: readonly { name: string }[]): CatalogItem[] =>
  list.map((entry) => ({ label: entry.name, insert: entry.name }));

/** What an expression inside a Server or Repository Action can refer to. */
export function scopeFor(project: Project, action: FlowElement | null): ScopeGroup[] {
  const groups: ScopeGroup[] = [];
  if (action) {
    groups.push({ title: "Input Parameters", items: names(action.inputs) });
    groups.push({ title: "Output Parameters", items: names(action.outputs) });
    groups.push({ title: "Local Variables", items: names(action.locals) });
  }
  groups.push({
    title: "Server Variables",
    items: names(project.elements.filter((element) => element.kind === "serverVariable")),
  });
  groups.push({
    title: "Environments",
    items: names(project.elements.filter((element) => element.kind === "siteProperty")),
  });
  groups.push({
    title: "Roles",
    items: project.elements
      .filter((element) => element.kind === "role")
      .map((role) => ({ label: `Check${role.name}Role()`, insert: `Check${role.name}Role()` })),
  });
  return groups.filter((group) => group.items.length > 0);
}

/** Inserts text into an expression, replacing the current selection. */
export function insertAtCursor(
  text: string,
  selectionStart: number,
  selectionEnd: number,
  insert: string,
): { text: string; cursor: number } {
  const next = text.slice(0, selectionStart) + insert + text.slice(selectionEnd);
  return { text: next, cursor: selectionStart + insert.length };
}
