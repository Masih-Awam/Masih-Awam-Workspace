export interface ToolchainPrerequisite {
  stack: string;
  name: string;
  targetVersion?: string;
  installedVersion?: string;
  state?: string;
  healthy?: boolean;
  ready?: boolean;
  blockedReason?: string;
}

export interface ToolchainItem {
  stack: string;
  name: string;
  group?: string;
  bundled: string;
  installed?: string;
  profiles?: string[];
  tools: string[];
  supported?: boolean;
  compatibilityNote?: string;
  installedVersion?: string;
  targetVersion?: string;
  source?: string;
  releaseTag?: string;
  healthy?: boolean;
  state?: string;
  installable?: boolean;
  updatable?: boolean;
  repairable?: boolean;
  blockedReason?: string;
  errorCode?: string;
  healthCheckedAt?: string;
  platformOs?: string;
  platformArch?: string;
  prerequisites?: ToolchainPrerequisite[];
  sdkStack?: string;
  sdkVersion?: string;
  sdkCompatible?: boolean;
}

export interface CodegenStep {
  name: string;
  ok: boolean;
  warning?: boolean;
  durationMs: number;
  output?: string;
}

export interface CodegenFile {
  path: string;
  content: string;
}

export interface CodegenSyncMove {
  from: string;
  to: string;
}

export interface CodegenSyncReport {
  added: string[];
  modified: string[];
  moved: CodegenSyncMove[];
  deleted: string[];
  unchanged: number;
}

export interface CodegenCheckResult {
  id: string;
  name: string;
  status: "passed" | "failed" | "skipped" | "unavailable" | "not_applicable";
  required: boolean;
  detail?: string;
}

export interface CodegenSnapshot {
  projectId: string;
  projectVersion?: number;
  modelDigest: string;
  dependencyDigests?: Record<string, string>;
  snapshotDigest: string;
  kind: string;
  stack: string;
  framework: string;
  capturedAt: string;
}

export interface CodegenArtifact {
  ok: boolean;
  generated?: boolean;
  verified?: boolean;
  publishReady?: boolean;
  stale?: boolean;
  verificationStatus?: string;
  artifactState?: string;
  generationId?: string;
  artifactDigest?: string;
  snapshot?: CodegenSnapshot;
  stack: string;
  framework: string;
  steps: CodegenStep[];
  checks?: CodegenCheckResult[];
  files: CodegenFile[];
  sync?: CodegenSyncReport;
  hasZip: boolean;
  generatedAt: string;
  message?: string;
  coveragePercent?: number;
  coverageWarning?: string;
  browserErrors?: string[];
  verification_receipt?: Record<string, unknown>;
}

export type CodegenRunResult =
  | { ok: true; artifact: CodegenArtifact }
  | { ok: false; code: string; message: string };

export type FetchToolchainsResult =
  | { ok: true; items: ToolchainItem[] }
  | { ok: false; message: string };

export async function fetchToolchainsApi(signal?: AbortSignal): Promise<FetchToolchainsResult> {
  try {
    const res = await fetch("/api/v1/toolchains", { cache: "no-store", signal });
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { message?: string; detail?: string; error?: string };
      return {
        ok: false,
        message: err.message || err.detail || err.error || "Failed to load toolchains.",
      };
    }
    return { ok: true, items: (await res.json()) as ToolchainItem[] };
  } catch {
    return { ok: false, message: "Sandbox is unavailable." };
  }
}

export async function listToolchainsApi(): Promise<ToolchainItem[]> {
  const res = await fetchToolchainsApi();
  return res.ok ? res.items : [];
}

export async function installToolchainApi(
  stack: string,
  profiles?: string[],
): Promise<{ ok: true; item: ToolchainItem } | { ok: false; message: string }> {
  try {
    const init: RequestInit = {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    };
    if (profiles && profiles.length > 0) {
      init.body = JSON.stringify({ profiles });
    }
    const res = await fetch(`/api/v1/toolchains/${encodeURIComponent(stack)}/install`, init);
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { message?: string; detail?: string; error?: string };
      return { ok: false, message: err.message || err.detail || err.error || "Failed to install toolchain." };
    }
    return { ok: true, item: (await res.json()) as ToolchainItem };
  } catch {
    return { ok: false, message: "Sandbox is unavailable." };
  }
}

/** Binds a build verification to the approved build it verifies, so the server signs it into the receipt. */
export interface VerificationBind {
  contract_revision?: number;
  contract_digest?: string;
  base_revision?: string;
  candidate_digest?: string;
  generation_run_id?: string;
  requirement_ids?: string[];
}

export async function runCodegenApi(projectId: string, bind?: VerificationBind): Promise<CodegenRunResult> {
  try {
    const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/codegen`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(bind ?? {}),
    });
    const body = (await res.json().catch(() => ({}))) as Partial<CodegenArtifact> & {
      error?: string;
      message?: string;
      detail?: string;
    };
    if (!res.ok) {
      return {
        ok: false,
        code: body.error || "codegen_failed",
        message: body.message || body.detail || body.error || "Code generation failed.",
      };
    }
    return { ok: true, artifact: body as CodegenArtifact };
  } catch {
    return { ok: false, code: "network_error", message: "Could not reach backend server." };
  }
}

export async function getLatestCodegenApi(projectId: string): Promise<CodegenArtifact | null> {
  try {
    const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/codegen/latest`, {
      cache: "no-store",
    });
    if (!res.ok) return null;
    return (await res.json()) as CodegenArtifact;
  } catch {
    return null;
  }
}

export function codegenDownloadUrl(projectId: string): string {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/codegen/download`;
}

export interface TestCaseOutcome {
  suiteId?: string;
  caseId?: string;
  title: string;
  fullName: string;
  status: string;
  durationMs: number;
  failureMessages?: string[];
}

export interface GeneratedTestsResult {
  ok: boolean;
  total: number;
  passed: number;
  failed: number;
  durationMs: number;
  cases: TestCaseOutcome[];
  output?: string;
}

export type RunGeneratedTestsResponse =
  | { ok: true; result: GeneratedTestsResult }
  | { ok: false; code: string; message: string };

export async function runGeneratedTestsApi(
  projectId: string,
  opts?: { suiteIds?: string[]; caseId?: string },
): Promise<RunGeneratedTestsResponse> {
  try {
    const res = await fetch(`/api/v1/projects/${encodeURIComponent(projectId)}/tests/run`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(opts ?? {}),
    });
    const body = (await res.json().catch(() => ({}))) as Partial<GeneratedTestsResult> & {
      error?: string;
      message?: string;
      detail?: string;
    };
    if (!res.ok) {
      return {
        ok: false,
        code: body.error || "test_run_failed",
        message: body.message || body.detail || body.error || "Failed to run generated tests.",
      };
    }
    return { ok: true, result: body as GeneratedTestsResult };
  } catch {
    return { ok: false, code: "network_error", message: "Could not reach backend server." };
  }
}
