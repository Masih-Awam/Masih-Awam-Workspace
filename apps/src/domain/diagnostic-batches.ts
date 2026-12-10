import { parseTestFailure } from "./diagnostic-issues";
import type { Project } from "./project";

/** The most issues one pass hands the assistant. A group that belongs together is never split, so it can be a little over. */
export const MAX_BATCH_ISSUES = 8;

type Kind = "static" | "coverage" | "build" | "test";

function kindOf(issue: string): Kind {
  if (parseTestFailure(issue)) return "test";
  if (issue.startsWith("[Coverage error]")) return "coverage";
  if (/^\[(?:Codegen|Verification)\b/.test(issue)) return "build";
  return "static";
}

/** The actions each action runs, so what is called gets fixed before what calls it. */
function callees(project: Project): Map<string, Set<string>> {
  const calls = new Map<string, Set<string>>();
  for (const element of project.elements) {
    const nodes = (element as { nodes?: { props?: Record<string, unknown> }[] }).nodes;
    if (!nodes) continue;
    const called = new Set<string>();
    for (const node of nodes) if (typeof node.props?.actionId === "string") called.add(node.props.actionId);
    calls.set(element.id, called);
  }
  return calls;
}

/** How far down the calls an action reaches: 0 for one that calls nothing. */
function depthOf(id: string, calls: ReadonlyMap<string, ReadonlySet<string>>, seen = new Set<string>()): number {
  if (seen.has(id)) return 0;
  seen.add(id);
  let deepest = -1;
  for (const callee of calls.get(id) ?? []) deepest = Math.max(deepest, depthOf(callee, calls, seen));
  seen.delete(id);
  return deepest + 1;
}

/** Test failures grouped so that what interacts is fixed together and what does not is fixed in turn, callees first, screens last. */
function testGroups(issues: readonly string[], project: Project | undefined): string[][] {
  const calls = project ? callees(project) : new Map<string, Set<string>>();
  const parent = new Map<string, string>();
  const find = (id: string): string => {
    let root = parent.get(id) ?? id;
    while ((parent.get(root) ?? root) !== root) root = parent.get(root)!;
    parent.set(id, root);
    return root;
  };
  const join = (a: string, b: string) => parent.set(find(a), find(b));
  for (const [caller, called] of calls) for (const callee of called) join(caller, callee);

  const targetOf = (suiteName: string): string => {
    const suite = project?.elements.find((e) => e.kind === "testSuite" && e.name === suiteName) as { targetId?: string } | undefined;
    return suite?.targetId ?? `suite:${suiteName}`;
  };
  const groups = new Map<string, { issues: string[]; depth: number; screen: boolean }>();
  for (const issue of issues) {
    const target = targetOf(parseTestFailure(issue)!.suite);
    const root = find(target);
    const group = groups.get(root) ?? { issues: [], depth: Number.POSITIVE_INFINITY, screen: false };
    group.issues.push(issue);
    group.depth = Math.min(group.depth, depthOf(target, calls));
    group.screen ||= project?.elements.find((e) => e.id === target)?.kind === "screen";
    groups.set(root, group);
  }
  return [...groups.values()].sort((a, b) => Number(a.screen) - Number(b.screen) || a.depth - b.depth).map((g) => g.issues);
}

/**
 * The next small piece of work for the assistant out of everything that is wrong. What the rest depends on comes first: the
 * model's own checks, then missing tests, then lint and type errors (tests cannot be trusted while the code does not compile),
 * then failing unit tests. Failing tests that interact (an action and what it runs) stay together; unrelated ones share a pass
 * only while it stays small. The rest waits for a later pass, after the whole project has been checked again.
 */
export function nextFixBatch(issues: readonly string[], project: Project | undefined): string[] {
  for (const kind of ["static", "coverage", "build", "test"] as const) {
    const ofKind = issues.filter((issue) => kindOf(issue) === kind);
    if (ofKind.length === 0) continue;
    if (kind !== "test") return ofKind.slice(0, MAX_BATCH_ISSUES * 2);
    const batch: string[] = [];
    for (const group of testGroups(ofKind, project)) {
      if (batch.length > 0 && batch.length + group.length > MAX_BATCH_ISSUES) break;
      batch.push(...group);
    }
    return batch;
  }
  return [];
}
