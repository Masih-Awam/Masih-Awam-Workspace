import { Plus, Trash2 } from "lucide-react";
import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { createId } from "@/domain/ids";
import type { BlockElement, Parameter, ScreenElement, UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { entityChoices } from "@/domain/sharing";
import { structuresFor } from "@/domain/service-imports";
import { isStructureAllowedIn } from "@/domain/types";
import { retype } from "@/domain/types";
import { handlerChoices, lifecycleFor, newBlockEvent, patchBlockEvent, removeBlockEvent, setEventParams, setHandler } from "@/domain/ui";
import { useProjectsStore } from "@/shared/state/projects-store";
import { TypeSelect } from "../editors/TypeSelect";
import { Row } from "./PropertyRow";

const NONE = "__none__";

/**
 * What a screen or block holds apart from its widgets. A screen has an address and who may open it. Both have a
 * Client Action to run at each moment of their life, and a block has the events it tells its parent about.
 */
export function UiProperties({ project, element }: { project: Project; element: UiElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const update = (change: (current: UiElement) => UiElement) => updateElement<UiElement>(project.id, element.id, change);
  const choices = handlerChoices(project.elements, element);
  const structures = structuresFor(project, projects).filter((entry) => isStructureAllowedIn(entry.layer, "logic")).map(({ id, name }) => ({ id, name }));

  return (
    <div className="pb-16">
      {element.kind === "screen" && (
        <>
          <Row label="Address">
            <Input aria-label="Address" className="h-8 bg-secondary/60 px-2.5 font-mono text-[11px]" value={element.route} onChange={(event) => update((current) => ({ ...(current as ScreenElement), route: event.target.value }))} />
          </Row>
          <Row label="Who can open">
            <Select value={element.access} onValueChange={(access) => update((current) => ({ ...(current as ScreenElement), access: access as ScreenElement["access"] }))}>
              <SelectTrigger size="sm" className="h-8 w-full bg-secondary/60 text-xs" aria-label="Who can open the screen">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="anyone">Anyone</SelectItem>
                <SelectItem value="signedIn">People who are signed in</SelectItem>
              </SelectContent>
            </Select>
          </Row>
        </>
      )}

      <div className="border-b border-border/70 px-4 py-3">
        <div className="flex items-center gap-1 pb-2 text-xs font-semibold text-foreground">
          Lifecycle
          <InfoTip label="About the lifecycle">Pick the Client Action to run at each moment. Its own actions come first, then the shared ones. Run in the editor goes through them in order.</InfoTip>
        </div>
        <div className="grid gap-2.5">
          {lifecycleFor(element.kind).map((event) => (
            <div key={event.id} className="grid gap-1.5 text-xs">
              <span className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground" title={event.hint}>
                {event.label}
              </span>
              <SearchableSelect
                label={`${event.label} action`}
                value={element.handlers[event.id] ?? NONE}
                placeholder="Nothing"
                options={[{ value: NONE, label: "Nothing" }, ...choices.map((choice) => ({ value: choice.id, label: choice.own ? `${choice.name} (own)` : choice.name }))]}
                onChange={(id) => update((current) => setHandler(current, event.id, id === NONE ? undefined : id))}
              />
            </div>
          ))}
        </div>
      </div>

      {element.kind === "block" && (
        <div className="grid gap-2.5 border-b border-border/70 px-4 py-3">
          <div className="flex items-center gap-1 text-xs font-semibold text-foreground">
            Events
            <InfoTip label="About events">A block tells its parent what happened by triggering an event, with Trigger Event in one of its own actions. A mandatory event must be handled wherever the block is used.</InfoTip>
          </div>
          {element.events.map((event) => (
            <div key={event.id} className="grid gap-2 rounded border p-2">
              <div className="flex items-center gap-1">
                <Input aria-label="Event name" className="h-7" value={event.name} onChange={(e) => update((current) => patchBlockEvent(current as BlockElement, event.id, { name: e.target.value }))} />
                <Button variant="ghost" size="icon-sm" aria-label={`Delete ${event.name}`} onClick={() => update((current) => removeBlockEvent(current as BlockElement, event.id))}>
                  <Trash2 className="size-4" />
                </Button>
              </div>
              <label className="flex items-center gap-2 text-xs">
                <Checkbox checked={event.mandatory} onCheckedChange={(checked) => update((current) => patchBlockEvent(current as BlockElement, event.id, { mandatory: checked === true }))} />
                Mandatory: every use of the block must handle it
              </label>
              {(event.params ?? []).map((param) => (
                <div key={param.id} className="grid gap-1 rounded bg-muted/40 p-1.5">
                  <div className="flex items-center gap-1">
                    <Input
                      aria-label={`${event.name} parameter name`}
                      className="h-7"
                      value={param.name}
                      onChange={(e) => update((current) => setEventParams(current as BlockElement, event.id, (event.params ?? []).map((entry) => (entry.id === param.id ? { ...entry, name: e.target.value } : entry))))}
                    />
                    <Button variant="ghost" size="icon-sm" aria-label={`Remove ${param.name}`} onClick={() => update((current) => setEventParams(current as BlockElement, event.id, (event.params ?? []).filter((entry) => entry.id !== param.id)))}>
                      <Trash2 className="size-4" />
                    </Button>
                  </div>
                  <TypeSelect
                    label={`${param.name} type`}
                    value={param}
                    layer="logic"
                    mode="structured"
                    structures={structures}
                    entities={entityChoices(project, projects)}
                    onChange={(type) => update((current) => setEventParams(current as BlockElement, event.id, (event.params ?? []).map((entry) => (entry.id === param.id ? retype(entry, type) : entry))))}
                  />
                </div>
              ))}
              <Button
                variant="ghost"
                size="xs"
                className="justify-self-start"
                onClick={() => {
                  const currentParams = event.params ?? [];
                  const parameter: Parameter = { id: createId(), name: `Param${currentParams.length + 1}`, dataType: "structure" };
                  update((current) => setEventParams(current as BlockElement, event.id, [...currentParams, parameter]));
                }}
              >
                <Plus className="size-3.5" /> Add what it carries
              </Button>
            </div>
          ))}
          <Button variant="outline" size="sm" onClick={() => update((current) => ({ ...(current as BlockElement), events: [...(current as BlockElement).events, newBlockEvent(current as BlockElement)] }))}>
            <Plus className="size-4" /> Add event
          </Button>
        </div>
      )}
    </div>
  );
}
