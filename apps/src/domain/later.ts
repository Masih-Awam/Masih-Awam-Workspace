import type { IntervalUnit } from "./model";
import { INTERVAL_UNITS, intervalProblem, secondsIn } from "./durations";

export const BACKOFFS = ["exponential", "fixed"] as const;
export type Backoff = (typeof BACKOFFS)[number];

/** What a Run Later node does when a setting is left alone. Kept as text, like every setting of a node. */
export const LATER_DEFAULTS = {
  wait: "30",
  waitUnit: "seconds",
  backoff: "exponential",
  maxWait: "5",
  maxWaitUnit: "minutes",
  attempts: "10",
} as const;

export type LaterKey = keyof typeof LATER_DEFAULTS;

/** A setting of a Run Later node, or its default when it was not set. */
export const laterSetting = (props: Readonly<Record<string, string>>, key: LaterKey): string => props[key] ?? LATER_DEFAULTS[key];

export interface LaterSettings {
  wait: number;
  waitUnit: IntervalUnit;
  backoff: Backoff;
  maxWait: number;
  maxWaitUnit: IntervalUnit;
  attempts: number;
}

const unitOf = (value: string, fallback: IntervalUnit): IntervalUnit => INTERVAL_UNITS.find((unit) => unit.id === value)?.id ?? fallback;

export function readLater(props: Readonly<Record<string, string>>): LaterSettings {
  const get = (key: LaterKey) => laterSetting(props, key);
  return {
    wait: Number(get("wait")),
    waitUnit: unitOf(get("waitUnit"), "seconds"),
    backoff: BACKOFFS.find((entry) => entry === get("backoff")) ?? "exponential",
    maxWait: Number(get("maxWait")),
    maxWaitUnit: unitOf(get("maxWaitUnit"), "minutes"),
    attempts: Number(get("attempts")),
  };
}

const MAX_ATTEMPTS = 100;

/** What is wrong with a Run Later node's wait, backoff and number of attempts. */
export function laterProblems(props: Readonly<Record<string, string>>): string[] {
  const settings = readLater(props);
  const problems: string[] = [];
  const wait = intervalProblem(settings.wait, settings.waitUnit);
  if (wait) problems.push(`The first wait: ${wait}`);
  if (settings.backoff === "exponential") {
    const longest = intervalProblem(settings.maxWait, settings.maxWaitUnit);
    if (longest) problems.push(`The longest wait: ${longest}`);
    else if (!wait && secondsIn(settings.maxWait, settings.maxWaitUnit) < secondsIn(settings.wait, settings.waitUnit)) {
      problems.push("The longest wait cannot be shorter than the first wait.");
    }
  }
  if (!Number.isInteger(settings.attempts) || settings.attempts < 1 || settings.attempts > MAX_ATTEMPTS) {
    problems.push(`Max attempts must be a whole number from 1 to ${MAX_ATTEMPTS}.`);
  }
  return problems;
}

/** Seconds to wait before the given attempt (1 for the first). Exponential doubles each time, up to the longest wait. */
export function laterWaitSeconds(settings: LaterSettings, attempt: number): number {
  const first = secondsIn(settings.wait, settings.waitUnit);
  if (settings.backoff === "fixed") return first;
  return Math.min(secondsIn(settings.maxWait, settings.maxWaitUnit), first * 2 ** (attempt - 1));
}

/**
 * Which attempt a run scheduled now is. A run that was not scheduled is attempt 0, so scheduling the same action
 * again counts attempt 1, and each time that action schedules itself the count goes up. Another action starts at 1.
 */
export const nextAttempt = (current: number, sameAction: boolean): number => (sameAction ? current + 1 : 1);

/** A length of time for a log line or a sentence: 45s, 1m 30s, 2h. */
export function formatSeconds(total: number): string {
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = Math.round(total % 60);
  return [hours ? `${hours}h` : "", minutes ? `${minutes}m` : "", seconds || (!hours && !minutes) ? `${seconds}s` : ""].filter(Boolean).join(" ");
}

/** The waits a chain of attempts goes through, as a sentence. Some random jitter is added to each, so runs do not line up. */
export function describeLater(props: Readonly<Record<string, string>>): string {
  if (laterProblems(props).length > 0) return "";
  const settings = readLater(props);
  const waits = Array.from({ length: Math.min(settings.attempts, 6) }, (_, index) => formatSeconds(laterWaitSeconds(settings, index + 1)));
  const more = settings.attempts > waits.length ? ", and so on" : "";
  return `Waits ${waits.join(", then ")}${more}. Allows up to ${settings.attempts} ${settings.attempts === 1 ? "attempt" : "attempts"}. A little random jitter is added to each wait.`;
}
