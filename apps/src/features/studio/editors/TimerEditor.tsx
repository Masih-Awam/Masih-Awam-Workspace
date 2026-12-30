import { CalendarClock, Play } from "lucide-react";
import type { ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SearchableSelect } from "@/components/searchable-select";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { isServerLogicElement, type Schedule, type TimerElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { describeSchedule, scheduleProblem } from "@/domain/timers";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { startRun } from "../debug";
import { EditableTitle } from "./EditableTitle";

const SCHEDULES: readonly { id: Schedule; label: string }[] = [
  { id: "whenPublished", label: "When published" },
  { id: "daily", label: "Daily" },
  { id: "cron", label: "Custom (cron)" },
];

/** A titled group of settings, like the sections of a service. */
function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title} className="grid gap-3">
      <h3 className="text-sm font-semibold">{title}</h3>
      {children}
    </section>
  );
}

export function TimerEditor({ project, element }: { project: Project; element: TimerElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (patch: Partial<TimerElement>) =>
    updateElement<TimerElement>(project.id, element.id, (current) => ({ ...current, ...patch }));
  const actions = project.elements.filter(isServerLogicElement);
  const running = useStudioStore((state) => state.debugRunning);
  const action = actions.find((entry) => entry.id === element.actionId);
  const problem = scheduleProblem(element);

  return (
    <div className="h-full overflow-y-auto p-4">
      <div className="mb-5 flex max-w-xl flex-wrap items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">Timer</span>
        {/* Runs its Server Action now, and everything that action runs, as the schedule would. */}
        <Button variant="outline" size="xs" className="ml-auto" disabled={running || !action} title={action ? undefined : "Pick a Server Action first"} onClick={() => action && void startRun(project, action)}>
          <Play className="size-3.5" /> Run
        </Button>
      </div>

      <div className="grid max-w-xl gap-6">
        <Section title="Action">
          <SearchableSelect
            label="Server Action or Workflow"
            value={element.actionId || undefined}
            placeholder="Select a Server Action or Workflow to run"
            className="w-full"
            options={actions.map((entry) => ({
              value: entry.id,
              label: entry.kind === "workflow" ? `${entry.name} (Workflow)` : entry.name,
            }))}
            onChange={(actionId) => update({ actionId })}
          />
        </Section>

        <Section title="Schedule">
          <div className="@container">
            <div className="grid gap-3 @lg:grid-cols-[10rem_minmax(0,1fr)]">
            <div className="grid gap-1.5">
              <Label>Repeats</Label>
              <Select value={element.schedule} onValueChange={(schedule) => update({ schedule: schedule as Schedule })}>
                <SelectTrigger size="sm" className="w-full" aria-label="Schedule">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {SCHEDULES.map((schedule) => (
                    <SelectItem key={schedule.id} value={schedule.id}>
                      {schedule.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            {element.schedule === "daily" && (
              <div className="grid gap-1.5">
                <Label htmlFor="timer-time">At</Label>
                <Input id="timer-time" type="time" className="h-8 w-full" value={element.time} onChange={(e) => update({ time: e.target.value })} />
              </div>
            )}
            {element.schedule === "cron" && (
              <div className="grid gap-1.5">
                <Label htmlFor="timer-cron">Cron expression</Label>
                <Input id="timer-cron" className="h-8 font-mono" placeholder="0 8 * * *" aria-invalid={problem !== null} value={element.cron} onChange={(e) => update({ cron: e.target.value })} />
              </div>
            )}
            </div>
          </div>
          <p className={`flex items-start gap-1.5 text-xs ${problem ? "text-destructive" : "text-muted-foreground"}`}>
            <CalendarClock className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            {problem ?? describeSchedule(element)}
          </p>
        </Section>

        <Section title="Limits">
          <div className="grid gap-1.5">
            <Label htmlFor="timer-timeout">Stop a run after</Label>
            <div className="flex items-center gap-2">
              <Input id="timer-timeout" type="number" min={1} className="h-8 w-24" value={element.timeoutMinutes} onChange={(e) => update({ timeoutMinutes: Number(e.target.value) })} />
              <span className="text-sm text-muted-foreground">minutes</span>
            </div>
          </div>
        </Section>
      </div>
    </div>
  );
}
