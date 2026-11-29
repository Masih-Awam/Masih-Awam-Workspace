import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { intervalProblem } from "../../src/domain/durations";
import { upgradeProjects } from "../../src/domain/migrate";
import type { TimerElement } from "../../src/domain/model";
import { cronProblem, describeSchedule, legacyCron, scheduleProblem } from "../../src/domain/timers";
import { validateProject } from "../../src/domain/validate";

describe("timers", () => {
  it("says what a schedule does in a sentence", () => {
    expect(describeSchedule({ schedule: "whenPublished", time: "", cron: "" })).toBe("Runs once, each time the project is published.");
    expect(describeSchedule({ schedule: "daily", time: "08:00", cron: "" })).toBe("Runs every day at 08:00.");
    expect(describeSchedule({ schedule: "daily", time: "", cron: "" })).toBe("Runs every day at the time you set.");
    expect(describeSchedule({ schedule: "cron", time: "", cron: " 0 8 * * * " })).toBe("Runs on the cron schedule 0 8 * * *.");
    expect(describeSchedule({ schedule: "cron", time: "", cron: "0 8" })).toBe("Runs on the cron schedule you enter.");
  });
  it("checks that a cron expression has five fields made of the characters cron allows", () => {
    expect(cronProblem("0 8 * * *")).toBeNull();
    expect(cronProblem("*/15 9-17 * * MON-FRI")).toBeNull();
    expect(cronProblem("  ")).toBe("Enter a cron expression.");
    expect(cronProblem("0 8 * *")).toMatch(/five fields/);
    expect(cronProblem("0 8 * * * *")).toMatch(/five fields/);
    expect(cronProblem("0 8 * * $")).toMatch(/can only hold/);
    expect(scheduleProblem({ schedule: "daily", time: "", cron: "nonsense" })).toBeNull();
    expect(scheduleProblem({ schedule: "cron", time: "", cron: "nonsense" })).toMatch(/five fields/);
  });
  it("keeps a wait to a whole number between ten seconds and a day", () => {
    expect(intervalProblem(5, "minutes")).toBeNull();
    expect(intervalProblem(10, "seconds")).toBeNull();
    expect(intervalProblem(24, "hours")).toBeNull();
    expect(intervalProblem(5, "seconds")).toBe("Wait at least 10 seconds between runs.");
    expect(intervalProblem(25, "hours")).toBe("Wait at most 24 hours.");
    expect(intervalProblem(1.5, "minutes")).toBe("Enter a whole number, such as 5.");
    expect(intervalProblem(0, "minutes")).toBe("Enter a whole number, such as 5.");
  });
  it("flags a timer whose cron expression is wrong in TrueChange", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const action = buildElement("serverAction", "Act");
    const timer = { ...(buildElement("timer", "T") as TimerElement), actionId: action.id, schedule: "cron" as const, cron: "0 8" };
    project.elements = [action, timer];
    expect(validateProject(project).map((issue) => issue.message)).toContain('Timer "T": Use five fields: minute, hour, day of month, month, day of week.');
    project.elements = [action, { ...timer, cron: "0 8 * * *" }];
    expect(validateProject(project)).toEqual([]);
  });
});

describe("a timer saved with a schedule that was taken out", () => {
  it("turns a weekly timer into cron on Monday at its time, and a repeating one into the cron that repeats", () => {
    expect(legacyCron({ schedule: "weekly", time: "08:30" })).toBe("30 8 * * 1");
    expect(legacyCron({ schedule: "weekly", time: "" })).toBe("0 8 * * 1");
    expect(legacyCron({ schedule: "interval", every: 5, unit: "minutes" })).toBe("*/5 * * * *");
    expect(legacyCron({ schedule: "interval", every: 1, unit: "minutes" })).toBe("* * * * *");
    expect(legacyCron({ schedule: "interval", every: 90, unit: "minutes" })).toBe("0 */2 * * *");
    expect(legacyCron({ schedule: "interval", every: 2, unit: "hours" })).toBe("0 */2 * * *");
    expect(legacyCron({ schedule: "interval", every: 1, unit: "hours" })).toBe("0 * * * *");
    expect(legacyCron({ schedule: "interval", every: 24, unit: "hours" })).toBe("0 0 * * *");
    // Cron has no seconds, so a wait in seconds rounds up to whole minutes.
    expect(legacyCron({ schedule: "interval", every: 30, unit: "seconds" })).toBe("* * * * *");
    expect(legacyCron({ schedule: "interval", every: 150, unit: "seconds" })).toBe("*/3 * * * *");
    for (const kept of ["whenPublished", "daily", "cron"]) expect(legacyCron({ schedule: kept })).toBeNull();
  });
  it("is migrated when saved projects are upgraded, and the fields of the removed schedule are dropped", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const fresh = buildElement("timer", "T") as TimerElement;
    const saved = (change: Record<string, unknown>) => ({ ...project, elements: [{ ...fresh, ...change } as never] });
    const timerOf = (change: Record<string, unknown>) => upgradeProjects([saved(change)])[0].elements.find((element) => element.kind === "timer") as TimerElement;
    expect(timerOf({ schedule: "weekly", time: "09:15" })).toMatchObject({ schedule: "cron", cron: "15 9 * * 1" });
    const repeating = timerOf({ schedule: "interval", every: 15, unit: "minutes", skipIfRunning: true });
    expect(repeating).toMatchObject({ schedule: "cron", cron: "*/15 * * * *" });
    expect(["every", "unit", "skipIfRunning"].some((key) => key in repeating)).toBe(false);
    expect(timerOf({ schedule: "daily", time: "07:00" })).toMatchObject({ schedule: "daily", time: "07:00" });
    expect(timerOf({ schedule: "cron", cron: "0 3 * * *" })).toMatchObject({ schedule: "cron", cron: "0 3 * * *" });
    const again = upgradeProjects([{ ...project, elements: [repeating as never] }])[0].elements.find((element) => element.kind === "timer");
    expect(again).toEqual(repeating);
  });
});
