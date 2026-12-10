import { decodeRouteValue, matchRoute, routeValueProblem } from "./route";
import type { Model } from "./types";

export interface Located {
  screen: Model["screens"][number] | undefined;
  /** What the path parameters carry, decoded to the type of the input of that name. */
  params: Record<string, unknown>;
  /** Why the address cannot be shown, when it names a screen but its parameters are not valid. */
  problem: string | null;
}

/** The screen an address stands for. Static parts beat parameters; a parameter is checked against its input's type. */
export function locate(model: Model, path: string): Located {
  // No address at all is the app's entry: the "/" screen, or the first screen. Any other address that matches nothing is not found,
  // never a different screen.
  if (path === "") return { screen: model.screens.find((screen) => screen.route === "/") ?? model.screens[0], params: {}, problem: null };
  const hit = matchRoute(model.screens.map((screen) => screen.route), path);
  if (!hit) return { screen: undefined, params: {}, problem: `No screen has the address ${path}.` };
  const screen = model.screens.find((entry) => entry.route === hit.route);
  const params: Record<string, unknown> = {};
  for (const [name, text] of Object.entries(hit.params)) {
    const input = screen?.inputs.find((entry) => entry.name === name);
    if (!input) return { screen, params, problem: `The address ${path} has ":${name}" but ${screen?.name ?? "the screen"} has no such input.` };
    const bad = routeValueProblem(input.dataType, text);
    if (bad) return { screen, params, problem: `The value of "${name}" in ${path} ${bad}.` };
    params[name] = decodeRouteValue(input.dataType, text);
  }
  return { screen, params, problem: null };
}
