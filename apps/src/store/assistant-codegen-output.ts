/** Turns the raw output of one failed build-verification step into diagnostics the model can act on. */

const ANSI = new RegExp(`${String.fromCharCode(27)}\\[[0-9;]*m`, "g");
const GENERATED_IDS = /\[(?:suite|case):[0-9a-f-]{36}\]\s*/gi;
const FAIL_HEADER = /^\s*FAIL\s+(.+?)\s*$/;
const ERROR_LINE = /^\s*((?:[A-Za-z]*Error)(?:\s*\[[^\]]*\])?:.*)$/;
const LOCATION = /^\s*❯\s+(?:[\w$.]+\s+)?(\S+:\d+(?::\d+)?)\s*$/;

const GENERIC_LIMIT = 320;
const FAILURE_LIMIT = 380;
const MAX_FAILURES = 8;

/** Vitest prints the whole passing tree before the failures, so the head of its output says nothing about what broke. */
export function failedVitestTests(output: string): string[] {
  const lines = output.replace(ANSI, "").split("\n");
  const failures: string[] = [];
  for (let i = 0; i < lines.length; i += 1) {
    const header = FAIL_HEADER.exec(lines[i] ?? "");
    if (!header) continue;
    let message = "";
    let location = "";
    for (let j = i + 1; j < lines.length && !FAIL_HEADER.test(lines[j] ?? ""); j += 1) {
      const line = lines[j] ?? "";
      if (!message) message = ERROR_LINE.exec(line)?.[1]?.trim() ?? "";
      if (!location) location = LOCATION.exec(line)?.[1] ?? "";
      if (message && location) break;
    }
    const title = (header[1] ?? "").replace(GENERATED_IDS, "");
    failures.push(`${title}${message ? `: ${message}` : ""}${location ? ` (at ${location})` : ""}`.slice(0, FAILURE_LIMIT));
  }
  return [...new Set(failures)];
}

const BIOME_HEADER = /^(\S+?)(?::(\d+):(\d+))?\s+((?:lint|assist|format|parse|organizeImports)\S*)\s.*━{3,}\s*$/;
const BIOME_SEVERITY = /^\s*([×!i])\s+(.*\S)\s*$/;
const MAX_BIOME_ERRORS = 6;

/**
 * The errors of a Biome run, one line each. Biome lists its diagnostics by file, informational ones included, and a notice
 * about its own configuration may come first, so the head of its output often says nothing about what failed: the errors
 * (marked with a cross) are picked out, with their file, line and rule. Empty when the output has none to pick.
 */
export function biomeErrors(output: string): string[] {
  const lines = output.replace(ANSI, "").split("\n");
  const errors: string[] = [];
  for (let i = 0; i < lines.length; i += 1) {
    const header = BIOME_HEADER.exec(lines[i] ?? "");
    if (!header) continue;
    let severity = "";
    let message = "";
    for (let j = i + 1; j < lines.length && !BIOME_HEADER.test(lines[j] ?? ""); j += 1) {
      const found = BIOME_SEVERITY.exec(lines[j] ?? "");
      if (found) {
        severity = found[1] ?? "";
        message = found[2] ?? "";
        break;
      }
    }
    if (severity !== "×") continue;
    const where = header[2] ? `${header[1]}:${header[2]}:${header[3]}` : (header[1] ?? "");
    errors.push(`${where} ${header[4]}: ${message}`.slice(0, FAILURE_LIMIT));
  }
  return [...new Set(errors)];
}

/** One `[Codegen error]` line per actionable failure of a step. Plain steps keep the head of their output as before. */
export function codegenStepIssues(name: string, output: string | undefined): string[] {
  const text = (output ?? "Failed").trim();
  if (/vitest/i.test(name)) {
    const failures = failedVitestTests(text);
    if (failures.length > 0) {
      const shown = failures.slice(0, MAX_FAILURES).map((f) => `[Codegen error] ${name}: ${f}`);
      const hidden = failures.length - shown.length;
      return hidden > 0 ? [...shown, `[Codegen error] ${name}: ${hidden} more failing test(s) not listed.`] : shown;
    }
    // A crash before any test ran (import error, config error) ends the output, so keep the tail.
    return [`[Codegen error] ${name}: ${text.replace(ANSI, "").slice(-GENERIC_LIMIT)}`];
  }
  if (/biome/i.test(name)) {
    const errors = biomeErrors(text);
    if (errors.length > 0) return errors.slice(0, MAX_BIOME_ERRORS).map((e) => `[Codegen error] ${name}: ${e}`);
  }
  return [`[Codegen error] ${name}: ${text.slice(0, GENERIC_LIMIT)}`];
}
