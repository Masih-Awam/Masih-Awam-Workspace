import {
  mergeModels,
  streamingScreenName,
  uiuxScreenIssues,
  type ApprovalStatus,
  type AssistantAction,
  type AssistantMessage,
  type AssistantStatus,
  type ChatAttachment,
  type ComposerMode,
  type Conversation,
  type ParsedScreen,
  type Spec,
  type SpecPhase } from "@/domain/assistant";
import { uploadProjectAsset } from "@/adapters/assets-api";
import { runCodegenApi } from "@/adapters/codegen-api";
import { renderPrototypeBody } from "@/adapters/prototype-render";
import { computeProjectCoverage } from "@/domain/coverage";
import { compileFrontendModel } from "@/domain/frontend-model";
import { fontStylesheetsOf, prototypeStylesOf } from "@/domain/frontend-screens";
import { composeUiuxHtml } from "@/domain/uiux-shell";
import { widgetsFromHtml } from "@/domain/html-to-widgets";
import type { AssetElement, ModelElement, ScreenElement, TestSuiteElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { approvedActionScopeIssues, approvedRouteScopeIssues } from "./assistant-scope";
import { discardExactCandidate, loadRetainedModel, retainRejectedCandidate, serverRevisionOf, type CandidateRef, type CandidateScope } from "./assistant-candidate";
import { compileBackendModel, type BackendModelSpec } from "@/domain/backend-model";
import {
  computeCandidateHash,
  detectCompiledSecurityDiff,
  validateAiModelBeforeApply,
  validateUiuxCandidate,
} from "@/domain/ai-model-guard";
import { runTestSuite, type TestSuiteResult } from "@/domain/test-runner";
import { validateProject } from "@/domain/validate";
import { useProjectsStore } from "@/store/projects-store";
import { createPendingAssetCollector, extractAndUploadModelAssets } from "@/store/assistant-asset-extract";

export function trueChangeIssues(project: Project, allProjects: readonly Project[]): string[] {
  if (project.kind === "uiux") return [];
  const issues = validateProject(project, allProjects);
  const errors = issues.filter((i) => i.severity === "error");
  const warnings = issues.filter((i) => i.severity !== "error");
  return [...errors, ...warnings].slice(0, 50).map((i) => `[TrueChange ${i.severity}] ${i.message}`);
}

/** Collects deduplicated errors and warnings (errors first) for a project, capped for wire transport. */
export function collectProjectIssues(projectId: string, appliedProblems: readonly string[] = []): string[] {
  const latestProjects = useProjectsStore.getState().projects;
  const targetProject = latestProjects.find((p) => p.id === projectId);
  const raw = [
    ...appliedProblems,
    ...(targetProject
      ? targetProject.kind === "uiux"
        ? uiuxScreenIssues(targetProject, latestProjects)
        : trueChangeIssues(targetProject, latestProjects)
      : []),
  ];
  const seen = new Set<string>();
  const errors: string[] = [];
  const warnings: string[] = [];
  for (const item of raw) {
    const trimmed = item.trim().slice(0, 400);
    if (!trimmed || seen.has(trimmed)) continue;
    seen.add(trimmed);
    if (/\berror\b/i.test(trimmed)) errors.push(trimmed);
    else warnings.push(trimmed);
  }
  return [...errors, ...warnings].slice(0, 30);
}

/** Runs server-side codegen/linter/build verification for Frontend and Backend projects before reporting completion. */
export async function collectCodegenIssues(projectId: string): Promise<string[]> {
  const targetProject = useProjectsStore.getState().projects.find((p) => p.id === projectId);
  if (!targetProject || (targetProject.kind !== "frontend" && targetProject.kind !== "backend")) return [];
  const res = await runCodegenApi(projectId);
  if (!res.ok) {
    // An unsupported stack has nothing to verify (not applicable). A missing toolchain or an unreachable verifier means a
    // mandatory check could not run: that is "unverified", reported as a blocker, never as a pass.
    if (res.code === "unsupported_stack") return [];
    if (res.code === "toolchain_not_installed" || res.code === "network_error") {
      return [`[Codegen unavailable] Build verification could not run (${res.code}): ${res.message.slice(0, 300)}`];
    }
    return [`[Codegen error] ${res.message.slice(0, 380)}`];
  }
  if (res.artifact.ok) return [];
  const raw = res.artifact.steps
    .filter((step) => !step.ok)
    .map((step) => `[Codegen error] ${step.name}: ${(step.output ?? "Failed").trim().slice(0, 320)}`);
  if (raw.length === 0 && res.artifact.message?.trim()) {
    raw.push(`[Codegen error] ${res.artifact.message.trim().slice(0, 350)}`);
  }
  return [...new Set(raw)].slice(0, 10);
}

/** Runs all project Test Suites and enforces 100% pass rate + 100% target/node/branch coverage before completion. */
export async function collectTestAndCoverageIssues(projectId: string, approvedRoutes: string[] = [], approvedActions: string[] = []): Promise<string[]> {
  const allProjects = useProjectsStore.getState().projects;
  const targetProject = allProjects.find((p) => p.id === projectId);
  if (!targetProject || (targetProject.kind !== "frontend" && targetProject.kind !== "backend")) return [];

  const issues: string[] = [];
  issues.push(...approvedRouteScopeIssues(targetProject, approvedRoutes));
  const suites = targetProject.elements.filter((e): e is TestSuiteElement => e.kind === "testSuite");
  issues.push(...approvedActionScopeIssues(targetProject, approvedActions, suites));
  const results: Record<string, TestSuiteResult> = {};

  for (const suite of suites) {
    const res = await runTestSuite(targetProject, allProjects, suite);
    results[suite.id] = res;
    if (res.cases.length === 0) {
      issues.push(`[Coverage error] Suite "${suite.name}" has 0 test cases.`);
    } else if ((res.meaningfulAssertions ?? 0) === 0) {
      issues.push(`[Coverage error] Suite "${suite.name}" has 0 meaningful assertions (output, state, error, or DOM checks required).`);
    }
    for (const c of res.cases) {
      if (c.passed) continue;
      const failedMsgs = c.assertions
        .filter((a) => !a.passed)
        .map((a) => a.message)
        .join("; ");
      const detail = failedMsgs || c.outcome.errorMessage || "Failed";
      issues.push(`[Test error] Suite "${suite.name}" / Case "${c.caseName}": ${detail.slice(0, 260)}`);
    }
  }

  const report = computeProjectCoverage(targetProject, results);
  if (report.targets.total > 0 && !report.targets.exactPass) {
    const suiteKeys = new Set(suites.map((s) => `${s.layer}:${s.targetId}:${s.operationId ?? ""}`));
    const missingTargets: string[] = [];
    for (const el of targetProject.elements) {
      if (el.kind === "screen" && !suiteKeys.has(`interface:${el.id}:`)) {
        missingTargets.push(`screen "${el.name}" (layer: interface)`);
      } else if (
        (el.kind === "serverAction" || el.kind === "workflow" || el.kind === "clientAction") &&
        !suiteKeys.has(`logic:${el.id}:`)
      ) {
        missingTargets.push(`${el.kind} "${el.name}" (layer: logic)`);
      } else if (
        (el.kind === "repositoryAction" || el.kind === "externalService") &&
        !suiteKeys.has(`repository:${el.id}:`)
      ) {
        missingTargets.push(`${el.kind} "${el.name}" (layer: repository)`);
      } else if (el.kind === "exposedService") {
        for (const op of el.operations) {
          if (!suiteKeys.has(`handlers:${el.id}:${op.id}`)) {
            missingTargets.push(`${el.name}.${op.httpMethod} ${op.route} (layer: handlers)`);
          }
        }
      } else if (el.kind === "timer" && !suiteKeys.has(`handlers:${el.id}:`)) {
        missingTargets.push(`timer "${el.name}" (layer: handlers)`);
      }
    }
    issues.push(
      `[Coverage error] Target test coverage is ${report.targets.pct}% (${report.targets.covered}/${report.targets.total}) — 100% required. Add testSuites for: ${missingTargets.slice(0, 8).join(", ")}.`,
    );
  }

  if ((report.nodes.total > 0 && !report.nodes.exactPass) || (report.branches.total > 0 && !report.branches.exactPass)) {
    const uncoveredDetails: string[] = [];
    for (const suite of suites) {
      const cov = report.bySuiteId[suite.id];
      if (!cov) continue;
      if (cov.nodes.uncoveredNames.length > 0) {
        uncoveredDetails.push(`${suite.name} uncovered nodes: ${cov.nodes.uncoveredNames.slice(0, 4).join(", ")}`);
      }
      if (cov.branches.uncoveredLabels.length > 0) {
        uncoveredDetails.push(`${suite.name} uncovered branches: ${cov.branches.uncoveredLabels.slice(0, 4).join(", ")}`);
      }
    }
    const suffix = uncoveredDetails.length > 0 ? ` (${uncoveredDetails.slice(0, 4).join("; ")})` : "";
    issues.push(
      `[Coverage error] Flow coverage is nodes ${report.nodes.pct}% (${report.nodes.covered}/${report.nodes.total}) / branches ${report.branches.pct}% (${report.branches.covered}/${report.branches.total}) — 100% required${suffix}.`,
    );
  }

  return [...new Set(issues)].slice(0, 20);
}

export interface SelectedProject {
  id: string;
  name: string;
  kind?: string;
}

export interface PendingFrontendAssetPlan {
  model: Parameters<typeof compileFrontendModel>[0];
  prototypeWidgets: Map<string, Widget[]>;
  collector: ReturnType<typeof createPendingAssetCollector>;
  /** The exact retained candidate merged into this model; only it is resolved after the commit. */
  retained?: CandidateRef;
}

export interface StagedCompiledPayload {
  elements: ModelElement[];
  folders: NonNullable<Project["folders"]>;
  fontStylesheets?: string[];
  prototypeCss?: string;
  motionScript?: string;
}

export interface PendingModelApproval {
  screens: readonly ParsedScreen[];
  project: SelectedProject;
  uiuxShell: string | null;
  securityDiff: string[];
  candidateHash: string;
  baseRevision: string;
  stagedCompiled?: StagedCompiledPayload;
  frontendAssetPlan?: PendingFrontendAssetPlan;
}

export function toPendingApproval(
  screens: readonly ParsedScreen[],
  project: SelectedProject,
  uiuxShell: string | null | undefined,
  res: {
    securityDiff?: string[];
    candidateHash?: string;
    baseRevision?: string;
    stagedCompiled?: StagedCompiledPayload;
    frontendAssetPlan?: PendingFrontendAssetPlan;
  },
): PendingModelApproval {
  return {
    screens,
    project,
    uiuxShell: uiuxShell ?? null,
    securityDiff: res.securityDiff ?? [],
    candidateHash: res.candidateHash ?? "",
    baseRevision: res.baseRevision ?? "",
    ...(res.stagedCompiled ? { stagedCompiled: res.stagedCompiled } : {}),
    ...(res.frontendAssetPlan ? { frontendAssetPlan: res.frontendAssetPlan } : {}),
  };
}

export interface AssistantState {
  status: AssistantStatus | null;
  conversations: Conversation[];
  activeId: string | null;
  /** Active composer mode: ordinary chat or spec-driven planner (like Claude Code's mode toggle). */
  mode: ComposerMode;
  /** Optional Workspace project attached to the chat (write-locked once session starts); null means general/greenfield. */
  project: SelectedProject | null;
  /** Additional read-only reference projects whose snapshots & plan ledgers are shared with the assistant. */
  referenceProjects: SelectedProject[];
  messages: AssistantMessage[];
  /** The reply being streamed, shown until it is saved. */
  draft: string | null;
  /** Live progress label while waiting or using tools (e.g. "Searching the web..."). */
  activity: string | null;
  /** Recent distinct progress steps for the current turn. */
  activitySteps: string[];
  /** Live model reasoning summary while streaming. */
  thinking: string;
  sending: boolean;
  approvalStatus: ApprovalStatus;
  error: string | null;
  /** Why the last turn stopped because the image generator is unreachable; the person decides what to do next. */
  imageIssue: string | null;
  /** A planner chat's spec so far; null for other chats and before the first reply. */
  spec: Spec | null;
  /** Whether the floating assistant panel is expanded. */
  panelOpen: boolean;
  /** External prompt queued into the composer (e.g. copied UI annotations). */
  composerDraft: string | null;
  /** Draft text in the chat composer, preserved across tab/panel toggles. */
  composerInput: string;
  /** Last user message that failed before the server accepted the turn, for one-click retry. */
  lastFailedInput: string | null;
  /** Diagnostics that stopped a build; an explicit user action may send them for one scoped fix. */
  blockedIssues: string[];
  /** A retained candidate no longer matches the saved project; only an explicit discard lets work continue. */
  candidateStale: boolean;
  /** Pending security-sensitive model candidate awaiting explicit user confirmation. */
  pendingApproval: PendingModelApproval | null;
  approvePendingModel: () => Promise<void>;
  rejectPendingModel: () => void;
  loadStatus: () => Promise<void>;
  loadConversations: () => Promise<void>;
  open: (conversation: Conversation) => Promise<void>;
  startNew: () => void;
  setMode: (mode: ComposerMode) => void;
  setProject: (project: SelectedProject | null) => void;
  toggleReferenceProject: (project: SelectedProject) => void;
  setPanelOpen: (open: boolean) => void;
  setComposerDraft: (draft: string | null) => void;
  setComposerInput: (input: string) => void;
  sendExternalPrompt: (text: string, opts?: { autoSend?: boolean }) => Promise<void>;
  send: (content: string, action?: AssistantAction, validationIssues?: string[], attachments?: ChatAttachment[]) => Promise<void>;
  retryLastFailed: () => Promise<void>;
  /** Re-runs the stopped turn without the image generator. */
  continueWithoutImages: () => Promise<void>;
  /** Retries the stopped turn WITH the image generator after the user fixed Molab. */
  retryWithImages: () => Promise<void>;
  dismissImageIssue: () => void;
  applyScreens: (screens: readonly ParsedScreen[], uiuxShell?: string | null) => Promise<void>;
  stop: () => void;
  remove: (id: string) => Promise<void>;
  /** Approves the spec's current phase and asks the planner for the next one. */
  approve: () => Promise<void>;
  /** Resumes an already-approved build handoff without re-approving the spec. */
  resumeBuild: () => Promise<void>;
  /** Explicit, user-authorized single fix of the diagnostics that blocked the build (never automatic). */
  fixBlockedIssues: () => Promise<void>;
  /** Explicit, deterministic revalidation of the retained candidate through every gate, with no model call. */
  revalidateRetained: () => Promise<void>;
  /** Explicitly discards the stale retained candidate (never automatic). */
  discardStaleCandidate: () => Promise<void>;
  /** Saves inline user edits to one phase of the active spec. */
  saveSpec: (phase: SpecPhase, content: string) => Promise<boolean>;
  disconnect: () => Promise<void>;
}

export const message = (err: unknown) =>
  err instanceof Error && err.message ? err.message : "The assistant is not available right now.";

const ACTIVE_CONV_KEY = "mawam_active_conversation_id";
const ACTIVE_PROJ_KEY = "mawam_active_project";

export function saveActiveConversationId(id: string | null) {
  try {
    if (typeof window === "undefined" || !window.localStorage) return;
    if (id) window.localStorage.setItem(ACTIVE_CONV_KEY, id);
    else window.localStorage.removeItem(ACTIVE_CONV_KEY);
  } catch {
    /* ignore storage errors */
  }
}

export function readActiveConversationId(): string | null {
  try {
    if (typeof window === "undefined" || !window.localStorage) return null;
    return window.localStorage.getItem(ACTIVE_CONV_KEY);
  } catch {
    return null;
  }
}

export function saveActiveProject(project: SelectedProject | null) {
  try {
    if (typeof window === "undefined" || !window.localStorage) return;
    if (project) window.localStorage.setItem(ACTIVE_PROJ_KEY, JSON.stringify(project));
    else window.localStorage.removeItem(ACTIVE_PROJ_KEY);
  } catch {
    /* ignore storage errors */
  }
}

export function readActiveProject(): SelectedProject | null {
  try {
    if (typeof window === "undefined" || !window.localStorage) return null;
    const raw = window.localStorage.getItem(ACTIVE_PROJ_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<SelectedProject>;
    return parsed?.id && parsed?.name ? { id: parsed.id, name: parsed.name, kind: parsed.kind } : null;
  } catch {
    return null;
  }
}

export function pushActivityStep(prev: string[], label: string | null): string[] {
  if (!label) return prev;
  const base = label.replace(/\s+\(\d+s\)$/, "").trim();
  if (!base) return prev;
  const last = prev[prev.length - 1];
  if (last === base) return prev;
  return [...prev, base].slice(-4);
}

export function streamingActivityLabel(nextDraft: string, current: string | null): string {
  const writing = streamingScreenName(nextDraft);
  if (writing) return `Building screen: ${writing}...`;
  if (/<spec\b/i.test(nextDraft) && !/<\/spec>/i.test(nextDraft)) return "Drafting specification...";
  return current ?? "Writing response...";
}

export let controller: AbortController | null = null;
export let userStopped = false;
export function setController(next: AbortController | null) {
  controller = next;
}
export function setUserStopped(next: boolean) {
  userStopped = next;
}

/** Coalesces rapid SSE delta chunks into at most one state update per animation frame. */
export function createDeltaBatcher(onFlush: (chunk: string) => void) {
  let buffer = "";
  let rafId: number | null = null;
  const flushNow = () => {
    if (rafId !== null && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(rafId);
      rafId = null;
    }
    if (!buffer) return;
    const chunk = buffer;
    buffer = "";
    onFlush(chunk);
  };
  const push = (text: string) => {
    buffer += text;
    if (typeof requestAnimationFrame !== "function") {
      flushNow();
      return;
    }
    if (rafId === null) {
      rafId = requestAnimationFrame(() => {
        rafId = null;
        flushNow();
      });
    }
  };
  return { push, flushNow };
}

export async function applyGeneratedScreens(
  screens: readonly ParsedScreen[],
  currentProject: SelectedProject | null,
  uiuxShell?: string | null,
  options?: { approveSecurityDiff?: boolean; expectedCandidateHash?: string; scope?: CandidateScope },
): Promise<{
  projectId: string | null;
  error?: string;
  problems?: string[];
  repairable?: boolean;
  requiresApproval?: boolean;
  securityDiff?: string[];
  candidateHash?: string;
  baseRevision?: string;
  /** The retained candidate is stale against the saved project; execution stops until it is explicitly discarded. */
  staleCandidate?: boolean;
  stagedCompiled?: StagedCompiledPayload;
  frontendAssetPlan?: PendingFrontendAssetPlan;
}> {
  if ((screens.length === 0 && !uiuxShell?.trim()) || !currentProject) return { projectId: null };
  const problems: string[] = [];
  const store = useProjectsStore.getState();
  if (store.projects.length === 0) await store.load();
  const allProjects = useProjectsStore.getState().projects;
  const bound = allProjects.find((p) => p.id === currentProject.id);
  // Fail-closed: AI can never create projects, and writes models/screens only into UI/UX, Frontend, and Backend projects.
  if (!bound || (bound.kind !== "uiux" && bound.kind !== "frontend" && bound.kind !== "backend")) return { projectId: null };
  const baseRevision = computeCandidateHash({
    id: bound.id,
    updatedAt: bound.updatedAt,
    elements: bound.elements,
    folders: bound.folders,
  });

  if (bound.kind === "uiux") {
    const candidateHash = computeCandidateHash({ kind: bound.kind, targetId: bound.id, baseRevision, screens, uiuxShell: uiuxShell ?? null });
    if (options?.expectedCandidateHash && options.expectedCandidateHash !== candidateHash) {
      return { projectId: null, error: "Staged candidate changed; explicit approval was invalidated." };
    }
    const uiuxCheck = validateUiuxCandidate(screens, uiuxShell);
    if (!uiuxCheck.ok) return { projectId: null, error: uiuxCheck.error ?? "UI/UX candidate failed validation." };
    useProjectsStore.getState().upsertUiuxScreens(bound.id, screens, uiuxShell);
  } else if (bound.kind === "backend") {
    const entry = screens.find((s) => s.model);
    if (!entry?.model) return { projectId: null, error: "The assistant's reply had no <model>, so nothing was saved." };
    const guard = validateAiModelBeforeApply("backend", { id: bound.id, kind: bound.kind, existingProject: bound }, entry.model);
    if (!guard.ok) return { projectId: null, error: guard.error ?? "AI backend model failed validation." };
    const staged = compileBackendModel(entry.model as unknown as BackendModelSpec, structuredClone(bound));
    if (staged.problems.length > 0) {
      return {
        projectId: null,
        problems: staged.problems,
        repairable: true,
        error: `Staged backend model failed reference validation: ${staged.problems[0]}`,
      };
    }
    // Validate the exact replacement candidate that commitCompiledProject will persist.
    const candidateProject: Project = { ...bound, elements: staged.elements, folders: staged.folders };
    const validationErrors = validateProject(candidateProject, allProjects).filter((i) => i.severity === "error");
    if (validationErrors.length > 0) {
      return {
        projectId: null,
        problems: validationErrors.map((i) => i.message),
        repairable: true,
        error: `Staged backend candidate failed project validation: ${validationErrors[0]!.message}`,
      };
    }
    const candidateHash = computeCandidateHash({
      kind: "backend",
      targetId: bound.id,
      baseRevision,
      elements: staged.elements,
      folders: staged.folders,
    });
    if (options?.expectedCandidateHash && options.expectedCandidateHash !== candidateHash) {
      return { projectId: null, error: "Staged candidate or base project revision changed; explicit approval was invalidated." };
    }
    const compiledDiff = detectCompiledSecurityDiff(bound, staged.elements);
    const mergedDiff = [...new Set([...(guard.securityDiff ?? []), ...compiledDiff])];
    if (mergedDiff.length > 0 && !options?.approveSecurityDiff) {
      return {
        projectId: null,
        requiresApproval: true,
        securityDiff: mergedDiff,
        candidateHash,
        baseRevision,
        stagedCompiled: { elements: staged.elements, folders: staged.folders },
        error: `Security-sensitive model changes require explicit approval: ${mergedDiff.join("; ")}`,
      };
    }
    useProjectsStore.getState().commitCompiledProject(bound.id, {
      elements: staged.elements,
      folders: staged.folders,
    });
  } else {
    const entry = screens.find((s) => s.model);
    if (!entry?.model) return { projectId: null, error: "The assistant's reply had no <model>, so nothing was saved." };
    // The base is the revision captured before generation; reading it now would bless whatever the project became meanwhile.
    const revision = options?.scope?.baseRevision ? { revision: options.scope.baseRevision } : await serverRevisionOf(bound.id);
    if ("error" in revision) return { projectId: null, error: revision.error };
    const retained = await loadRetainedModel(bound.id, options?.scope);
    if (retained.kind === "stale") return { projectId: null, error: retained.reason, staleCandidate: true };
    if (retained.kind === "unrelated") return { projectId: null, error: retained.reason, staleCandidate: true };
    if (retained.kind === "unavailable") return { projectId: null, error: retained.reason };
    if (retained.kind === "model" && options?.scope?.expectedCandidateId && retained.ref.id !== options.scope.expectedCandidateId) return { projectId: null, error: "The retained candidate changed while it was being revalidated; nothing was applied." };
    const candidateModel = retained.kind === "model" ? mergeModels(retained.model, entry.model) : entry.model;
    const guard = validateAiModelBeforeApply("frontend", { id: bound.id, kind: bound.kind, existingProject: bound }, candidateModel);
    if (!guard.ok) return { projectId: null, error: guard.error ?? "AI frontend model failed validation." };
    // Stage and validate the compiled frontend candidate BEFORE any asset uploads or store mutations.
    const prototypes = (bound.uiuxImports ?? [])
      .map((link) => allProjects.find((p) => p.id === link.projectId))
      .flatMap((p) =>
        p
          ? p.elements
              .filter((e): e is ScreenElement => e.kind === "screen")
              .map((screen) => ({ screen, uiuxShell: p.uiuxShell }))
          : [],
      );
    const routes = new Set([
      ...prototypes.map((p) => p.screen.route.toLowerCase()),
      ...(candidateModel.screens ?? [])
        .filter((sc): sc is typeof sc & { route: string } => Boolean(sc.route))
        .map((sc) => (sc.route.startsWith("/") ? sc.route : `/${sc.route}`).toLowerCase()),
    ]);
    const prototypeWidgets = new Map<string, Widget[]>();
    const existingAssets = bound.elements.filter((e): e is AssetElement => e.kind === "asset");
    const collector = createPendingAssetCollector(existingAssets);
    for (const sc of candidateModel.screens ?? []) {
      const from = sc.from?.toLowerCase();
      if (!from || prototypeWidgets.has(from)) continue;
      const original = prototypes.find((p) => p.screen.route.toLowerCase() === from);
      if (original?.screen.html?.trim()) {
        const composed = composeUiuxHtml(original.screen, original.uiuxShell);
        prototypeWidgets.set(
          from,
          widgetsFromHtml(composed, { routes, registerAsset: collector.registerAsset }, await renderPrototypeBody(composed)),
        );
      }
    }
    const pendingPreviewAssets = [...collector.pendingAssets.values()].map((p) => p.asset);
    const preStaged = compileFrontendModel(candidateModel, structuredClone(bound), {
      prototypeWidgets,
      projects: allProjects,
      ...(pendingPreviewAssets.length > 0 ? { prototypeAssets: pendingPreviewAssets } : {}),
    });
    if (preStaged.problems.length > 0) {
      const retainError = await retainRejectedCandidate(bound.id, candidateModel, preStaged.problems, undefined, options?.scope, revision.revision);
      return {
        projectId: null,
        problems: preStaged.problems,
        repairable: true,
        error: `Staged frontend model failed validation: ${preStaged.problems[0]}${retainError ? `; ${retainError}` : ""}`,
      };
    }
    const candidateProject: Project = { ...bound, elements: preStaged.elements, folders: preStaged.folders };
    const validationErrors = validateProject(candidateProject, allProjects).filter((i) => i.severity === "error");
    if (validationErrors.length > 0) {
      const retainError = await retainRejectedCandidate(
        bound.id,
        candidateModel,
        validationErrors.map((i) => i.message),
        undefined,
        options?.scope,
        revision.revision,
      );
      return {
        projectId: null,
        problems: validationErrors.map((i) => i.message),
        repairable: true,
        error: `Staged frontend candidate failed project validation: ${validationErrors[0]!.message}${retainError ? `; ${retainError}` : ""}`,
      };
    }
    // The retained candidate is NOT cleared here: staging is not a durable commit. It is discarded only after the
    // saved revision is confirmed (see finalizeAndCommitFrontend) or by an explicit authorized discard.
    const fonts = new Set<string>();
    const cssSet = new Set<string>();
    const systemFonts = new Set([
      "inter",
      "ui-sans-serif",
      "system-ui",
      "sans-serif",
      "ui-serif",
      "georgia",
      "serif",
      "ui-monospace",
      "menlo",
      "consolas",
      "monospace",
      "arial",
      "helvetica",
      "roboto",
      "segoe ui",
      "inherit",
    ]);
    for (const rawSheet of candidateModel.fontStylesheets ?? []) {
      if (typeof rawSheet === "string" && /^https:\/\/fonts\.googleapis\.com\//i.test(rawSheet.trim())) {
        fonts.add(rawSheet.trim());
      }
    }
    for (const stack of [entry.model.tokens?.fonts?.sans, entry.model.tokens?.fonts?.serif, entry.model.tokens?.fonts?.mono]) {
      const primary = stack?.split(",")[0]?.replace(/['"]/g, "").trim();
      if (primary && !systemFonts.has(primary.toLowerCase())) {
        const alreadyLoaded = [...fonts].some((u) => u.toLowerCase().includes(encodeURIComponent(primary).toLowerCase()) || u.toLowerCase().includes(primary.replace(/\s+/g, "+").toLowerCase()));
        if (!alreadyLoaded) {
          fonts.add(`https://fonts.googleapis.com/css2?family=${encodeURIComponent(primary)}:wght@400;500;600;700&display=swap`);
        }
      }
    }
    if (typeof entry.model.css === "string" && entry.model.css.trim()) {
      cssSet.add(entry.model.css.trim());
    }
    for (const el of prototypes) {
      const composed = composeUiuxHtml(el.screen, el.uiuxShell);
      fontStylesheetsOf(composed).forEach((f) => fonts.add(f));
      const css = prototypeStylesOf(composed);
      if (css) cssSet.add(css);
    }
    const combinedCss = [...cssSet].join("\n").trim();
    const stagedCompiled: StagedCompiledPayload = {
      elements: preStaged.elements,
      folders: preStaged.folders,
      ...(fonts.size > 0 ? { fontStylesheets: [...fonts] } : {}),
      ...(combinedCss ? { prototypeCss: combinedCss } : {}),
      ...(typeof candidateModel.script === "string" && candidateModel.script.trim() ? { motionScript: candidateModel.script.trim() } : {}),
    };
    const candidateHash = computeCandidateHash({
      kind: "frontend",
      targetId: bound.id,
      baseRevision,
      ...stagedCompiled,
    });
    if (options?.expectedCandidateHash && options.expectedCandidateHash !== candidateHash) {
      return { projectId: null, error: "Staged candidate or base project revision changed; explicit approval was invalidated." };
    }
    const frontendAssetPlan: PendingFrontendAssetPlan = {
      model: candidateModel,
      prototypeWidgets,
      collector,
      ...(retained.kind === "model" ? { retained: retained.ref } : {}),
    };

    if (guard.requiresApproval && !options?.approveSecurityDiff) {
      return {
        projectId: null,
        requiresApproval: true,
        securityDiff: guard.securityDiff,
        candidateHash,
        baseRevision,
        stagedCompiled,
        frontendAssetPlan,
        error: `Security-sensitive model changes require explicit approval: ${(guard.securityDiff ?? []).join("; ")}`,
      };
    }
    return finalizeAndCommitFrontend(bound, baseRevision, stagedCompiled, frontendAssetPlan);
  }

  // Wait briefly if another save is already in-flight so screens aren't dropped by the guard.
  for (let i = 0; i < 15 && useProjectsStore.getState().saving.includes(bound.id); i += 1) {
    await new Promise((r) => setTimeout(r, 200));
  }
  const result = await useProjectsStore.getState().saveProject(bound.id);
  if (!result.ok) {
    return { projectId: null, error: result.message };
  }
  return { projectId: bound.id, problems };
}

function projectBaseRevision(p: Project): string {
  return computeCandidateHash({
    id: p.id,
    updatedAt: p.updatedAt,
    elements: p.elements,
    folders: p.folders,
  });
}

async function finalizeAndCommitFrontend(
  bound: Project,
  baseRevision: string,
  stagedCompiled: StagedCompiledPayload,
  assetPlan: PendingFrontendAssetPlan,
): Promise<{ projectId: string | null; error?: string; problems?: string[] }> {
  const prototypeAssets = await extractAndUploadModelAssets(
    bound.id,
    assetPlan.model,
    assetPlan.collector,
    uploadProjectAsset,
  );
  const allProjects = useProjectsStore.getState().projects;
  const finalCompiled =
    prototypeAssets.length > 0
      ? compileFrontendModel(assetPlan.model, structuredClone(bound), {
          prototypeWidgets: assetPlan.prototypeWidgets,
          prototypeAssets,
          projects: allProjects,
        })
      : { elements: stagedCompiled.elements, folders: stagedCompiled.folders, problems: [] as string[] };
  if (finalCompiled.problems.length > 0) {
    return {
      projectId: null,
      problems: finalCompiled.problems,
      error: `Compiled frontend model failed validation: ${finalCompiled.problems[0]}`,
    };
  }
  const latestBound = allProjects.find((p) => p.id === bound.id);
  if (!latestBound || projectBaseRevision(latestBound) !== baseRevision) {
    return { projectId: null, error: "Base project changed before commit; approval invalidated." };
  }
  const finalProject: Project = { ...latestBound, elements: finalCompiled.elements, folders: finalCompiled.folders };
  const finalErrors = validateProject(finalProject, allProjects).filter((i) => i.severity === "error");
  if (finalErrors.length > 0) {
    return {
      projectId: null,
      problems: finalErrors.map((i) => i.message),
      error: `Compiled frontend candidate failed project validation: ${finalErrors[0]!.message}`,
    };
  }
  useProjectsStore.getState().commitCompiledProject(bound.id, {
    ...stagedCompiled,
    elements: finalCompiled.elements,
    folders: finalCompiled.folders,
  });
  for (let i = 0; i < 15 && useProjectsStore.getState().saving.includes(bound.id); i += 1) {
    await new Promise((r) => setTimeout(r, 200));
  }
  const result = await useProjectsStore.getState().saveProject(bound.id);
  if (!result.ok) {
    return { projectId: null, error: result.message };
  }
  // Durable commit confirmed: only now is the retained candidate resolved. A failed discard leaves a candidate that the
  // server reports as stale (the saved revision moved), which then requires an explicit discard rather than a replay.
  if (assetPlan.retained) {
    const discardError = await discardExactCandidate(bound.id, assetPlan.retained);
    if (discardError) console.error(`[assistant] ${discardError}`);
  }
  return { projectId: bound.id, problems: finalCompiled.problems };
}

/**
 * Commits an explicitly approved staged candidate without recompiling random IDs,
 * resolving any pending frontend asset plan through the unified finalization path and
 * rechecking both the base project revision and full candidate hash immediately before commit.
 */
export async function commitApprovedCandidate(
  pending: PendingModelApproval,
): Promise<{ projectId: string | null; error?: string; problems?: string[] }> {
  const store = useProjectsStore.getState();
  if (store.projects.length === 0) await store.load();
  const bound = useProjectsStore.getState().projects.find((p) => p.id === pending.project.id);
  if (!bound) return { projectId: null, error: "Target project not found." };

  if (pending.baseRevision && projectBaseRevision(bound) !== pending.baseRevision) {
    return { projectId: null, error: "Base project changed since approval was requested; approval invalidated." };
  }

  if (pending.stagedCompiled && (bound.kind === "backend" || bound.kind === "frontend")) {
    const actualHash = computeCandidateHash({
      kind: bound.kind,
      targetId: bound.id,
      baseRevision: pending.baseRevision,
      ...pending.stagedCompiled,
    });
    if (actualHash !== pending.candidateHash) {
      return { projectId: null, error: "Staged candidate changed; explicit approval was invalidated." };
    }
    if (bound.kind === "frontend" && pending.frontendAssetPlan) {
      return finalizeAndCommitFrontend(bound, pending.baseRevision, pending.stagedCompiled, pending.frontendAssetPlan);
    }
    useProjectsStore.getState().commitCompiledProject(bound.id, pending.stagedCompiled);
    for (let i = 0; i < 15 && useProjectsStore.getState().saving.includes(bound.id); i += 1) {
      await new Promise((r) => setTimeout(r, 200));
    }
    const saved = await useProjectsStore.getState().saveProject(bound.id);
    if (!saved.ok) return { projectId: null, error: saved.message };
    return { projectId: bound.id, problems: [] };
  }

  return applyGeneratedScreens(pending.screens, pending.project, pending.uiuxShell, {
    approveSecurityDiff: true,
    expectedCandidateHash: pending.candidateHash,
  });
}

// Nothing is persisted in the browser: history lives at Masih Awam, tokens on the Workspace server.
