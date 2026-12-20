import { asText, evaluate, truthy, type Scope } from "./expression";
import type { Parameter, TypeRef, UiElement, VariableElement } from "./model";
import type { Project } from "./project";
import { defaultOf, startingValue } from "./run";
import { structuresFor } from "./service-imports";

/** What a screen or block can read: its own inputs and variables and the Client Variables, each with the value it starts with. */
function readable(project: Project, owner: UiElement): (Parameter | VariableElement)[] {
  return [...owner.inputs, ...owner.locals, ...project.elements.filter((element): element is VariableElement => element.kind === "clientVariable" || element.kind === "sessionVariable")];
}

/** The values the preview draws with: every name a widget can read, set to its default. */
export function previewScope(project: Project, owner: UiElement, projects: readonly Project[] = [project]): Scope {
  const structures = structuresFor(project, projects);
  return new Map(readable(project, owner).map((variable) => [variable.name, startingValue(variable, structures)]));
}

/** The type of what a list holds, when the list is a variable by name. Nothing for any other expression. */
export function listItemType(project: Project, owner: UiElement, source: string): TypeRef | undefined {
  const name = source.trim();
  const variable = readable(project, owner).find((entry) => entry.name === name);
  return variable?.dataType === "list" ? variable.item : undefined;
}

/** What an expression shows as text. A mistake in it shows as what was wrong, so the preview never breaks. */
export function showValue(expression: string, scope: Scope): { text: string; failed: boolean } {
  if (!expression.trim()) return { text: "", failed: false };
  try {
    return { text: asText(evaluate(expression, scope)), failed: false };
  } catch (error) {
    return { text: error instanceof Error ? error.message : String(error), failed: true };
  }
}

/** Whether a widget is shown. No expression means shown, and so does one that cannot be worked out, so it is not hidden by a mistake. */
export function isShown(expression: string | undefined, scope: Scope, defaultWhenEmpty = true): boolean {
  if (!expression?.trim()) return defaultWhenEmpty;
  try {
    return truthy(evaluate(expression, scope));
  } catch {
    return defaultWhenEmpty;
  }
}

/** Evaluates `in:<paramName>` / `in:<paramId>` widget props for a target action's declared inputs. */
export function resolveClickActionInputs(
  elements: Project["elements"],
  props: Record<string, string>,
  actionId: string | undefined,
  scope: Scope,
): Record<string, unknown> {
  if (!actionId) return {};
  const action = elements.find((entry) => entry.kind === "clientAction" && entry.id === actionId);
  if (!action || action.kind !== "clientAction" || action.inputs.length === 0) return {};
  const out: Record<string, unknown> = {};
  for (const input of action.inputs) {
    const raw = (props[`in:${input.id}`] ?? props[`in:${input.name}`] ?? "").trim();
    if (!raw) continue;
    try {
      let val = evaluate(raw, scope);
      if (input.dataType === "structure" && (typeof val !== "object" || val === null)) {
        const struct = elements.find((e) => e.kind === "structure" && e.id === input.refStructureId);
        const attrName = struct && struct.kind === "structure" && struct.attributes.length === 1 ? struct.attributes[0].name : "value";
        val = { [attrName]: val };
      }
      out[input.name] = val;
    } catch {
      // Ignore unevaluated click input in preview.
    }
  }
  return out;
}

/** The rows of a list: its items, or one made-up row from the type when it is empty, so what is inside it can be seen. */
export function listRows(project: Project, owner: UiElement, source: string, scope: Scope, projects: readonly Project[] = [project]): { rows: unknown[]; sample: boolean } {
  let value: unknown;
  try {
    value = source.trim() ? evaluate(source, scope) : [];
  } catch {
    value = [];
  }
  if (Array.isArray(value) && value.length > 0) return { rows: value, sample: false };
  const item = listItemType(project, owner, source);
  return item ? { rows: [defaultOf(item, structuresFor(project, projects))], sample: true } : { rows: [], sample: false };
}

/** A scope with one item of a list in it, as Current, and its place, as Index. */
export function withItem(scope: Scope, item: unknown, index: number): Scope {
  return new Map([...scope, ["Current", item], ["Index", index]]);
}
