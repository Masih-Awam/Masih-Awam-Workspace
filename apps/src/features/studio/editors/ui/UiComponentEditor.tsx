import { useMemo, useState } from "react";
import { Moon, RotateCcw, Sun } from "lucide-react";
import { SearchableSelect } from "@/components/searchable-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { BlockStyle, ScreenElement, UiComponentElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { shadcnFieldsFor } from "@/domain/shadcn-props";
import { WIDGET_DEFS, codeClasses, componentFields, walkWidgets } from "@/domain/widgets";
import { buildShadcnChildren } from "@/domain/shadcn-templates";
import { newScreen } from "@/domain/ui";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/shared/state/projects-store";
import { ClassCodeEditor, ClassManualEditor } from "../../shell/ClassStyleEditor";
import { EditableTitle } from "../EditableTitle";
import { WidgetPreview } from "./WidgetPreview";
import { useWidgetTailwind } from "./use-widget-tailwind";

const nothing = () => {};

/** What the preview puts inside a component that holds other widgets, so there is something to see. */
const SAMPLE: Widget = { id: "sample", type: "text", name: "Sample", props: { text: "Content" }, children: [], classes: "text-sm text-gray-500" };

/** The page the component is shown on: nothing but the component, in the middle. */
const CENTERED: BlockStyle = {
  layout: { desktop: "row" },
  alignItems: { desktop: "center" },
  justifyContent: { desktop: "center" },
  minHeight: { desktop: "100%" },
  padding: { desktop: { top: "32px", right: "32px", bottom: "32px", left: "32px" } },
};

function Section({ title, description, children }: { title: string; description: string; children: React.ReactNode }) {
  return (
    <section className="grid gap-4">
      <div className="grid gap-1">
        <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
        <p className="text-sm text-muted-foreground">{description}</p>
      </div>
      {children}
    </section>
  );
}

/**
 * A UI Component, laid out as a page of documentation: what it is, how it looks and its code in one card, then what
 * each use starts with and how it is styled. Every use of it on a screen follows what is set here, until that use sets
 * something itself.
 */
export function UiComponentEditor({ project, element }: { project: Project; element: UiComponentElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const update = (change: (current: UiComponentElement) => UiComponentElement) => updateElement<UiComponentElement>(project.id, element.id, change);
  useWidgetTailwind(codeClasses(project, tailwindTheme));

  const [previewColorMode, setPreviewColorMode] = useState<"light" | "dark">("light");
  const [overrideState, setOverrideState] = useState<{ elementId: string; values: Record<string, string> }>({
    elementId: element.id,
    values: {},
  });
  const previewOverrides = useMemo(
    () => (overrideState.elementId === element.id ? overrideState.values : {}),
    [overrideState, element.id],
  );

  const previewFields = useMemo(
    () => shadcnFieldsFor(element.shadcn).filter((field) => field.kind === "choice" && (field.options?.length ?? 0) > 0),
    [element.shadcn],
  );
  const hasOverrides = Object.keys(previewOverrides).length > 0;

  const def = WIDGET_DEFS[element.widget];
  // The component drawn on a page of its own, as a use of itself, so what is shown is what a screen would show.
  const stage = useMemo<ScreenElement>(
    () => ({
      ...newScreen("component-stage", element.name),
      style: CENTERED,
      widgets: [
        {
          id: "use",
          type: element.widget,
          name: element.name,
          props: previewOverrides,
          children: def.container
            ? element.shadcn
              ? buildShadcnChildren(element.shadcn, [element.name])
              : [SAMPLE]
            : [],
          componentId: element.id,
        },
      ],
    }),
    [element.id, element.name, element.shadcn, element.widget, def.container, previewOverrides],
  );
  const uses = project.elements.reduce(
    (count, entry) => (entry.kind === "screen" || entry.kind === "block" ? count + walkWidgets(entry.widgets).filter(({ widget }) => widget.componentId === element.id).length : count),
    0,
  );
  const fields = componentFields(element.widget);
  const styled = def.styleSupports.length > 0;

  return (
    // Relative, so the hidden text for screen readers inside it scrolls with the page instead of making its panel scroll too.
    <div className="relative h-full overflow-y-auto">
      <div className="mx-auto grid max-w-3xl gap-10 px-6 py-8">
        <header className="grid gap-2">
          <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-3xl font-bold tracking-tight" />
          <p className="text-sm text-muted-foreground">
            {element.shadcn ? `shadcn/ui · ${element.shadcn} (${def.label} widget). ` : `A UI Component made from the ${def.label} widget. `}
            {uses === 0 ? "Not used yet." : `Used ${uses} ${uses === 1 ? "time" : "times"}.`}
          </p>
        </header>

        <Tabs defaultValue="preview" className="gap-0 overflow-hidden rounded-lg border">
          <div className="flex items-center justify-between border-b bg-muted/30 px-3">
            <TabsList variant="line" className="h-10">
              <TabsTrigger value="preview">Preview</TabsTrigger>
              <TabsTrigger value="code">Code</TabsTrigger>
            </TabsList>
            <div className="flex items-center gap-2">
              <div role="group" aria-label="Preview color mode" className="inline-flex items-center gap-0.5 rounded-md border border-border bg-background p-0.5">
                <Button
                  type="button"
                  variant={previewColorMode === "light" ? "secondary" : "ghost"}
                  size="icon-xs"
                  aria-label="Light preview"
                  aria-pressed={previewColorMode === "light"}
                  onClick={() => setPreviewColorMode("light")}
                  className="size-6"
                >
                  <Sun className="size-3.5" aria-hidden="true" />
                </Button>
                <Button
                  type="button"
                  variant={previewColorMode === "dark" ? "secondary" : "ghost"}
                  size="icon-xs"
                  aria-label="Dark preview"
                  aria-pressed={previewColorMode === "dark"}
                  onClick={() => setPreviewColorMode("dark")}
                  className="size-6"
                >
                  <Moon className="size-3.5" aria-hidden="true" />
                </Button>
              </div>
              <span className="font-mono text-[11px] text-muted-foreground">{element.shadcn ?? def.label}</span>
            </div>
          </div>
          <TabsContent value="preview" className="flex min-h-72 w-full flex-col overflow-hidden">
            {previewFields.length > 0 && (
              <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-2" data-testid="preview-state-switcher">
                {previewFields.map((field) => {
                  const currentVal = previewOverrides[field.key] ?? element.props[field.key] ?? field.options?.[0]?.id ?? "";
                  return (
                    <label key={field.key} className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                      <span>{field.label}</span>
                      <select
                        aria-label={`Preview ${field.label}`}
                        value={currentVal}
                        onChange={(event) => {
                          const next = event.target.value;
                          setOverrideState((prev) => ({
                            elementId: element.id,
                            values: { ...(prev.elementId === element.id ? prev.values : {}), [field.key]: next },
                          }));
                        }}
                        className="h-7 rounded-md border border-input bg-background px-2 text-xs text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        {(field.options ?? []).map((opt) => (
                          <option key={opt.id} value={opt.id}>
                            {opt.label}
                          </option>
                        ))}
                      </select>
                    </label>
                  );
                })}
                {hasOverrides && (
                  <Button type="button" variant="ghost" size="sm" className="ml-auto h-7 gap-1 px-2 text-xs" onClick={() => setOverrideState({ elementId: element.id, values: {} })}>
                    <RotateCcw className="size-3" />
                    Reset
                  </Button>
                )}
              </div>
            )}
            <div className="flex h-72 w-full flex-col overflow-hidden">
              <WidgetPreview
                project={project}
                owner={stage}
                mode="preview"
                viewport="desktop"
                fluid
                colorMode={previewColorMode}
                onSelectRoot={nothing}
                onSelectParent={nothing}
                onDuplicate={nothing}
                onRemove={nothing}
                onNudge={nothing}
                editingTextId={null}
                onStartEditingText={nothing}
                onChangeText={nothing}
                onFinishEditingText={nothing}
                onInsertAt={nothing}
                onPlace={nothing}
              />
            </div>
          </TabsContent>
          <TabsContent value="code" className="p-4">
            <ClassCodeEditor classes={element.classes} defaultClasses={def.classes} rows={8} onChange={(classes) => update((current) => ({ ...current, classes }))} />
          </TabsContent>
        </Tabs>

        {fields.length > 0 && (
          <Section title="Properties" description="What every use of it starts with. A use can still set its own.">
            <div className="divide-y rounded-lg border">
              {fields.map((field) => {
                const value = element.props[field.key] ?? "";
                const set = (next: string) => update((current) => ({ ...current, props: { ...current.props, [field.key]: next } }));
                return (
                  <div key={field.key} className="grid grid-cols-[10rem_minmax(0,1fr)] items-center gap-4 px-4 py-3">
                    <Label htmlFor={`component-${field.key}`}>{field.label}</Label>
                    {field.kind === "choice" ? (
                      <SearchableSelect label={field.label} value={value || field.options?.[0]?.id} options={(field.options ?? []).map((option) => ({ value: option.id, label: option.label }))} onChange={set} />
                    ) : (
                      <Input id={`component-${field.key}`} className="h-8" value={value} onChange={(event) => set(event.target.value)} />
                    )}
                  </div>
                );
              })}
            </div>
          </Section>
        )}

        {styled && (
          <Section title="Styles" description="Set the look with the controls. What you change here is written into the classes in Code.">
            <div className="overflow-hidden rounded-lg border [&_details:last-of-type]:border-b-0">
              <ClassManualEditor
                project={project}
                type={element.widget}
                classes={element.classes}
                layoutFallback={element.widget === "container" ? element.props.layout : undefined}
                onChange={(classes) => update((current) => ({ ...current, classes }))}
              />
            </div>
          </Section>
        )}

        {fields.length === 0 && !styled && <p className="text-sm text-muted-foreground">A {def.label} has nothing to set here. It is in the toolbox for what it does.</p>}
      </div>
    </div>
  );
}
