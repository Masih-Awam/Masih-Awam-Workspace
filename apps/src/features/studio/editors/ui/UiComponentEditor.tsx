import { useMemo } from "react";
import { SearchableSelect } from "@/components/searchable-select";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { BlockStyle, ScreenElement, UiComponentElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { WIDGET_DEFS, codeClasses, componentFields, walkWidgets } from "@/domain/widgets";
import { buildShadcnChildren } from "@/domain/shadcn-templates";
import { newScreen } from "@/domain/ui";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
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
          props: {},
          children: def.container
            ? element.shadcn
              ? buildShadcnChildren(element.shadcn, [element.name])
              : [SAMPLE]
            : [],
          componentId: element.id,
        },
      ],
    }),
    [element.id, element.name, element.shadcn, element.widget, def.container],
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
          <div className="border-b px-2">
            <TabsList variant="line" className="h-10">
              <TabsTrigger value="preview">Preview</TabsTrigger>
              <TabsTrigger value="code">Code</TabsTrigger>
            </TabsList>
          </div>
          <TabsContent value="preview" className="flex h-96 flex-col">
            <WidgetPreview
              project={project}
              owner={stage}
              mode="preview"
              viewport="desktop"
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
