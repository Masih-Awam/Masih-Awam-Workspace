export type IdeLanguageId =
  | "typescript"
  | "javascript"
  | "go"
  | "rust"
  | "sql"
  | "json"
  | "html"
  | "css"
  | "yaml"
  | "markdown"
  | "text";

export function isPreviewableDocPath(path: string): boolean {
  const low = path.toLowerCase();
  return low.endsWith(".md") || low.endsWith(".markdown") || low.endsWith(".mdx") || low.endsWith(".mmd") || low.endsWith(".mermaid");
}

export function isMermaidDocPath(path: string): boolean {
  const low = path.toLowerCase();
  return low.endsWith(".mmd") || low.endsWith(".mermaid");
}

export interface IdeSnapshotSummary {
  generationId: string;
  kind: "verified" | "historical" | "draft";
  active: boolean;
  verified: boolean;
  publishReady: boolean;
  stale: boolean;
  snapshotDigest?: string;
  modelDigest?: string;
  artifactDigest?: string;
  projectVersion?: number;
  generatedAt: string;
  fileCount: number;
}

export interface IdeFileEntry {
  path: string;
  size: number;
  sha256?: string;
  binary?: boolean;
  updatedAt?: string;
}

export interface IdeFileContent {
  path: string;
  content: string;
  binary: boolean;
  truncated: boolean;
  size: number;
  sha256?: string;
  revision?: number;
  generationId?: string;
}

export interface IdeSearchMatch {
  path: string;
  line: number;
  column: number;
  preview: string;
}

export interface IdeRevisionMeta {
  revision: number;
  treeDigest: string;
  message: string;
  author?: string;
  source?: string;
  changedPaths?: string[];
  fileCount: number;
  totalBytes: number;
  committedAt: string;
}

export interface IdeFileDiff {
  path: string;
  status: "added" | "modified" | "deleted";
  binary?: boolean;
  unified?: string;
  beforeHash?: string;
  afterHash?: string;
}

export interface IdeDiffResponse {
  projectId: string;
  fromRevision: number;
  toRevision: number;
  files: IdeFileDiff[];
}

export interface IdeTabConflict {
  remoteRevision: number;
  remoteContent: string;
  remoteSha256?: string;
  remoteDeleted?: boolean;
}

export interface IdeTabState {
  path: string;
  content: string;
  savedContent: string;
  baseRevision?: number;
  binary: boolean;
  truncated: boolean;
  size: number;
  sha256?: string;
  loading: boolean;
  error?: string | null;
  conflict?: IdeTabConflict | null;
}

export interface IdeTreeNode {
  name: string;
  path: string;
  isDir: boolean;
  size?: number;
  binary?: boolean;
  children?: IdeTreeNode[];
}

/** Builds a sorted directory-first tree from flat project-relative file entries. */
export function buildFileTree(entries: readonly IdeFileEntry[]): IdeTreeNode[] {
  interface MutableDir {
    name: string;
    path: string;
    dirs: Map<string, MutableDir>;
    files: IdeTreeNode[];
  }

  const root: MutableDir = { name: "", path: "", dirs: new Map(), files: [] };
  for (const entry of entries) {
    const parts = entry.path.split("/").filter(Boolean);
    if (parts.length === 0) continue;
    let cur = root;
    for (let i = 0; i < parts.length - 1; i++) {
      const seg = parts[i];
      const dirPath = cur.path ? `${cur.path}/${seg}` : seg;
      let next = cur.dirs.get(seg);
      if (!next) {
        next = { name: seg, path: dirPath, dirs: new Map(), files: [] };
        cur.dirs.set(seg, next);
      }
      cur = next;
    }
    cur.files.push({
      name: parts[parts.length - 1],
      path: entry.path,
      isDir: false,
      size: entry.size,
      binary: entry.binary,
    });
  }

  const toNodes = (dir: MutableDir): IdeTreeNode[] => {
    const dirNodes: IdeTreeNode[] = Array.from(dir.dirs.values())
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((sub) => ({
        name: sub.name,
        path: sub.path,
        isDir: true,
        children: toNodes(sub),
      }));
    const fileNodes = [...dir.files].sort((a, b) => a.name.localeCompare(b.name));
    return [...dirNodes, ...fileNodes];
  };

  return toNodes(root);
}

/** Maps a file path extension to a lazy-loaded CodeMirror language identifier. */
export function detectLanguage(filePath: string): IdeLanguageId {
  const lower = filePath.toLowerCase();
  const base = lower.split("/").pop() ?? lower;
  if (base === "dockerfile") return "text";
  if (lower.endsWith(".ts") || lower.endsWith(".tsx") || lower.endsWith(".mts") || lower.endsWith(".cts")) {
    return "typescript";
  }
  if (lower.endsWith(".js") || lower.endsWith(".jsx") || lower.endsWith(".mjs") || lower.endsWith(".cjs")) {
    return "javascript";
  }
  if (lower.endsWith(".go")) return "go";
  if (lower.endsWith(".rs")) return "rust";
  if (lower.endsWith(".sql")) return "sql";
  if (lower.endsWith(".json") || lower.endsWith(".jsonc")) return "json";
  if (lower.endsWith(".html") || lower.endsWith(".htm") || lower.endsWith(".svg")) return "html";
  if (lower.endsWith(".css") || lower.endsWith(".scss")) return "css";
  if (lower.endsWith(".yaml") || lower.endsWith(".yml")) return "yaml";
  if (lower.endsWith(".md") || lower.endsWith(".mdx")) return "markdown";
  return "text";
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
}

export function isTabDirty(tab: Pick<IdeTabState, "content" | "savedContent">): boolean {
  return tab.content !== tab.savedContent;
}

export function hasUnsavedChanges(tabs: readonly IdeTabState[]): boolean {
  return tabs.some(isTabDirty);
}

export type IdeCapabilityStatus = "supported" | "unavailable" | "blocked";

export interface IdeToolProbe {
  name: string;
  language: string;
  role: "toolchain" | "lsp";
  status: IdeCapabilityStatus;
  version?: string;
  reason?: string;
  evidence?: string;
}

export interface IdeTaskProfile {
  id: string;
  language: string;
  title: string;
  category: string;
  tool: string;
  args: string[];
  requiredFiles?: string[];
  requiresLockfile?: boolean;
  offlineOnly: boolean;
  status: IdeCapabilityStatus;
  reason?: string;
}

export interface IdeCapabilityReport {
  os: string;
  arch: string;
  discoveredAt: string;
  strictReady: boolean;
  sandbox: {
    activeDriver: string;
    bwrapAvailable: boolean;
    landlockAbi: number;
    networkIsolation: boolean;
    degradedMode: boolean;
    blockedReason?: string;
  };
  toolchains: Record<string, IdeToolProbe>;
  lsps: Record<string, IdeToolProbe>;
  tasks: IdeTaskProfile[];
  policy: {
    defaultExecutionMode: string;
    workspaceJobsOptIn: boolean;
    networkDefault: string;
    reservedOwnerPolicies: Record<string, string>;
  };
}

export interface IdeJobRecord {
  id: string;
  projectId: string;
  revision: number;
  treeDigest: string;
  taskId: string;
  component?: string;
  taskWorkDir?: string;
  language: string;
  tool: string;
  args: string[];
  executionMode: string;
  executionLocation: string;
  provenance: string;
  trustedForPublish: boolean;
  sandboxDriver: string;
  actor: string;
  status: "running" | "succeeded" | "failed" | "canceled" | "timed_out";
  exitCode: number;
  error?: string;
  startedAt: string;
  finishedAt?: string;
  durationMs: number;
  outputBytes: number;
  outputTruncated: boolean;
}

export interface IdeJobDetail {
  job: IdeJobRecord;
  output: string;
  nextOffset: number;
  done: boolean;
}

export interface IdeLSPServerStatus {
  language: string;
  server: string;
  status: IdeCapabilityStatus;
  version?: string;
  active: boolean;
  reason?: string;
  evidence?: string;
}

export interface IdeLSPDiagnostic {
  path: string;
  line: number;
  col: number;
  endLine: number;
  endCol: number;
  severity: "error" | "warning" | "info" | "hint";
  message: string;
  source?: string;
}

export interface IdeLSPCompletionItem {
  label: string;
  kind?: string;
  detail?: string;
}

export interface IdeLSPLocation {
  path: string;
  line: number;
  col: number;
}

export interface IdeExecutionGrant {
  id: string;
  kind: "single_shot" | "dev_session";
  actorId: string;
  credentialId?: string;
  issuedBy: string;
  projectId: string;
  capability: string;
  tasks: string[];
  executionLocation: string;
  revision?: number;
  treeDigest?: string;
  component?: string;
  issuedAt: string;
  expiresAt: string;
  consumedAt?: string;
  revokedAt?: string;
  revokedBy?: string;
  revokeReason?: string;
}

export interface IdeGrantAuditEvent {
  timestamp: string;
  action: string;
  grantId?: string;
  kind?: string;
  actorId: string;
  projectId: string;
  capability?: string;
  taskId?: string;
  revision?: number;
  component?: string;
  reason?: string;
}

export interface IdeMCPCredential {
  credentialId: string;
  tokenId: string;
  label: string;
  scope: "project" | "owner_wide";
  allowedProjects?: string[];
  createdAt: string;
  expiresAt: string;
  lastUsedAt?: string;
}

export interface IdeWorkspaceComponent {
  id: string;
  root: string;
  taskWorkDir: string;
  language: string;
  kind: string;
  name?: string;
  manifest: string;
  lockfile?: string;
  lockRoot?: string;
  entrypoint?: string;
  workspaceKind?: string;
  workspaceRoot?: string;
  workspaceMember?: string;
}

export interface IdeWorkspaceInstructionFile {
  path: string;
  scope: string;
  kind: string;
  order: number;
  sha256: string;
  size: number;
}

export interface IdeWorkspaceRepoSkill {
  name: string;
  description?: string;
  path: string;
  scope: string;
  sha256: string;
  size: number;
}

export interface IdeWorkspaceInstructions {
  revision: number;
  treeDigest: string;
  target?: string;
  scopeChain: string[];
  agents: IdeWorkspaceInstructionFile[];
  repoSkills?: IdeWorkspaceRepoSkill[];
  authorityOrder: string[];
  overrideRule: string;
  boundary: string;
  conflicts?: string[];
  defaultsApply: boolean;
}

export interface IdeWorkspaceProject {
  schemaVersion: number;
  revision: number;
  treeDigest: string;
  workspaceKind: string;
  components: IdeWorkspaceComponent[];
  warnings?: string[];
}

export interface IdeWorkspaceSnapshot {
  projectId: string;
  revision: number;
  treeDigest: string;
  project: IdeWorkspaceProject;
  instructions: IdeWorkspaceInstructions;
  selected?: IdeWorkspaceComponent;
}

export interface IdeWorkloadDescriptor {
  projectId: string;
  revision: number;
  treeDigest: string;
  profile: string;
  workloadKind: string;
  language: string;
  applicableTabs: string[];
  preview: { supported: boolean; tool?: string; args?: string[]; reason?: string };
  cli: { supported: boolean; tool?: string; args?: string[] };
  openapiPath?: string;
  sqlDir?: string;
  mediaSpecPath?: string;
  timelinePath?: string;
  blockedCapabilities?: Record<string, string>;
}

export interface IdePreviewStatus {
  projectId: string;
  running: boolean;
  stale: boolean;
  revision: number;
  latestRevision: number;
  treeDigest?: string;
  profile?: string;
  workloadKind?: string;
  grantId?: string;
  sandboxDriver?: string;
  provenance?: string;
  proxyBaseUrl?: string;
  startedAt?: string;
  error?: string;
}

export interface IdePreviewAnnotation {
  id: string;
  projectId: string;
  revision: number;
  treeDigest?: string;
  route: string;
  viewport: "desktop" | "tablet" | "mobile";
  selector: string;
  tagName?: string;
  elementText?: string;
  captureSource?: "dom_pick" | "manual";
  timecodeSec?: number;
  comment: string;
  status: "open" | "resolved";
  createdBy: string;
  createdAt: string;
  resolvedBy?: string;
  resolvedRevision?: number;
  resolutionNote?: string;
  resolvedAt?: string;
}

export interface IdeOpenAPIInspection {
  projectId: string;
  specPath: string;
  openapi: string;
  title: string;
  version: string;
  operations: Array<{ path: string; method: string; summary?: string; hasRfc9457: boolean }>;
  hasRfc9457: boolean;
  docsUrl: string;
  specUrl: string;
}

export interface IdeSQLInspection {
  projectId: string;
  revision: number;
  treeDigest?: string;
  sourceHintNote?: string;
  tables: Array<{
    name: string;
    source: string;
    columns: Array<{ name: string; type: string; primaryKey?: boolean; references?: string }>;
  }>;
  edges: Array<{ fromTable: string; fromColumn: string; toTable: string; toColumn: string }>;
  migrations: Array<{ path: string; sha256: string; statements: string[] }>;
  mutationStatus: string;
  mutationPolicy: string;
}

export interface IdeMediaSpec {
  engine: string;
  title: string;
  width: number;
  height: number;
  fps: number;
  durationSec: number;
  pattern?: string;
  optionalEngines?: string[];
}

export interface IdeMediaRenderRecord {
  id: string;
  projectId: string;
  revision: number;
  treeDigest: string;
  engine: string;
  sourceType?: string;
  status: "running" | "succeeded" | "failed" | "canceled" | "quarantined";
  provenance: string;
  quarantined: boolean;
  decodeVerified?: boolean;
  sha256?: string;
  sizeBytes?: number;
  codec?: string;
  width?: number;
  height?: number;
  fps?: string;
  durationSec?: string;
  artifactUrl?: string;
  error?: string;
  startedAt: string;
  finishedAt?: string;
}

export interface IdeVerifyCheckResult {
  id: string;
  name: string;
  status: "passed" | "failed" | "blocked" | "not_applicable";
  required: boolean;
  detail?: string;
}

export interface IdeVerificationReceipt {
  schemaVersion: number;
  policyVersion?: string;
  id: string;
  projectId: string;
  revision: number;
  treeDigest: string;
  manifestDigest: string;
  workloadKind: string;
  profile: string;
  provenance: string;
  status: "passed" | "failed" | "blocked" | "stale";
  stale?: boolean;
  publishReady: boolean;
  coveragePercent?: number;
  coverageApplicable: boolean;
  coverageThreshold: number;
  requiredCheckIds?: string[];
  checks: IdeVerifyCheckResult[];
  receiptDigest?: string;
  issuedBy: string;
  issuedAt: string;
}

export interface IdePublishedArtifact {
  generationId: string;
  projectId: string;
  revision: number;
  treeDigest: string;
  artifactDigest: string;
  receiptId: string;
  provenance: string;
  publishedBy: string;
  publishedAt: string;
  fileCount: number;
}

export interface IdeMakefileTarget {
  name: string;
  description?: string;
  category?: string;
  phony: boolean;
}

export interface IdeMakefileEntry {
  component?: string;
  file: string;
  dir?: string;
  targets: IdeMakefileTarget[];
}

export interface IdeMakefileResponse {
  projectId: string;
  revision?: number;
  treeDigest?: string;
  component?: string;
  file?: string;
  dir?: string;
  targets: IdeMakefileTarget[];
  available?: IdeMakefileEntry[];
  selectionRequired?: boolean;
  reason?: string;
}
