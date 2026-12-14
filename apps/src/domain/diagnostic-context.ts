import { parseTestFailure } from "./diagnostic-issues";
import type { Project } from "./project";

const MAX_CONDITIONS = 4;
const MAX_VARIABLES = 4;
const MAX_TEXT = 140;

const cut = (text: string, max: number): string => (text.length > max ? `${text.slice(0, max - 1)}…` : text);
const escapeRegExp = (text: string): string => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/**
 * A failing test's message with what is needed to see why: the decisions the action under test makes and the mock data it
 * reads. "Expected X, got nothing" with the branch it took is still a guess; with the condition and the data it is not.
 * Only used for an issue that has already been tried and not fixed, so the usual messages stay short.
 */
export function issueWithContext(issue: string, project: Project | undefined): string {
  const suiteName = parseTestFailure(issue)?.suite;
  if (!suiteName || !project) return issue;
  const suite = project.elements.find((e) => e.kind === "testSuite" && e.name === suiteName) as { targetId?: string } | undefined;
  const target = project.elements.find((e) => e.id === suite?.targetId) as { name: string; nodes?: { name: string; type: string; props?: Record<string, unknown> }[] } | undefined;
  if (!target?.nodes) return issue;

  const conditions = target.nodes
    .filter((n) => n.type === "if" && typeof n.props?.condition === "string")
    .slice(0, MAX_CONDITIONS)
    .map((n) => `${n.name}: ${cut(String(n.props!.condition), MAX_TEXT)}`);
  const code = JSON.stringify(target.nodes);
  const reads = project.elements
    .filter((e) => (e.kind === "clientVariable" || e.kind === "sessionVariable") && new RegExp(`\\b${escapeRegExp(e.name)}\\b`).test(code))
    .slice(0, MAX_VARIABLES)
    .map((e) => `${e.name} = ${cut(String((e as { value?: unknown }).value ?? ""), MAX_TEXT)}`);

  const parts = [
    conditions.length > 0 ? `decides on ${conditions.join("; ")}` : "",
    reads.length > 0 ? `reads ${reads.join("; ")}` : "",
  ].filter(Boolean);
  return parts.length > 0 ? `${issue} [action ${target.name} ${parts.join(". ")}]` : issue;
}
