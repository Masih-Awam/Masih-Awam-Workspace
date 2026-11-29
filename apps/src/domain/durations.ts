import type { IntervalUnit } from "./model";

export const INTERVAL_UNITS: readonly { id: IntervalUnit; label: string; seconds: number }[] = [
  { id: "seconds", label: "seconds", seconds: 1 },
  { id: "minutes", label: "minutes", seconds: 60 },
  { id: "hours", label: "hours", seconds: 3600 },
];

/** The shortest a wait may be. A status check every second or two only burns the other side's quota. */
export const MIN_INTERVAL_SECONDS = 10;
const MAX_INTERVAL_SECONDS = 24 * 3600;

export const secondsIn = (every: number, unit: IntervalUnit): number => every * (INTERVAL_UNITS.find((entry) => entry.id === unit)?.seconds ?? 1);

/** What is wrong with a wait: a whole number, not under ten seconds, and not over a day. Null when nothing is. */
export function intervalProblem(every: number, unit: IntervalUnit): string | null {
  if (!Number.isInteger(every) || every < 1) return "Enter a whole number, such as 5.";
  const seconds = secondsIn(every, unit);
  if (seconds < MIN_INTERVAL_SECONDS) return `Wait at least ${MIN_INTERVAL_SECONDS} seconds between runs.`;
  if (seconds > MAX_INTERVAL_SECONDS) return "Wait at most 24 hours.";
  return null;
}
