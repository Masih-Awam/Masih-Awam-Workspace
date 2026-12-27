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
  sceneId?: string;
  startSec: number;
  endSec: number;
  text: string;
}

export interface IdeMediaTimeline {
  schemaVersion: number;
  title?: string;
  language: string;
  fps?: number;
  width?: number;
  height?: number;
  scenes?: IdeTimelineScene[];
  cues: IdeTimelineCue[];
}

export interface IdeTimelineResponse {
  projectId: string;
  revision: number;
  treeDigest: string;
  timelinePath: string;
  timeline: IdeMediaTimeline | null;
}

const INLINE_HANDLER_RE = /\bon[a-z]+\s*=/i;

export function isSafeSubtitleText(raw: string): boolean {
  if (raw.includes("-->")) return false;
  const low = raw.toLowerCase();
  if (low.includes("<script") || low.includes("javascript:") || INLINE_HANDLER_RE.test(low)) {
    return false;
  }
  return true;
}

export function validateSubtitleCues(cues: readonly IdeTimelineCue[]): string[] {
  const errors: string[] = [];
  const ids = new Set<string>();
  for (let i = 0; i < cues.length; i++) {
    const c = cues[i];
    if (!c.id.trim()) {
      errors.push(`Cue #${i + 1} is missing an ID.`);
    } else if (ids.has(c.id)) {
      errors.push(`Duplicate cue ID "${c.id}".`);
    }
    ids.add(c.id);

    if (!Number.isFinite(c.startSec) || !Number.isFinite(c.endSec) || c.startSec < 0 || c.endSec <= c.startSec) {
      errors.push(`Cue "${c.id || i + 1}" has an invalid time range (${c.startSec}s – ${c.endSec}s).`);
    }
    if (!c.text.trim()) {
      errors.push(`Cue "${c.id || i + 1}" has empty subtitle text.`);
    } else if (!isSafeSubtitleText(c.text)) {
      errors.push(`Cue "${c.id || i + 1}" contains disallowed HTML/script or "-->" separator.`);
    }
    if (i > 0) {
      const prev = cues[i - 1];
      if (c.startSec + 1e-6 < prev.startSec) {
        errors.push(`Cue "${c.id}" starts before previous cue "${prev.id}".`);
      } else if (prev.endSec > c.startSec + 1e-6) {
        errors.push(`Cue "${prev.id}" overlaps cue "${c.id}" (${prev.endSec.toFixed(2)}s > ${c.startSec.toFixed(2)}s).`);
      }
    }
  }
  return errors;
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

export function formatTimecodeShort(sec: number): string {
  const safe = Number.isFinite(sec) && sec >= 0 ? sec : 0;
  const mins = Math.floor(safe / 60);
  const rem = (safe % 60).toFixed(2).padStart(5, "0");
  return `${mins.toString().padStart(2, "0")}:${rem}`;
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

export function parseSubtitlesText(raw: string): IdeTimelineCue[] {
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
    if (!isSafeSubtitleText(text)) {
      throw new Error("Unsafe script or disallowed content rejected in subtitle import");
    }
    cues.push({
      id: `cue-${idx++}`,
      startSec: Number(startSec.toFixed(3)),
      endSec: Number(endSec.toFixed(3)),
      text,
    });
  }
  if (cues.length === 0) {
    throw new Error("No valid SRT or WebVTT subtitle cues found in file.");
  }
  const errs = validateSubtitleCues(cues);
  if (errs.length > 0) {
    throw new Error(errs[0]);
  }
  return cues;
}

export function splitCue(
  cue: IdeTimelineCue,
  newId: string,
  splitAtSec?: number,
): [IdeTimelineCue, IdeTimelineCue] {
  const minMargin = 0.05;
  const usePlayhead =
    typeof splitAtSec === "number" &&
    Number.isFinite(splitAtSec) &&
    splitAtSec > cue.startSec + minMargin &&
    splitAtSec < cue.endSec - minMargin;
  const mid = Number((usePlayhead ? splitAtSec : (cue.startSec + cue.endSec) / 2).toFixed(3));
  const words = cue.text.trim().split(/\s+/);
  const half = Math.max(1, Math.ceil(words.length / 2));
  const leftText = words.slice(0, half).join(" ") || cue.text;
  const rightText = words.slice(half).join(" ") || cue.text;
  return [
    { ...cue, endSec: mid, text: leftText },
    { ...cue, id: newId, startSec: mid, endSec: cue.endSec, text: rightText },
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
