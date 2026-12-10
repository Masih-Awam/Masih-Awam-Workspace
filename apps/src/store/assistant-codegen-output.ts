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
  return [`[Codegen error] ${name}: ${text.slice(0, GENERIC_LIMIT)}`];
}
