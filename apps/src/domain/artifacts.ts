import type { IdeJobRecord } from "./ide";

export type IdeArtifactCategory = "video" | "audio" | "image" | "model3d" | "document" | "binary";
export type IdeArtifactViewerKind =
  | "video"
  | "audio"
  | "image"
  | "svg"
  | "model3d"
  | "pdf"
  | "document"
  | "subtitle"
  | "download";

export interface IdeDocumentBlock {
  type: "heading" | "paragraph" | "table";
  text?: string;
  rows?: string[][];
}

export interface IdeDocumentSlide {
  index: number;
  title: string;
  bullets: string[];
}

export interface IdeDocumentPreview {
  artifactId: string;
  kind: "pdf" | "docx" | "pptx";
  filename: string;
  pageCount: number;
  pages?: string[];
  blocks?: IdeDocumentBlock[];
  slides?: IdeDocumentSlide[];
  warning?: string;
}

export interface IdeArtifactMetadata {
  videoCodec?: string;
  audioCodec?: string;
  hasVideo?: boolean;
  hasAudio?: boolean;
  width?: number;
  height?: number;
  fps?: string;
  durationSec?: number;
  sampleRate?: number;
  channels?: number;
  bitRate?: number;
  decodeVerified?: boolean;
  pageCount?: number;
  meshCount?: number;
  nodeCount?: number;
  warning?: string;
}

export interface IdeArtifactRecord {
  id: string;
  projectId: string;
  revision: number;
  treeDigest: string;
  jobId: string;
  taskId: string;
  declaredPath: string;
  label?: string;
  filename: string;
  category: IdeArtifactCategory;
  viewerKind: IdeArtifactViewerKind;
  mediaType: string;
  sizeBytes: number;
  sha256: string;
  status: "ready" | "invalid" | "quarantined";
  provenance: string;
  trustedForPublish: boolean;
  quarantined: boolean;
  stale: boolean;
  latestRevision?: number;
  metadata: IdeArtifactMetadata;
  actor: string;
  createdAt: string;
  contentUrl?: string;
  downloadUrl?: string;
  error?: string;
}

export interface IdeDeclaredArtifactOutput {
  path: string;
  label?: string;
  optional?: boolean;
}

export interface IdeDeclaredArtifactTarget {
  name: string;
  title?: string;
  description?: string;
  outputs: IdeDeclaredArtifactOutput[];
}

export interface IdeArtifactPolicy {
  maxArtifactBytes: number;
  maxProjectQuotaBytes: number;
  maxArtifactsPerProject: number;
  maxOutputsPerTarget: number;
  maxMediaDurationSec: number;
  maxMediaWidth: number;
  maxMediaHeight: number;
  maxMediaFps: number;
}

export interface IdeArtifactsResponse {
  projectId: string;
  latestRevision: number;
  timelinePath?: string;
  artifacts: IdeArtifactRecord[];
  targets: IdeDeclaredArtifactTarget[];
  policy: IdeArtifactPolicy;
  recentJobs: IdeJobRecord[];
}

export function formatDurationSec(seconds?: number): string {
  if (typeof seconds !== "number" || !Number.isFinite(seconds) || seconds < 0) return "0:00";
  const mins = Math.floor(seconds / 60);
  const secs = Math.floor(seconds % 60);
  return `${mins}:${secs.toString().padStart(2, "0")}`;
}

export function formatBitRate(bitRate?: number): string {
  if (typeof bitRate !== "number" || !Number.isFinite(bitRate) || bitRate <= 0) return "";
  if (bitRate >= 1_000_000) return `${(bitRate / 1_000_000).toFixed(2)} Mbps`;
  return `${Math.round(bitRate / 1000)} kbps`;
}

export function viewerKindLabel(kind: IdeArtifactViewerKind): string {
  switch (kind) {
    case "video":
      return "Video";
    case "audio":
      return "Audio";
    case "image":
      return "Image";
    case "svg":
      return "SVG Vector";
    case "model3d":
      return "3D Model";
    case "pdf":
      return "PDF Document";
    case "document":
      return "Document";
    case "subtitle":
      return "Subtitles";
    default:
      return "Binary Download";
  }
}

export function isStaleArtifact(artifact: Pick<IdeArtifactRecord, "stale" | "revision">, latestRevision?: number): boolean {
  if (artifact.stale) return true;
  if (typeof latestRevision === "number" && latestRevision > 0 && artifact.revision !== latestRevision) {
    return true;
  }
  return false;
}
