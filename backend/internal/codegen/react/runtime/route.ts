/**
 * Address grammar of the generated app. Kept in step with apps/src/domain/route-path.ts (the editor's copy);
 * a parity test runs the same vectors through both.
 */

const STATIC_SEGMENT = /^[A-Za-z0-9\-_]+$/;
const PARAM_SEGMENT = /^:([A-Za-z_][A-Za-z0-9_]*)$/;

export interface RouteParam {
  name: string;
  /** Position among the segments, from 0. */
  index: number;
}

function segmentsOf(route: string): string[] {
  return route === "/" ? [] : route.slice(1).split("/");
}

/** What is wrong with the grammar of an address (not with its inputs). Null when nothing is. */
export function routeGrammarProblem(route: string): string | null {
  if (!route.startsWith("/")) return 'needs an address that starts with "/".';
  if (route.length > 1 && route.endsWith("/")) return 'cannot end with "/".';
  if (route.includes("//")) return 'cannot have "//" in it.';
  const names = new Set<string>();
  for (const segment of segmentsOf(route)) {
    const param = PARAM_SEGMENT.exec(segment);
    if (param) {
      const key = param[1].toLowerCase();
      if (names.has(key)) return `uses the path parameter ":${param[1]}" twice.`;
      names.add(key);
    } else if (!STATIC_SEGMENT.test(segment)) {
      return 'needs an address that starts with "/" and uses letters, digits, "-" and "_" in each part, with ":name" for a path parameter.';
    }
  }
  return null;
}

/** The path parameters of an address, in order. */
export function routeParams(route: string): RouteParam[] {
  return segmentsOf(route).flatMap((segment, index) => {
    const param = PARAM_SEGMENT.exec(segment);
    return param ? [{ name: param[1], index }] : [];
  });
}

export function isDynamicRoute(route: string): boolean {
  return routeParams(route).length > 0;
}

/** The shape of an address with every parameter name erased, lower case: two addresses with one shape collide. */
export function routeShape(route: string): string {
  return segmentsOf(route)
    .map((segment) => (PARAM_SEGMENT.test(segment) ? ":" : segment.toLowerCase()))
    .join("/");
}

/** Whether two addresses can both match the same path. */
export function routesCollide(a: string, b: string): boolean {
  return routeShape(a) === routeShape(b);
}

/** How a param's input type is written and read in an address. Null when the type cannot be carried. */
export function routeValueProblem(dataType: string, text: string): string | null {
  switch (dataType) {
    case "integer":
    case "longInteger":
      return /^-?\d+$/.test(text) ? null : "is not a whole number";
    case "decimal":
    case "currency":
      return /^-?\d+(\.\d+)?$/.test(text) ? null : "is not a number";
    case "boolean":
      return text === "true" || text === "false" ? null : 'is not "true" or "false"';
    case "date":
      return /^\d{4}-\d{2}-\d{2}$/.test(text) ? null : "is not a date (YYYY-MM-DD)";
    case "email":
      return /^[^@\s]+@[^@\s]+$/.test(text) ? null : "is not an email address";
    default:
      return text === "" ? "is empty" : null;
  }
}

/** The value an address text stands for, once checked against the input's type. */
export function decodeRouteValue(dataType: string, text: string): unknown {
  switch (dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency":
      return Number(text);
    case "boolean":
      return text === "true";
    default:
      return text;
  }
}

/** One or no route of the list matches the path: static segments beat parameters, left to right. */
export function matchRoute(routes: readonly string[], path: string): { route: string; params: Record<string, string> } | null {
  const given = path === "/" || path === "" ? [] : path.replace(/^\//, "").split("/");
  let best: { route: string; params: Record<string, string>; score: number[] } | null = null;
  for (const route of routes) {
    const parts = segmentsOf(route);
    if (parts.length !== given.length) continue;
    const params: Record<string, string> = {};
    const score: number[] = [];
    let matches = true;
    for (let i = 0; i < parts.length && matches; i++) {
      const param = PARAM_SEGMENT.exec(parts[i]);
      if (param) {
        try {
          const text = decodeURIComponent(given[i]);
          if (text === "") matches = false;
          params[param[1]] = text;
        } catch {
          matches = false;
        }
        score.push(0);
      } else if (parts[i].toLowerCase() === given[i].toLowerCase()) score.push(1);
      else matches = false;
    }
    if (!matches) continue;
    if (!best || compareScores(score, best.score) > 0) best = { route, params, score };
  }
  return best ? { route: best.route, params: best.params } : null;
}

function compareScores(a: number[], b: number[]): number {
  for (let i = 0; i < Math.min(a.length, b.length); i++) if (a[i] !== b[i]) return a[i] - b[i];
  return 0;
}

/** Builds the path of an address from the values of its parameters. Throws when one is missing or empty. */
export function buildPath(route: string, values: Readonly<Record<string, unknown>>): string {
  if (route === "/") return "/";
  const parts = segmentsOf(route).map((segment) => {
    const param = PARAM_SEGMENT.exec(segment);
    if (!param) return segment;
    const value = values[param[1]];
    if (value === undefined || value === null || String(value) === "") throw new Error(`The address ${route} needs a value for ":${param[1]}".`);
    return encodeURIComponent(String(value));
  });
  return `/${parts.join("/")}`;
}

