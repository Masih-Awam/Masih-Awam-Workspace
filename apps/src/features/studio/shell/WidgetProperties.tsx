import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Input } from "@/components/ui/input";
import { scopeForWidget } from "@/domain/expression-catalog";
import type { BlockElement, UiElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { handlerChoices } from "@/domain/ui";
import { WIDGET_DEFS, blockReaches, blockUses, instanceHandler, instanceInput, patchWidget, type WidgetField } from "@/domain/widgets";
import { useProjectsStore } from "@/store/projects-store";
import { DataSelect } from "../expression/DataSelect";
import { ExpressionField } from "../expression/ExpressionField";
import { Row } from "./PropertyRow";

const NONE = "__none__";

/** The settings of the widget selected in a screen or block, as its type declares them. */
export function WidgetProperties({ project, owner, widget }: { project: Project; owner: UiElement; widget: Widget }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const def = WIDGET_DEFS[widget.type];
  const scope = scopeForWidget(project, owner, widget.id, projects);
  const patch = (change: { name?: string; props?: Record<string, string> }) => updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, change));
  const setProp = (key: string, value: string) => patch({ props: { [key]: value } });
  const actions = handlerChoices(project.elements, owner).map((choice) => ({ value: choice.id, label: choice.own ? `${choice.name} (own)` : choice.name }));
  const screens = project.elements.filter((element) => element.kind === "screen");
  const uses = blockUses(project.elements);
  // A block cannot hold itself, and one that holds this one cannot be put inside it.
  const blocks = project.elements.filter((element): element is BlockElement => element.kind === "block" && element.id !== owner.id && !blockReaches(uses, element.id, owner.id));
  const chosenBlock = widget.type === "blockInstance" ? project.elements.find((element): element is BlockElement => element.kind === "block" && element.id === widget.props.blockId) : undefined;

  const actionPicker = (key: string, label: string) => (
    <SearchableSelect
      label={label}
      value={widget.props[key] || NONE}
      placeholder="Nothing"
      options={[{ value: NONE, label: "Nothing" }, ...actions]}
      onChange={(id) => setProp(key, id === NONE ? "" : id)}
    />
  );

  const control = (field: WidgetField) => {
    const value = widget.props[field.key] ?? "";
    switch (field.kind) {
      case "text":
        return <Input aria-label={field.label} className="h-7 text-xs" value={value} onChange={(event) => setProp(field.key, event.target.value)} />;
      case "expression":
        return <ExpressionField label={field.label} value={value} scope={scope} onChange={(next) => setProp(field.key, next)} />;
      case "variable":
        return <DataSelect label={field.label} value={value} scope={scope} placeholder={field.placeholder ?? "Select data"} onChange={(next) => setProp(field.key, next)} />;
      case "clientAction":
        return actionPicker(field.key, field.label);
      case "screen":
        return <SearchableSelect label={field.label} value={value || undefined} placeholder="Select screen" options={screens.map((screen) => ({ value: screen.id, label: screen.name }))} onChange={(id) => setProp(field.key, id)} />;
      case "block":
        // Another block has other inputs and events, so what was set for the old one no longer applies.
        return (
          <SearchableSelect
            label={field.label}
            value={value || undefined}
            placeholder="Select block"
            options={blocks.map((block) => ({ value: block.id, label: block.name }))}
            onChange={(id) =>
              patch({ props: { blockId: id, ...Object.fromEntries(Object.keys(widget.props).filter((key) => key.startsWith("in:") || key.startsWith("on:")).map((key) => [key, ""])) } })
            }
          />
        );
      case "choice":
        return (
          <SearchableSelect
            label={field.label}
            value={value || field.options?.[0]?.id}
            options={(field.options ?? []).map((option) => ({ value: option.id, label: option.label }))}
            onChange={(id) => setProp(field.key, id)}
          />
        );
    }
  };

  return (
    <>
      <Row label="Name">
        <Input aria-label="Widget name" className="h-7" value={widget.name} onChange={(event) => patch({ name: event.target.value })} />
      </Row>
      <Row label="Type">
        <span className="text-sm">{def.label}</span>
      </Row>
      {def.fields.map((field) => (
        <div key={field.key} className="grid grid-cols-[6rem_minmax(0,1fr)] items-start gap-2 border-b px-3 py-1.5 text-sm">
          <span className="pt-1 text-muted-foreground">{field.label}</span>
          {control(field)}
        </div>
      ))}
      {widget.type === "blockInstance" && widget.props.blockId && !chosenBlock && (
        <p role="status" className="border-b px-3 py-2 text-xs text-muted-foreground">
          This Block source is missing. Choose another source above or remove this instance from List View.
        </p>
      )}
      {chosenBlock && chosenBlock.inputs.length > 0 && (
        <div className="grid gap-2 border-b px-3 py-2">
          <div className="flex items-center gap-1 text-sm font-medium">
            Inputs
            <InfoTip label="About inputs">What this use of the block is given. The block reads them and cannot change them.</InfoTip>
          </div>
          {chosenBlock.inputs.map((input) => (
            <div key={input.id} className="grid gap-1">
              <span className="text-xs text-muted-foreground">{input.name}</span>
              <ExpressionField label={`${input.name} input`} value={widget.props[instanceInput(input)] ?? ""} scope={scope} onChange={(next) => setProp(instanceInput(input), next)} />
            </div>
          ))}
        </div>
      )}
      {chosenBlock && chosenBlock.events.length > 0 && (
        <div className="grid gap-2 border-b px-3 py-2">
          <div className="flex items-center gap-1 text-sm font-medium">
            Events
            <InfoTip label="About events">What runs when the block tells this screen something happened. A mandatory event must have one.</InfoTip>
          </div>
          {chosenBlock.events.map((event) => (
            <div key={event.id} className="grid gap-1">
              <span className="text-xs text-muted-foreground">
                {event.name}
                {event.mandatory && " (mandatory)"}
              </span>
              {actionPicker(instanceHandler(event.id), `${event.name} handler`)}
            </div>
          ))}
        </div>
      )}
    </>
  );
}
