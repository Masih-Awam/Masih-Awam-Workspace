/**
 * Evaluates the expressions of a flow while it runs in the Debugger. It reads what the expression editor
 * offers: text in "double" or 'single' quotes, numbers, True and False, names with fields (Created.id),
 * the operators + - * / = <> < > <= >= and or not, parentheses, and the built-in functions.
 */

export type Scope = ReadonlyMap<string, unknown>;

type Token = { kind: "number" | "string" | "name" | "op" | "open" | "close" | "comma"; text: string };

const WORD_OPERATORS = new Set(["and", "or", "not"]);

function tokenize(source: string): Token[] {
  const tokens: Token[] = [];
  let i = 0;
  while (i < source.length) {
    const c = source[i];
    if (/\s/.test(c)) {
      i += 1;
    } else if (c === '"' || c === "'") {
      // A quote inside text is doubled: "say ""hi""".
      let text = "";
      i += 1;
      for (;;) {
        if (i >= source.length) throw new Error("Text is missing its closing quote.");
        if (source[i] === c) {
          if (source[i + 1] === c) {
            text += c;
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        text += source[i];
        i += 1;
      }
      tokens.push({ kind: "string", text });
    } else if (/[0-9]/.test(c)) {
      let j = i;
      while (j < source.length && /[0-9.]/.test(source[j])) j += 1;
      tokens.push({ kind: "number", text: source.slice(i, j) });
      i = j;
    } else if (/[A-Za-z_]/.test(c)) {
      let j = i;
      while (j < source.length && /[A-Za-z0-9_.]/.test(source[j])) j += 1;
      const text = source.slice(i, j).replace(/\.$/, "");
      tokens.push({ kind: WORD_OPERATORS.has(text.toLowerCase()) ? "op" : "name", text: WORD_OPERATORS.has(text.toLowerCase()) ? text.toLowerCase() : text });
      i += text.length;
    } else if (c === "(") {
      tokens.push({ kind: "open", text: c });
      i += 1;
    } else if (c === ")") {
      tokens.push({ kind: "close", text: c });
      i += 1;
    } else if (c === ",") {
      tokens.push({ kind: "comma", text: c });
      i += 1;
    } else {
      const two = source.slice(i, i + 2);
      if (["<>", "<=", ">="].includes(two)) {
        tokens.push({ kind: "op", text: two });
        i += 2;
      } else if ("+-*/=<>".includes(c)) {
        tokens.push({ kind: "op", text: c });
        i += 1;
      } else {
        throw new Error(`Unexpected "${c}".`);
      }
    }
  }
  return tokens;
}

const text = (value: unknown): string => (typeof value === "string" ? value : value === undefined || value === null ? "" : typeof value === "object" ? JSON.stringify(value) : String(value));
const num = (value: unknown): number => {
  const n = typeof value === "number" ? value : Number(value);
  if (Number.isNaN(n)) throw new Error(`"${text(value)}" is not a number.`);
  return n;
};

const FUNCTIONS: Record<string, (...args: unknown[]) => unknown> = {
  Length: (value) => (Array.isArray(value) ? value.length : text(value).length),
  ListAppend: (list, item) => [...(Array.isArray(list) ? list : []), item],
  ListRemoveAt: (list, index) => (Array.isArray(list) ? list.filter((_, i) => i !== Math.trunc(num(index))) : []),
  ListSetAt: (list, index, item) => {
    if (!Array.isArray(list)) return [];
    const idx = Math.trunc(num(index));
    return list.map((entry, i) => (i === idx ? item : entry));
  },
  ListFind: (list, keyField, keyValue) => {
    if (!Array.isArray(list)) return {};
    const k = text(keyField);
    const v = text(keyValue);
    return list.find((entry) => entry && typeof entry === "object" && text((entry as Record<string, unknown>)[k]) === v) ?? {};
  },
  ListGetField: (list, keyField, keyValue, field) => {
    if (!Array.isArray(list)) return "";
    const k = text(keyField);
    const v = text(keyValue);
    const f = text(field);
    const found = list.find((entry) => entry && typeof entry === "object" && text((entry as Record<string, unknown>)[k]) === v) as Record<string, unknown> | undefined;
    const val = found ? found[f] : undefined;
    return val === undefined || val === null ? "" : val;
  },
  ListUpdateWhere: (list, keyField, keyValue, field, value) => {
    if (!Array.isArray(list)) return [];
    const k = text(keyField);
    const v = text(keyValue);
    const f = text(field);
    return list.map((entry) =>
      entry && typeof entry === "object" && text((entry as Record<string, unknown>)[k]) === v
        ? { ...(entry as Record<string, unknown>), [f]: value }
        : entry,
    );
  },
  Substr: (value, start, length) => text(value).substr(num(start), num(length)),
  Index: (value, search) => text(value).indexOf(text(search)),
  Trim: (value) => text(value).trim(),
  ToUpper: (value) => text(value).toUpperCase(),
  ToLower: (value) => text(value).toLowerCase(),
  Replace: (value, find, replacement) => text(value).split(text(find)).join(text(replacement)),
  Abs: (value) => Math.abs(num(value)),
  Round: (value, decimals) => Number(num(value).toFixed(num(decimals))),
  Floor: (value) => Math.floor(num(value)),
  Min: (a, b) => Math.min(num(a), num(b)),
  Max: (a, b) => Math.max(num(a), num(b)),
  Mod: (a, b) => num(a) % num(b),
  CurrDateTime: () => new Date().toISOString(),
  CurrDate: () => new Date().toISOString().slice(0, 10),
  IntegerToText: (value) => String(Math.trunc(num(value))),
  TextToInteger: (value) => Math.trunc(num(value)),
  TextToDecimal: (value) => {
    const decimal = num(value);
    if (!Number.isFinite(decimal)) throw new Error("TextToDecimal requires a finite number.");
    return decimal;
  },
  DecimalToText: (value) => String(num(value)),
  BooleanToText: (value) => (value ? "True" : "False"),
  If: (condition, whenTrue, whenFalse) => (condition ? whenTrue : whenFalse),
  IsEmail: (value) => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(text(value)),
  NullIdentifier: () => "",
};

/** Reads Created.id from the scope: the longest known name first, then the fields under it. */
function lookup(scope: Scope, path: string): unknown {
  const parts = path.split(".");
  for (let take = parts.length; take >= 1; take -= 1) {
    const root = parts.slice(0, take).join(".");
    if (!scope.has(root)) continue;
    let value = scope.get(root);
    for (const part of parts.slice(take)) {
      if (typeof value !== "object" || value === null) throw new Error(`${path} has no field "${part}".`);
      const key = Object.keys(value).find((entry) => entry === part) ?? Object.keys(value).find((entry) => entry.toLowerCase() === part.toLowerCase());
      if (key === undefined) throw new Error(`${path} has no field "${part}".`);
      value = (value as Record<string, unknown>)[key];
    }
    return value;
  }
  throw new Error(`"${parts[0]}" is not a variable, parameter or node result here.`);
}

export function evaluate(source: string, scope: Scope): unknown {
  const tokens = tokenize(source);
  let at = 0;
  const peek = () => tokens[at];
  const next = () => tokens[at++];
  const isOp = (...ops: string[]) => peek()?.kind === "op" && ops.includes(peek().text);

  const parseOr = (): unknown => {
    let left = parseAnd();
    while (isOp("or")) {
      next();
      const right = parseAnd();
      left = Boolean(left) || Boolean(right);
    }
    return left;
  };
  const parseAnd = (): unknown => {
    let left = parseNot();
    while (isOp("and")) {
      next();
      const right = parseNot();
      left = Boolean(left) && Boolean(right);
    }
    return left;
  };
  const parseNot = (): unknown => {
    if (isOp("not")) {
      next();
      return !parseNot();
    }
    return parseCompare();
  };
  const parseCompare = (): unknown => {
    const left = parseAdd();
    if (!isOp("=", "<>", "<", ">", "<=", ">=")) return left;
    const op = next().text;
    const right = parseAdd();
    const numeric = typeof left === "number" && typeof right === "number";
    switch (op) {
      case "=":
        return left === right;
      case "<>":
        return left !== right;
      case "<":
        return numeric ? left < right : text(left) < text(right);
      case ">":
        return numeric ? left > right : text(left) > text(right);
      case "<=":
        return numeric ? left <= right : text(left) <= text(right);
      default:
        return numeric ? left >= right : text(left) >= text(right);
    }
  };
  const parseAdd = (): unknown => {
    let left = parseMul();
    while (isOp("+", "-")) {
      const op = next().text;
      const right = parseMul();
      if (op === "+") left = typeof left === "number" && typeof right === "number" ? left + right : text(left) + text(right);
      else left = num(left) - num(right);
    }
    return left;
  };
  const parseMul = (): unknown => {
    let left = parseUnary();
    while (isOp("*", "/")) {
      const op = next().text;
      const right = parseUnary();
      if (op === "*") left = num(left) * num(right);
      else if (num(right) === 0) throw new Error("Cannot divide by zero.");
      else left = num(left) / num(right);
    }
    return left;
  };
  const parseUnary = (): unknown => {
    if (isOp("-")) {
      next();
      return -num(parseUnary());
    }
    return parsePrimary();
  };
  const parsePrimary = (): unknown => {
    const token = next();
    if (!token) throw new Error("The expression ends too soon.");
    if (token.kind === "number") return Number(token.text);
    if (token.kind === "string") return token.text;
    if (token.kind === "open") {
      const value = parseOr();
      if (next()?.kind !== "close") throw new Error('A ")" is missing.');
      return value;
    }
    if (token.kind === "name") {
      if (token.text === "True" || token.text === "true") return true;
      if (token.text === "False" || token.text === "false") return false;
      if (peek()?.kind === "open") {
        next();
        const args: unknown[] = [];
        if (peek()?.kind !== "close") {
          for (;;) {
            args.push(parseOr());
            if (peek()?.kind === "comma") next();
            else break;
          }
        }
        if (next()?.kind !== "close") throw new Error(`The call to ${token.text} is missing its ")".`);
        const fn = Object.hasOwn(FUNCTIONS, token.text) ? FUNCTIONS[token.text] : undefined;
        if (!fn) throw new Error(`${token.text}() is not a function that can run here.`);
        return fn(...args);
      }
      return lookup(scope, token.text);
    }
    throw new Error(`Unexpected "${token.text}".`);
  };

  if (tokens.length === 0) return "";
  const value = parseOr();
  if (at < tokens.length) throw new Error(`Unexpected "${tokens[at].text}".`);
  return value;
}

/**
 * What is wrong with an expression's shape, found without running it: text with no closing quote, a character
 * that does not belong, brackets that do not pair, or a function that does not exist. Null when none of these.
 * What a name refers to is only known when the flow runs, so it is not checked here.
 */
export function expressionProblem(source: string): string | null {
  let tokens: Token[];
  try {
    tokens = tokenize(source);
  } catch (error) {
    return error instanceof Error ? error.message : String(error);
  }
  let open = 0;
  for (const [index, token] of tokens.entries()) {
    if (token.kind === "open") open += 1;
    if (token.kind === "close" && --open < 0) return 'A ")" has no "(" before it.';
    if (token.kind === "name" && tokens[index + 1]?.kind === "open" && !Object.hasOwn(FUNCTIONS, token.text)) {
      return `${token.text}() is not a function.`;
    }
  }
  return open > 0 ? 'A ")" is missing.' : null;
}

/** An expression as text, for a log line or a request body: a structure or list becomes JSON. */
export function asText(value: unknown): string {
  return text(value);
}

/** Whether a condition holds. Only a real False, zero, or nothing is false. */
export function truthy(value: unknown): boolean {
  return value !== false && value !== 0 && value !== "" && value !== null && value !== undefined;
}

/** Wraps a plain string as a double-quoted expression literal (`"..."` with `""` escaping). Empty stays `""`. */
export function quoteLiteral(value: string): string {
  if (value === "") return "";
  return `"${value.replace(/"/g, '""')}"`;
}

/**
 * Extracts the plain text from a single quoted string literal expression (`"..."` or `'...'`).
 * Returns `""` for empty input, or `null` if the source is a non-literal expression (e.g. `User.name`).
 */
export function unquoteLiteral(source: string): string | null {
  if (!source.trim()) return "";
  try {
    const tokens = tokenize(source);
    if (tokens.length === 0) return "";
    if (tokens.length === 1 && tokens[0].kind === "string") return tokens[0].text;
    return null;
  } catch {
    return null;
  }
}

/** Widget prop keys that hold OutSystems-style expressions for text or numeric values. */
export const EXPRESSION_TEXT_KEYS: ReadonlySet<string> = new Set([
  "text",
  "label",
  "title",
  "subtitle",
  "coverTitle",
  "coverSubtitle",
  "description",
  "placeholder",
  "confirmLabel",
  "confirmPlaceholder",
  "emptyText",
  "alt",
  "fallback",
  "badge",
  "primaryLabel",
  "secondaryLabel",
  "triggerLabel",
  "name",
  "email",
  "role",
  "ariaLabel",
  "icon",
  "min",
  "max",
  "length",
  "minLength",
  "labelField",
  "valueField",
  "page",
  "totalPages",
]);

/** Whether a widget prop key holds an expression-evaluated text/numeric property. */
export function isExpressionTextKey(key: string, widgetType: string): boolean {
  return EXPRESSION_TEXT_KEYS.has(key) || (widgetType !== "expression" && key === "value");
}

/** Choice/boolean widget props that stay literal by default, but evaluate when written as an expression (`If(...)`, comparisons, quotes). */
export const DYNAMIC_CHOICE_KEYS: ReadonlySet<string> = new Set([
  "variant",
  "size",
  "status",
  "disabled",
  "loading",
  "invalid",
  "pressed",
  "checked",
]);

const NUMERIC_LITERAL = /^-?\d+(\.\d+)?$/;

/** Quotes plain string defaults in a widget prop map while preserving numbers and already-quoted literals. */
export function quoteWidgetTextProps(props: Readonly<Record<string, string>>, widgetType: string): Record<string, string> {
  const out: Record<string, string> = { ...props };
  for (const [key, val] of Object.entries(props)) {
    if (!isExpressionTextKey(key, widgetType) || val === "") continue;
    if (unquoteLiteral(val) === null && !NUMERIC_LITERAL.test(val.trim())) {
      out[key] = quoteLiteral(val);
    }
  }
  return out;
}

/**
 * Evaluates all expression-text props of a widget strictly via `evaluate(raw, scope)`.
 * Empty or invalid/failed expressions resolve to `""` (no literal fallback).
 * Choice/boolean props in `DYNAMIC_CHOICE_KEYS` evaluate when they look like expressions (`If(...)`, comparisons, quotes).
 */
export function resolveWidgetExpressionProps(props: Readonly<Record<string, string>>, widgetType: string, scope: Scope): Record<string, string> {
  const out: Record<string, string> = { ...props };
  for (const [key, raw] of Object.entries(props)) {
    if (isExpressionTextKey(key, widgetType)) {
      if (!raw.trim()) {
        out[key] = "";
        continue;
      }
      try {
        out[key] = text(evaluate(raw, scope));
      } catch {
        out[key] = "";
      }
    } else if (DYNAMIC_CHOICE_KEYS.has(key)) {
      const trimmed = raw.trim();
      if (!trimmed || (!/[()=<>]/.test(trimmed) && !/^["']/.test(trimmed))) continue;
      try {
        const val = evaluate(trimmed, scope);
        out[key] = typeof val === "boolean" ? (val ? "true" : "false") : text(val);
      } catch {
        // Keep literal fallback for invalid dynamic choice expressions.
      }
    }
  }
  return out;
}
