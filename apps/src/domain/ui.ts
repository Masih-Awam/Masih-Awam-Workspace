import { createId, uniqueName } from "./ids";
import type {
  BlockElement,
  BlockEventDef,
  ClientActionElement,
  LifecycleEvent,
  ModelElement,
  Parameter,
  ScreenElement,
  UiElement,
} from "./model";

/** The moments a screen and a block let a Client Action run, in the order they happen, with what each is for. */
export const LIFECYCLE_EVENTS: readonly { id: LifecycleEvent; label: string; hint: string; blocks: boolean }[] = [
  { id: "onInitialize", label: "On Initialize", hint: "Before the data is fetched: set defaults.", blocks: true },
  { id: "onReady", label: "On Ready", hint: "Once, when the page is in place: set focus or start a third-party piece.", blocks: true },
  { id: "onRender", label: "On Render", hint: "After On Ready, and again whenever the data changes.", blocks: true },
  { id: "onAfterFetch", label: "On After Fetch", hint: "After data was fetched, before it shows.", blocks: true },
  { id: "onParametersChanged", label: "On Parameters Changed", hint: "When the parent changes an input of the block.", blocks: false },
  { id: "onDestroy", label: "On Destroy", hint: "Before it goes away: clean up.", blocks: true },
];

/** The lifecycle events an element has. On Parameters Changed is for blocks only. */
export function lifecycleFor(kind: "screen" | "block"): typeof LIFECYCLE_EVENTS {
  return kind === "block" ? LIFECYCLE_EVENTS : LIFECYCLE_EVENTS.filter((event) => event.id !== "onParametersChanged");
}

/** The address a screen starts with: its name in lower case with dashes, and "/" for Home. */
export function routeFor(name: string): string {
  const slug = name
    .trim()
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .replace(/[^A-Za-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .toLowerCase();
  return slug === "" || slug === "home" ? "/" : `/${slug}`;
}

/** What is wrong with a screen's address. Null when nothing is. */
export function screenRouteProblem(route: string): string | null {
  if (!/^\/[A-Za-z0-9\-_/]*$/.test(route)) return 'needs an address that starts with "/" and uses letters, digits, "-", "_" and "/".';
  if (route.length > 1 && route.endsWith("/")) return 'cannot end with "/".';
  if (route.includes("//")) return 'cannot have "//" in it.';
  return null;
}

/** A screen or block's own client actions: the ones that can see its inputs and local variables. */
export function actionsOf(elements: readonly ModelElement[], ownerId: string): ClientActionElement[] {
  return elements.filter((element): element is ClientActionElement => element.kind === "clientAction" && element.ownerId === ownerId);
}

/** The Client Actions a lifecycle event of this element can run: its own, then the shared ones. */
export function handlerChoices(elements: readonly ModelElement[], owner: UiElement): { id: string; name: string; own: boolean }[] {
  const own = actionsOf(elements, owner.id).map(({ id, name }) => ({ id, name, own: true }));
  const shared = elements.filter((element): element is ClientActionElement => element.kind === "clientAction" && !element.ownerId).map(({ id, name }) => ({ id, name, own: false }));
  return [...own, ...shared];
}

/** Sets the Client Action a lifecycle event runs, or clears it. */
export function setHandler<T extends UiElement>(owner: T, event: LifecycleEvent, actionId: string | undefined): T {
  const handlers = { ...owner.handlers };
  if (actionId) handlers[event] = actionId;
  else delete handlers[event];
  return { ...owner, handlers };
}

/** A block event with a name nobody else has, not mandatory and carrying nothing yet. */
export function newBlockEvent(block: Pick<BlockElement, "events">): BlockEventDef {
  return { id: createId(), name: uniqueName("Event", block.events.map((event) => event.name)), mandatory: false, params: [] };
}

export function patchBlockEvent(block: BlockElement, id: string, patch: Partial<Pick<BlockEventDef, "name" | "mandatory">>): BlockElement {
  return { ...block, events: block.events.map((event) => (event.id === id ? { ...event, ...patch } : event)) };
}

export function removeBlockEvent(block: BlockElement, id: string): BlockElement {
  return { ...block, events: block.events.filter((event) => event.id !== id) };
}

export function setEventParams(block: BlockElement, id: string, params: Parameter[]): BlockElement {
  return { ...block, events: block.events.map((event) => (event.id === id ? { ...event, params } : event)) };
}

export const newScreen = (id: string, name: string): ScreenElement => ({
  id,
  name,
  kind: "screen",
  route: routeFor(name),
  access: "anyone",
  inputs: [],
  outputs: [],
  locals: [],
  handlers: {},
  widgets: [],
});

export const newBlock = (id: string, name: string): BlockElement => ({
  id,
  name,
  kind: "block",
  inputs: [],
  outputs: [],
  locals: [],
  handlers: {},
  widgets: [],
  events: [],
});
