/**
 * The one grammar for a screen's address, shared by the editor check, the compiler step, navigation, the
 * simulator and the preview. The generated app carries a byte-for-byte equivalent in its runtime
 * (backend/internal/codegen/react/runtime/route.ts), which a Go test keeps in step.
 *
 *   route   = "/" | ("/" segment { "/" segment })
 *   segment = static | ":" name
 *   static  = letters, digits, "-" or "_"
 *   name    = a letter or "_", then letters, digits or "_"
 *
 * A ":name" segment is a path parameter. It must be the name of one of the screen's inputs, so its type is
 * the input's type, and it is always required.
 */

/** The data types an address can carry. Others (binary data, structures, lists) have no text form. */
export const ROUTE_PARAM_TYPES: readonly string[] = [
  "text",
  "integer",
  "longInteger",
  "decimal",
  "currency",
  "boolean",
  "date",
  "time",
  "dateTime",
  "email",
  "phoneNumber",
  "identifier",
];

/** The version of this grammar, published in the capability catalog so unsupported contracts fail before generation. */
export const ROUTE_GRAMMAR_VERSION = 1;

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
  if (text === "") return "is empty";
  switch (dataType) {
    case "integer": {
      if (!/^-?\d+$/.test(text)) return "is not a whole number";
      const n = Number(text);
      return Number.isInteger(n) && Math.abs(n) <= 2147483647 ? null : "is outside the supported integer range";
    }
    case "longInteger": {
      if (!/^-?\d+$/.test(text)) return "is not a whole number";
      return Number.isSafeInteger(Number(text)) ? null : "is outside the range a long integer can carry exactly";
    }
    case "decimal":
    case "currency":
      return /^-?\d+(\.\d+)?$/.test(text) && Number.isFinite(Number(text)) ? null : "is not a number";
    case "boolean":
      return text === "true" || text === "false" ? null : 'is not "true" or "false"';
    case "date": {
      const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(text);
      if (!m) return "is not a date (YYYY-MM-DD)";
      const d = new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])));
      return d.getUTCFullYear() === Number(m[1]) && d.getUTCMonth() === Number(m[2]) - 1 && d.getUTCDate() === Number(m[3]) ? null : "is not a real calendar date";
    }
    case "time":
      return /^([01]\d|2[0-3]):[0-5]\d(:[0-5]\d)?$/.test(text) ? null : "is not a time (HH:MM or HH:MM:SS)";
    case "dateTime":
      return /^\d{4}-\d{2}-\d{2}T([01]\d|2[0-3]):[0-5]\d(:[0-5]\d(\.\d+)?)?(Z|[+-]\d{2}:\d{2})?$/.test(text) && !Number.isNaN(Date.parse(text)) ? null : "is not a date and time (ISO 8601)";
    case "email":
      return /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(text) && text.length <= 254 ? null : "is not an email address";
    case "phoneNumber":
      return /^\+?[0-9][0-9 ()-]{2,30}$/.test(text) ? null : "is not a phone number";
    case "identifier":
    case "text":
      return text.length <= 512 ? null : "is too long";
    default:
      return `has a type (${dataType}) an address cannot carry`;
  }
}

/** The value an address text stands for, once checked against the input's type. */
export function decodeRouteValue(dataType: string, text: string): unknown {
  switch (dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency":
      return Number(text); // routeValueProblem has already refused anything a Number cannot carry exactly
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

/** The addresses of a screen's parameters that do not name one of its inputs, or whose input cannot be carried. */
export function routeParamProblems(route: string, inputs: readonly { name: string; dataType: string }[]): string[] {
  const problems: string[] = [];
  for (const param of routeParams(route)) {
    const input = inputs.find((entry) => entry.name === param.name);
    if (!input) problems.push(`has the path parameter ":${param.name}" but no input of that name; add an input "${param.name}" to carry it.`);
    else if (!ROUTE_PARAM_TYPES.includes(input.dataType)) problems.push(`has the path parameter ":${param.name}", whose input is a ${input.dataType}; an address carries only basic types.`);
  }
  return problems;
}

/** The routes of a list in which two can match the same path, as pairs. */
export function collidingRoutes(routes: readonly string[]): [string, string][] {
  const pairs: [string, string][] = [];
  for (let i = 0; i < routes.length; i++) for (let j = i + 1; j < routes.length; j++) if (routesCollide(routes[i], routes[j])) pairs.push([routes[i], routes[j]]);
  return pairs;
}
