import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { Schedule, TimerElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { EditableTitle } from "./EditableTitle";

const SCHEDULES: readonly { id: Schedule; label: string }[] = [
  { id: "whenPublished", label: "When published" },
  { id: "daily", label: "Daily" },
  { id: "weekly", label: "Weekly" },
  { id: "cron", label: "Custom (cron)" },
];

export function TimerEditor({ project, element }: { project: Project; element: TimerElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (patch: Partial<TimerElement>) =>
    updateElement<TimerElement>(project.id, element.id, (current) => ({ ...current, ...patch }));
  const actions = project.elements.filter((entry) => entry.kind === "serverAction");

  return (
    <div className="h-full max-w-lg overflow-y-auto p-4">
      <div className="mb-4 flex items-center gap-2">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">Timer</span>
      </div>
      <div className="grid gap-4">
        <div className="grid gap-2">
          <Label>Server Action</Label>
          <Select value={element.actionId} onValueChange={(actionId) => update({ actionId })}>
            <SelectTrigger size="sm" className="w-full" aria-label="Server Action">
              <SelectValue placeholder="Select action" />
            </SelectTrigger>
            <SelectContent>
              {actions.map((action) => (
                <SelectItem key={action.id} value={action.id}>
                  {action.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-2">
          <Label>Schedule</Label>
          <Select
            value={element.schedule}
            onValueChange={(schedule) => update({ schedule: schedule as Schedule })}
          >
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
        {(element.schedule === "daily" || element.schedule === "weekly") && (
          <div className="grid gap-2">
            <Label htmlFor="timer-time">Time</Label>
            <Input
              id="timer-time"
              type="time"
              value={element.time}
              onChange={(e) => update({ time: e.target.value })}
            />
          </div>
        )}
        {element.schedule === "cron" && (
          <div className="grid gap-2">
            <Label htmlFor="timer-cron">Cron expression</Label>
            <Input
              id="timer-cron"
              className="font-mono"
              placeholder="0 8 * * *"
              value={element.cron}
              onChange={(e) => update({ cron: e.target.value })}
            />
          </div>
        )}
        <div className="grid gap-2">
          <Label htmlFor="timer-timeout">Timeout (minutes)</Label>
          <Input
            id="timer-timeout"
            type="number"
            min={1}
            value={element.timeoutMinutes}
            onChange={(e) => update({ timeoutMinutes: Number(e.target.value) })}
          />
        </div>
      </div>
    </div>
  );
}
