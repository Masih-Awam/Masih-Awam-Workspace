export interface IdeTimelineVoiceoverRef {
  inputAssetId: string;
  sha256: string;
  filename?: string;
  durationSec: number;
  acceptedAt?: string;
}

export interface IdeTimelineScene {
  id: string;
  title: string;
  startSec: number;
  endSec: number;
  minDurationSec?: number;
  transition?: "cut" | "crossfade" | "slide";
  transitionDurationSec?: number;
  locked?: boolean;
  accentColor?: string;
}

export interface IdeTimelineCue {
  id: string;
  sceneId: string;
  startSec: number;
  endSec: number;
  text: string;
}

export interface IdeTimelineConflict {
  code: string;
  sceneId?: string;
  cueId?: string;
  message: string;
}

export interface IdeMediaTimeline {
  schemaVersion: number;
  title?: string;
  language: string;
  fps: number;
  width: number;
  height: number;
  timingAuthority: "narration_audio" | "manual";
  burnSubtitles?: boolean;
  voiceover?: IdeTimelineVoiceoverRef | null;
  scenes: IdeTimelineScene[];
  cues: IdeTimelineCue[];
}

export interface IdeMediaInputAsset {
  id: string;
  projectId: string;
  filename: string;
  mediaType: string;
  sizeBytes: number;
  sha256: string;
  durationSec: number;
  sampleRate?: number;
  channels?: number;
  codec?: string;
  actor: string;
  createdAt: string;
  contentUrl: string;
}

export interface IdeMediaInputCapabilityStatus {
  supported: boolean;
  status: "supported" | "unavailable" | "blocked";
  engine?: string;
  reason?: string;
}

export interface IdeMediaInputCapabilities {
  recording: IdeMediaInputCapabilityStatus;
  manualTiming: IdeMediaInputCapabilityStatus;
  forcedAlignment: IdeMediaInputCapabilityStatus;
  tts: IdeMediaInputCapabilityStatus;
  maxInputBytes: number;
  maxDurationSec: number;
}

export interface IdeTimelineResponse {
  projectId: string;
  revision: number;
  treeDigest: string;
  timelinePath: string;
  timeline: IdeMediaTimeline | null;
  inputs: IdeMediaInputAsset[];
  capabilities: IdeMediaInputCapabilities;
}

export function escapeWebVTTText(raw: string): string {
  return raw
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll("-->", "--&gt;");
}

function formatTimestamp(sec: number, sep: "." | ","): string {
  const safe = Number.isFinite(sec) && sec >= 0 ? sec : 0;
  const totalMs = Math.round(safe * 1000);
  const ms = totalMs % 1000;
  const totalSec = Math.floor(totalMs / 1000);
  const s = totalSec % 60;
  const totalMin = Math.floor(totalSec / 60);
  const m = totalMin % 60;
  const h = Math.floor(totalMin / 60);
  return `${h.toString().padStart(2, "0")}:${m.toString().padStart(2, "0")}:${s.toString().padStart(2, "0")}${sep}${ms.toString().padStart(3, "0")}`;
}

export function serializeWebVTT(cues: readonly IdeTimelineCue[], language = "en"): string {
  const lines = ["WEBVTT"];
  if (language.trim()) lines.push(`Language: ${language.trim()}`);
  lines.push("");
  cues.forEach((c, idx) => {
    lines.push(String(idx + 1));
    lines.push(`${formatTimestamp(c.startSec, ".")} --> ${formatTimestamp(c.endSec, ".")}`);
    lines.push(escapeWebVTTText(c.text));
    lines.push("");
  });
  return lines.join("\n");
}

export function serializeSRT(cues: readonly IdeTimelineCue[]): string {
  const lines: string[] = [];
  cues.forEach((c, idx) => {
    lines.push(String(idx + 1));
    lines.push(`${formatTimestamp(c.startSec, ",")} --> ${formatTimestamp(c.endSec, ",")}`);
    lines.push(c.text.replaceAll("-->", "->"));
    lines.push("");
  });
  return lines.join("\n");
}

function parseTimestampToSec(raw: string): number {
  const normalized = raw.trim().replace(",", ".");
  const parts = normalized.split(":");
  if (parts.length === 2) {
    const m = Number(parts[0]);
    const s = Number(parts[1]);
    return Number.isFinite(m) && Number.isFinite(s) ? m * 60 + s : NaN;
  }
  if (parts.length === 3) {
    const h = Number(parts[0]);
    const m = Number(parts[1]);
    const s = Number(parts[2]);
    return Number.isFinite(h) && Number.isFinite(m) && Number.isFinite(s) ? h * 3600 + m * 60 + s : NaN;
  }
  return NaN;
}

export function parseSubtitlesText(raw: string, defaultSceneId = "scene-1"): IdeTimelineCue[] {
  const cleaned = raw.replace(/^\uFEFF/, "").replaceAll("\r\n", "\n");
  const blocks = cleaned.split(/\n{2,}/);
  const cues: IdeTimelineCue[] = [];
  let idx = 1;
  for (const block of blocks) {
    const lines = block.split("\n").map((l) => l.trimEnd()).filter(Boolean);
    if (lines.length === 0) continue;
    if (lines[0].startsWith("WEBVTT") || lines[0].startsWith("NOTE")) continue;
    const arrowLineIdx = lines.findIndex((l) => l.includes("-->"));
    if (arrowLineIdx < 0) continue;
    const [startRaw, endRawWithSettings] = lines[arrowLineIdx].split("-->");
    const endRaw = endRawWithSettings.trim().split(/\s+/)[0] ?? "";
    const startSec = parseTimestampToSec(startRaw);
    const endSec = parseTimestampToSec(endRaw);
    if (!Number.isFinite(startSec) || !Number.isFinite(endSec) || endSec <= startSec || startSec < 0) {
      throw new Error(`Invalid subtitle timing near "${lines[arrowLineIdx]}"`);
    }
    const text = lines.slice(arrowLineIdx + 1).join("\n").trim();
    if (!text) continue;
    const lower = text.toLowerCase();
    if (lower.includes("<script") || lower.includes("javascript:")) {
      throw new Error("Unsafe script content rejected in subtitle import");
    }
    cues.push({
      id: `cue-${idx++}`,
      sceneId: defaultSceneId,
      startSec,
      endSec,
      text,
    });
  }
  return cues;
}

export function roundToFrame(sec: number, fps: number): number {
  const f = fps > 0 ? fps : 24;
  return Math.round(sec * f) / f;
}

export function splitCue(cue: IdeTimelineCue, newId: string): [IdeTimelineCue, IdeTimelineCue] {
  const mid = Number(((cue.startSec + cue.endSec) / 2).toFixed(3));
  const words = cue.text.trim().split(/\s+/);
  const half = Math.max(1, Math.ceil(words.length / 2));
  const leftText = words.slice(0, half).join(" ") || cue.text;
  const rightText = words.slice(half).join(" ") || cue.text;
  return [
    { ...cue, endSec: mid, text: leftText },
    { id: newId, sceneId: cue.sceneId, startSec: mid, endSec: cue.endSec, text: rightText },
  ];
}

export function mergeCues(first: IdeTimelineCue, second: IdeTimelineCue): IdeTimelineCue {
  return {
    ...first,
    startSec: Math.min(first.startSec, second.startSec),
    endSec: Math.max(first.endSec, second.endSec),
    text: `${first.text.trim()} ${second.text.trim()}`.trim(),
  };
}
