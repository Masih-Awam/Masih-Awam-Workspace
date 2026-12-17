import { Contrast, Settings2 } from "lucide-react";
import { assetPreviewUrl } from "@/adapters/assets-api";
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
import { shadcnFieldsFor } from "@/domain/shadcn-props";
import { ContainerLayoutControls } from "./ContainerLayoutControls";
import { PhotoUploadField } from "./PhotoUploadField";
import { withDesignSystem } from "@/domain/design-system";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
import { DataSelect } from "../expression/DataSelect";
import { ExpressionField } from "../expression/ExpressionField";
import { Row } from "./PropertyRow";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";
import { ClassStyleEditor } from "./ClassStyleEditor";
import { ShadcnListEditor } from "./ShadcnListEditor";

const NONE = "__none__";

const BRAND_FIELDS: readonly WidgetField[] = [
  { key: "title", label: "App Name", kind: "expression" },
  { key: "subtitle", label: "Subtitle", kind: "expression" },
  { key: "asset", label: "Logo Asset", kind: "asset" },
  { key: "src", label: "Logo URL", kind: "expression", placeholder: 'https://... or "data:image/..."' },
];

const USER_MENU_FIELDS: readonly WidgetField[] = [
  { key: "name", label: "Name", kind: "expression" },
  { key: "email", label: "Email", kind: "expression" },
  { key: "asset", label: "Avatar Asset", kind: "asset" },
  { key: "src", label: "Avatar URL", kind: "expression", placeholder: 'https://... or "data:image/..."' },
  { key: "onClick", label: "On Logout", kind: "clientAction" },
  { key: "screenId", label: "Logout Screen", kind: "screen" },
];

const PASSWORD_GROUP_FIELDS: readonly WidgetField[] = [
  { key: "label", label: "Password Label", kind: "expression", placeholder: '"Password"' },
  { key: "placeholder", label: "Placeholder", kind: "expression", placeholder: '"Create a password"' },
  { key: "confirmLabel", label: "Confirm Label", kind: "expression", placeholder: '"Confirm Password"' },
  { key: "confirmPlaceholder", label: "Confirm Placeholder", kind: "expression", placeholder: '"Re-enter your password"' },
  { key: "minLength", label: "Min Length", kind: "expression", placeholder: "8" },
  { key: "variable", label: "Password Var", kind: "variable" },
  { key: "confirmVariable", label: "Confirm Var", kind: "variable" },
];

const HERO_PHOTO_STYLES = new Set(["style-3", "style-4", "style-5", "style-6"]);

const HERO_STYLE_FIELD: WidgetField = {
  key: "heroStyle",
  label: "Hero Style",
  kind: "choice",
  options: [
    { id: "style-1", label: "Style 1 — Centered Typography (No Photo)" },
    { id: "style-2", label: "Style 2 — Editorial Minimal (No Photo)" },
    { id: "style-3", label: "Style 3 — Split (Photo Right)" },
    { id: "style-4", label: "Style 4 — Split (Photo Left)" },
    { id: "style-5", label: "Style 5 — Full-Bleed Photo" },
    { id: "style-6", label: "Style 6 — Centered + Screenshot" },
  ],
};

const HERO_IMAGE_FIELDS: readonly WidgetField[] = [
  { key: "asset", label: "Hero Asset", kind: "asset" },
  { key: "src", label: "Hero Image URL", kind: "expression", placeholder: '"https://images.unsplash.com/..."' },
  { key: "alt", label: "Image Alt", kind: "expression", placeholder: '"Hero cover photo"' },
];

const HERO_COPY_FIELDS: readonly WidgetField[] = [
  { key: "badge", label: "Badge", kind: "expression", placeholder: '"New · Studio v2.0 is live"' },
  { key: "title", label: "Headline", kind: "expression" },
  { key: "subtitle", label: "Subtitle", kind: "expression" },
  { key: "primaryLabel", label: "Primary CTA", kind: "expression", placeholder: '"Get Started"' },
  { key: "onClick", label: "Primary Action", kind: "clientAction" },
  { key: "screenId", label: "Primary Screen", kind: "screen" },
  { key: "secondaryLabel", label: "Secondary CTA", kind: "expression", placeholder: '"View Live Demo"' },
  { key: "secondaryScreenId", label: "Secondary Screen", kind: "screen" },
];

/** The settings of the widget selected in a screen or block, as its type declares them. */
export function WidgetProperties({ project: own, owner, widget, settingsOnly = false }: { project: Project; owner: UiElement; widget: Widget; settingsOnly?: boolean }) {
  const addElement = useProjectsStore((state) => state.addElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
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
      case "listEditor":
        return <ShadcnListEditor schema={field.listSchema ?? "strings"} value={value} onChange={(next) => setProp(field.key, next)} />;
    }
  };

  return (
    <Tabs defaultValue="settings" className="min-h-full gap-0">
      <div className="flex items-center gap-2 border-b border-border px-4 py-2.5 text-xs font-semibold text-foreground">
        <Icon className="size-3.5 text-ring" />
        {def.label}
      </div>
      {!settingsOnly && (
        <div className="p-2">
          <TabsList className={`${PANEL_TABS_LIST} grid ${styled ? "grid-cols-2" : "grid-cols-1"}`}>
            <TabsTrigger value="settings" className={PANEL_TAB}><Settings2 className="size-3.5" /> Settings</TabsTrigger>
            {styled && <TabsTrigger value="styles" className={PANEL_TAB}><Contrast className="size-3.5" /> Styles</TabsTrigger>}
          </TabsList>
        </div>
      )}
      <TabsContent value="settings" className="mt-0 pb-16">
      <Row label="Name">
        <Input aria-label="Widget name" className="h-8 bg-secondary/60 px-2.5 text-xs" value={widget.name} onChange={(event) => patch({ name: event.target.value })} />
      </Row>
      <Row label="Type">
        <span className="text-xs text-foreground">{def.label}</span>
      </Row>
      {widget.componentId && (
        <Row label="Component">
          <div className="flex items-center gap-2">
            <span className="min-w-0 flex-1 truncate text-xs text-foreground">{component ? component.name : "Gone"}</span>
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
      {(widget.type === "image" ||
        component?.shadcn === "avatar" ||
        (widget.type === "container" &&
          (props.shellRole === "brand" ||
            props.shellRole === "user-menu" ||
            (props.shellRole === "hero" && HERO_PHOTO_STYLES.has(props.heroStyle || "style-1"))))) && (() => {
        const matchedAsset = props.asset ? assets.find((entry) => entry.id === props.asset) : undefined;
        const assetUrl = matchedAsset ? assetPreviewUrl(own.id, matchedAsset) : "";
        const rawSrc = (props.src ?? "").trim().replace(/^"(.*)"$/, "$1");
        const directUrl = /^(https:\/\/|data:image\/|\/)/i.test(rawSrc) ? rawSrc : "";
        const previewUrl = assetUrl || directUrl;
        return (
          <PhotoUploadField
            projectId={own.id}
            previewUrl={previewUrl}
            label={
              props.shellRole === "brand"
                ? "Brand Logo"
                : props.shellRole === "user-menu" || component?.shadcn === "avatar"
                  ? "Avatar Photo"
                  : props.shellRole === "hero"
                    ? "Hero Photo"
                    : "Photo"
            }
            onUploaded={(uploaded) => {
              const created = addElement(own.id, "asset");
              if (created) {
                updateElement<AssetElement>(own.id, created.id, (current) => ({
                  ...current,
                  assetKind: "image",
                  fileName: uploaded.fileName,
                  mimeType: uploaded.mimeType,
                  storageKey: uploaded.storageKey,
                  size: uploaded.size,
                  dataUrl: undefined,
                  url: undefined,
                }));
                patch({
                  props: {
                    asset: created.id,
                    src: component?.shadcn === "avatar" ? uploaded.url : "",
                  },
                });
              }
            }}
            onRemove={
              previewUrl
                ? () => patch({ props: { asset: "", src: "" } })
                : undefined
            }
          />
        );
      })()}
      {(() => {
        const mergedFields: WidgetField[] = [];
        const seenKeys = new Set<string>();
        const extraFields =
          widget.type === "container" && props.shellRole === "brand"
            ? BRAND_FIELDS
            : widget.type === "container" && props.shellRole === "user-menu"
              ? USER_MENU_FIELDS
              : widget.type === "container" && props.shellRole === "password-group"
                ? PASSWORD_GROUP_FIELDS
                : widget.type === "container" && props.shellRole === "hero"
                  ? [
                      HERO_STYLE_FIELD,
                      ...(HERO_PHOTO_STYLES.has(props.heroStyle || "style-1") ? HERO_IMAGE_FIELDS : []),
                      ...HERO_COPY_FIELDS,
                    ]
                  : shadcnFieldsFor(component?.shadcn);
        for (const f of [...def.fields, ...extraFields]) {
          if (seenKeys.has(f.key)) continue;
          seenKeys.add(f.key);
          mergedFields.push(f);
        }
        return mergedFields;
      })()
        .filter((field) => !(field.manualOnly && (widget.classes !== undefined || widget.componentId)))
        .map((field) => (
          <Row key={field.key} label={field.label} stacked>
            {control(field)}
          </Row>
        ))}
      {widget.type === "container" && !component?.shadcn && props.shellRole !== "brand" && props.shellRole !== "user-menu" && props.shellRole !== "password-group" && props.shellRole !== "hero" && (
        <ContainerLayoutControls
          classes={classes}
          props={props}
          onChange={(next) =>
            patch({
              classes: next.classes,
              ...(next.layoutProp ? { props: { layout: next.layoutProp } } : {}),
            })
          }
        />
      )}
      {widget.type === "blockInstance" && props.blockId && !chosenBlock && (
        <p role="status" className="border-b border-border/70 px-4 py-2.5 text-xs text-muted-foreground">
          This Block source is missing. Choose another source above or remove this instance from List View.
        </p>
      )}
      {chosenBlock && chosenBlock.inputs.length > 0 && (
        <div className="grid gap-2.5 border-b border-border/70 px-4 py-3">
          <div className="flex items-center gap-1 text-xs font-semibold text-foreground">
            Inputs
            <InfoTip label="About inputs">What this use of the block is given. The block reads them and cannot change them.</InfoTip>
          </div>
          {chosenBlock.inputs.map((input) => (
            <div key={input.id} className="grid gap-1.5">
              <span className="text-[11px] font-medium text-muted-foreground">{input.name}</span>
              <ExpressionField label={`${input.name} input`} value={props[instanceInput(input)] ?? ""} scope={scope} onChange={(next) => setProp(instanceInput(input), next)} />
            </div>
          ))}
        </div>
      )}
      {chosenBlock && chosenBlock.events.length > 0 && (
        <div className="grid gap-2.5 border-b border-border/70 px-4 py-3">
          <div className="flex items-center gap-1 text-xs font-semibold text-foreground">
            Events
            <InfoTip label="About events">What runs when the block tells this screen something happened. A mandatory event must have one.</InfoTip>
          </div>
          {chosenBlock.events.map((event) => (
            <div key={event.id} className="grid gap-1.5">
              <span className="text-[11px] font-medium text-muted-foreground">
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
