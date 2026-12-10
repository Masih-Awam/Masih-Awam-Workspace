export interface ToolchainItem {
  stack: string;
  name: string;
  bundled: string;
  installed?: string;
  tools: string[];
}

export interface CodegenStep {
  name: string;
  ok: boolean;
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

export interface CodegenArtifact {
  ok: boolean;
  stack: string;
  framework: string;
  steps: CodegenStep[];
  files: CodegenFile[];
  sync?: CodegenSyncReport;
  hasZip: boolean;
  generatedAt: string;
  message?: string;
}

export type CodegenRunResult =
  | { ok: true; artifact: CodegenArtifact }
  | { ok: false; code: string; message: string };

export async function listToolchainsApi(): Promise<ToolchainItem[]> {
  try {
    const res = await fetch("/api/v1/toolchains", { cache: "no-store" });
    if (!res.ok) return [];
    return (await res.json()) as ToolchainItem[];
  } catch {
    return [];
  }
}

export async function installToolchainApi(
  stack: string,
): Promise<{ ok: true; item: ToolchainItem } | { ok: false; message: string }> {
  try {
    const res = await fetch(`/api/v1/toolchains/${encodeURIComponent(stack)}/install`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { message?: string; detail?: string; error?: string };
      return { ok: false, message: err.message || err.detail || err.error || "Failed to install toolchain." };
    }
    return { ok: true, item: (await res.json()) as ToolchainItem };
  } catch {
    return { ok: false, message: "Sandbox is unavailable." };
  }
}

export interface RenderVideoOptions {
  width: number;
  height: number;
  fps: number;
  durationS: number;
  format?: "mp4" | "webm-alpha";
  allScenes?: boolean;
  audioBase64?: string;
  audioExt?: string;
}

export type RenderVideoResult =
  | { ok: true; blob: Blob; filename: string }
  | { ok: false; code: "toolchain_not_installed" | "error"; message: string };

export async function renderScreenVideo(
  projectId: string,
  screenId: string,
  options: RenderVideoOptions,
): Promise<RenderVideoResult> {
  try {
    const res = await fetch(
      `/api/v1/projects/${encodeURIComponent(projectId)}/screens/${encodeURIComponent(screenId)}/render-video`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(options),
      },
    );
    if (res.status === 409) {
      return {
        ok: false,
        code: "toolchain_not_installed",
        message: "The Video Renderer toolchain is not installed yet.",
      };
    }
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { error?: string; message?: string; detail?: string };
      return {
        ok: false,
        code: "error",
        message: err.message || err.detail || err.error || "Failed to render video.",
      };
    }
    const disp = res.headers.get("Content-Disposition") || "";
    const match = disp.match(/filename="([^"]+)"/);
    const fallbackName = options.format === "webm-alpha" ? "screen.webm" : "screen.mp4";
    const filename = match?.[1] || fallbackName;
    const blob = await res.blob();
    return { ok: true, blob, filename };
  } catch {
    return { ok: false, code: "error", message: "Video render request failed." };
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
