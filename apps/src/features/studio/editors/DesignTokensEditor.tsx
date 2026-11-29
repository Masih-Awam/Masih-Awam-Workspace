import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { STUDIO_COLORS } from "@/domain/design-system";
import type { DesignTokensElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { importersOfProject } from "@/domain/sharing";
import { useProjectsStore } from "@/store/projects-store";
import { EditableTitle } from "./EditableTitle";

function Section({ title, description, children }: { title: string; description: string; children: React.ReactNode }) {
  return (
    <section className="grid gap-4">
      <div className="grid gap-1">
        <h2 className="text-lg font-semibold tracking-tight">{title}</h2>
        <p className="text-sm text-muted-foreground">{description}</p>
      </div>
      <div className="divide-y rounded-lg border">{children}</div>
    </section>
  );
}

function Row({ label, htmlFor, children }: { label: string; htmlFor: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[10rem_minmax(0,1fr)] items-center gap-4 px-4 py-3">
      <Label htmlFor={htmlFor}>{label}</Label>
      {children}
    </div>
  );
}

/**
 * The tokens of a Design System, laid out as a page of documentation. Every project that uses the Design System is
 * drawn in these colors, these fonts, these corners and these widths.
 */
export function DesignTokensEditor({ project, element }: { project: Project; element: DesignTokensElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const update = (change: (current: DesignTokensElement) => DesignTokensElement) => updateElement<DesignTokensElement>(project.id, element.id, change);
  const users = importersOfProject(projects, project.id);

  return (
    <div className="relative h-full overflow-y-auto">
      <div className="mx-auto grid max-w-3xl gap-10 px-6 py-8">
        <header className="grid gap-2">
          <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-3xl font-bold tracking-tight" />
          <p className="text-sm text-muted-foreground">
            What {project.name} decides for the projects that use it. {users.length === 0 ? "No project uses it yet." : `Used by ${users.map((user) => user.name).join(", ")}.`}
          </p>
        </header>

        <Section title="Colors" description="Name one in a class, as bg-primary or text-muted-foreground, and it is the color set here.">
          {STUDIO_COLORS.map((name) => {
            const value = element.colors[name] ?? "#000000";
            const set = (next: string) => update((current) => ({ ...current, colors: { ...current.colors, [name]: next } }));
            return (
              <Row key={name} label={name} htmlFor={`token-${name}`}>
                <div className="flex items-center gap-2">
                  <input id={`token-${name}`} type="color" aria-label={`${name} color`} value={/^#[0-9a-f]{6}$/i.test(value) ? value : "#000000"} onChange={(event) => set(event.target.value)} className="h-8 w-12 cursor-pointer rounded border bg-transparent p-0.5" />
                  <Input aria-label={`${name} value`} className="h-8 font-mono text-xs" value={value} onChange={(event) => set(event.target.value)} />
                </div>
              </Row>
            );
          })}
        </Section>

        <Section title="Typography" description="The font families that font-sans, font-serif and font-mono stand for.">
          {(["sans", "serif", "mono"] as const).map((family) => (
            <Row key={family} label={`font-${family}`} htmlFor={`token-font-${family}`}>
              <Input id={`token-font-${family}`} className="h-8" value={element.fonts[family]} onChange={(event) => update((current) => ({ ...current, fonts: { ...current.fonts, [family]: event.target.value } }))} />
            </Row>
          ))}
        </Section>

        <Section title="Shape" description="How round a corner is. rounded-lg is this, and the other sizes are steps from it.">
          <Row label="Radius" htmlFor="token-radius">
            <Input id="token-radius" className="h-8" value={element.radius} onChange={(event) => update((current) => ({ ...current, radius: event.target.value }))} />
          </Row>
        </Section>

        <Section title="Layout" description="How wide a page of content is, and how wide a wide one is.">
          <Row label="Content width" htmlFor="token-content-width">
            <Input id="token-content-width" className="h-8" value={element.contentWidth} onChange={(event) => update((current) => ({ ...current, contentWidth: event.target.value }))} />
          </Row>
          <Row label="Wide width" htmlFor="token-wide-width">
            <Input id="token-wide-width" className="h-8" value={element.wideWidth} onChange={(event) => update((current) => ({ ...current, wideWidth: event.target.value }))} />
          </Row>
        </Section>
      </div>
    </div>
  );
}
