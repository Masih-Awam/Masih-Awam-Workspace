import { useState } from "react";
import { Contrast, Settings2 } from "lucide-react";
import { uploadProjectAsset } from "@/adapters/assets-api";
import { WIDGET_ICONS } from "../editors/ui/widget-style";
import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { scopeForWidget } from "@/domain/expression-catalog";
import type { AssetElement, BlockElement, UiElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { handlerChoices } from "@/domain/ui";
import { WIDGET_DEFS, blockReaches, blockUses, classesOf, componentOf, instanceHandler, instanceInput, patchWidget, propsOf, resetToComponent, type WidgetField } from "@/domain/widgets";
import { withDesignSystem } from "@/domain/design-system";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
import { DataSelect } from "../expression/DataSelect";
import { ExpressionField } from "../expression/ExpressionField";
import { Row } from "./PropertyRow";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";
import { ClassStyleEditor } from "./ClassStyleEditor";

const NONE = "__none__";

/** The settings of the widget selected in a screen or block, as its type declares them. */
export function WidgetProperties({ project: own, owner, widget }: { project: Project; owner: UiElement; widget: Widget }) {
  const addElement = useProjectsStore((state) => state.addElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  // A use of a component of the project's Design System finds it as if it were the project's own.
  const project = withDesignSystem(own, projects);
  const def = WIDGET_DEFS[widget.type];
  const styled = def.styleSupports.length > 0;
  // A use of a UI Component shows what the component sets, besides what it set itself.
  const component = componentOf(widget, project.elements);
  const props = propsOf(widget, project.elements);
  const classes = classesOf(widget, project, tailwindTheme);
  const Icon = WIDGET_ICONS[widget.type];
  const scope = scopeForWidget(project, owner, widget.id, projects);
  const patch = (change: Parameters<typeof patchWidget>[2]) => updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, change));
  const setProp = (key: string, value: string) => patch({ props: { [key]: value } });
  const actions = handlerChoices(project.elements, owner).map((choice) => ({ value: choice.id, label: choice.own ? `${choice.name} (own)` : choice.name }));
  const screens = project.elements.filter((element) => element.kind === "screen");
  const assets = project.elements.filter((element): element is AssetElement => element.kind === "asset");
  const uses = blockUses(project.elements);
  // A block cannot hold itself, and one that holds this one cannot be put inside it.
  const blocks = project.elements.filter((element): element is BlockElement => element.kind === "block" && element.id !== owner.id && !blockReaches(uses, element.id, owner.id));
  const chosenBlock = widget.type === "blockInstance" ? project.elements.find((element): element is BlockElement => element.kind === "block" && element.id === props.blockId) : undefined;

  const actionPicker = (key: string, label: string) => (
    <SearchableSelect
      label={label}
      value={props[key] || NONE}
      placeholder="Nothing"
      options={[{ value: NONE, label: "Nothing" }, ...actions]}
      onChange={(id) => setProp(key, id === NONE ? "" : id)}
    />
  );

  const control = (field: WidgetField) => {
    const value = props[field.key] ?? "";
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
      case "asset":
        return (
          <SearchableSelect
            label={field.label}
            value={value || NONE}
            placeholder="None"
            options={[{ value: NONE, label: "None" }, ...assets.map((asset) => ({ value: asset.id, label: `${asset.name} (${asset.assetKind})` }))]}
            onChange={(id) => setProp(field.key, id === NONE ? "" : id)}
          />
        );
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
    <Tabs defaultValue="settings" className="min-h-full gap-0">
      <div className="flex items-center gap-2 border-b px-3 py-2 text-sm font-semibold"><Icon className="size-4" />{def.label}</div>
      <div className="p-2">
        <TabsList className={`${PANEL_TABS_LIST} grid ${styled ? "grid-cols-2" : "grid-cols-1"}`}>
          <TabsTrigger value="settings" className={PANEL_TAB}><Settings2 className="size-3.5" /> Settings</TabsTrigger>
          {styled && <TabsTrigger value="styles" className={PANEL_TAB}><Contrast className="size-3.5" /> Styles</TabsTrigger>}
        </TabsList>
      </div>
      <TabsContent value="settings" className="mt-0">
      <Row label="Name">
        <Input aria-label="Widget name" className="h-7" value={widget.name} onChange={(event) => patch({ name: event.target.value })} />
      </Row>
      <Row label="Type">
        <span className="text-sm">{def.label}</span>
      </Row>
      {widget.componentId && (
        <Row label="Component">
          <div className="flex items-center gap-2">
            <span className="min-w-0 flex-1 truncate text-sm">{component ? component.name : "Gone"}</span>
            <Button
              type="button"
              variant="outline"
              size="xs"
              disabled={widget.classes === undefined && Object.keys(widget.props).length === 0}
              onClick={() => updateElement<UiElement>(project.id, owner.id, (current) => resetToComponent(current, widget.id))}
            >
              Reset
            </Button>
          </div>
        </Row>
      )}
      {widget.type === "image" && (
        <div className="grid gap-1.5 border-b px-3 py-2 text-sm">
          <label className="grid gap-1.5">
            <span className="text-xs font-medium text-muted-foreground">Upload as Asset</span>
            <input
              type="file"
              disabled={uploading}
              accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml,image/avif"
              onChange={async (event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                if (!file) return;
                setUploading(true);
                setUploadError(null);
                const res = await uploadProjectAsset(own.id, file, file.name);
                setUploading(false);
                if (!res.ok) {
                  setUploadError(res.message);
                  return;
                }
                const created = addElement(own.id, "asset");
                if (created) {
                  updateElement<AssetElement>(own.id, created.id, (current) => ({
                    ...current,
                    assetKind: "image",
                    fileName: res.asset.fileName,
                    mimeType: res.asset.mimeType,
                    storageKey: res.asset.storageKey,
                    size: res.asset.size,
                    dataUrl: undefined,
                    url: undefined,
                  }));
                  patch({ props: { asset: created.id, src: "" } });
                }
              }}
            />
          </label>
          {uploadError && (
            <p role="alert" className="text-xs text-destructive">
              {uploadError}
            </p>
          )}
        </div>
      )}
      {def.fields
        .filter((field) => !(field.manualOnly && (widget.classes !== undefined || widget.componentId)))
        .filter((field) => own.kind !== "uiux" || (field.kind !== "clientAction" && field.kind !== "variable" && field.kind !== "expression" && field.kind !== "block"))
        .map((field) => (
        <div key={field.key} className="grid grid-cols-[6rem_minmax(0,1fr)] items-start gap-2 border-b px-3 py-1.5 text-sm">
          <span className="pt-1 text-muted-foreground">{field.label}</span>
          {control(field)}
        </div>
      ))}
      {widget.type === "blockInstance" && props.blockId && !chosenBlock && (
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
              <ExpressionField label={`${input.name} input`} value={props[instanceInput(input)] ?? ""} scope={scope} onChange={(next) => setProp(instanceInput(input), next)} />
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
      </TabsContent>
      {styled && <TabsContent value="styles" className="mt-0">
        <ClassStyleEditor
          project={project}
          type={widget.type}
          classes={classes}
          defaultClasses={component?.classes ?? def.classes}
          layoutFallback={widget.type === "container" ? props.layout : undefined}
          onChange={(next) => patch({ classes: next })}
        />
      </TabsContent>}
    </Tabs>
  );
}
