import type { TimerElement } from "./model";

type Schedule = Pick<TimerElement, "schedule" | "time" | "cron">;

/** What is wrong with a cron expression's shape: it has five fields, minute to day of week. Null when nothing is. */
export function cronProblem(cron: string): string | null {
  const fields = cron.trim().split(/\s+/).filter(Boolean);
  if (fields.length === 0) return "Enter a cron expression.";
  if (fields.length !== 5) return "Use five fields: minute, hour, day of month, month, day of week.";
  return fields.every((field) => /^[0-9A-Za-z*/,\-?]+$/.test(field)) ? null : "A field can only hold numbers, names, and * / , -.";
}

/** What is wrong with a timer's schedule. Only a cron expression can be wrong. */
export const scheduleProblem = (timer: Schedule): string | null => (timer.schedule === "cron" ? cronProblem(timer.cron) : null);

/** The schedule as a sentence, so what a timer will do is clear without reading the settings. */
export function describeSchedule(timer: Schedule): string {
  switch (timer.schedule) {
    case "whenPublished":
      return "Runs once, each time the project is published.";
    case "daily":
      return `Runs every day at ${timer.time || "the time you set"}.`;
    case "cron":
      return cronProblem(timer.cron) ? "Runs on the cron schedule you enter." : `Runs on the cron schedule ${timer.cron.trim()}.`;
  }
}

const everyMinutes = (minutes: number) => (minutes <= 1 ? "* * * * *" : minutes >= 60 ? "0 * * * *" : `*/${minutes} * * * *`);

/**
 * A timer saved with a schedule that no longer exists, as the cron expression that does the same. A weekly timer
 * had no day, so it becomes Monday. Cron has no seconds, so a wait in seconds rounds up to whole minutes.
 */
export function legacyCron(timer: { schedule: string; time?: string; every?: number; unit?: string }): string | null {
  if (timer.schedule === "weekly") {
    const match = /^(\d{1,2}):(\d{2})$/.exec(timer.time ?? "");
    return match ? `${Number(match[2])} ${Number(match[1])} * * 1` : "0 8 * * 1";
  }
  if (timer.schedule !== "interval") return null;
  const every = Math.max(1, Math.round(timer.every ?? 5));
  if (timer.unit === "seconds") return everyMinutes(Math.ceil(every / 60));
  if (timer.unit === "hours") return every >= 24 ? "0 0 * * *" : every === 1 ? "0 * * * *" : `0 */${every} * * *`;
  return every >= 60 ? (every >= 1440 ? "0 0 * * *" : legacyCron({ schedule: "interval", every: Math.round(every / 60), unit: "hours" })) : everyMinutes(every);
}
