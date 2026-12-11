import { useState } from "react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { contrastChecks } from "@/domain/contrast";
import { darkPalette, STUDIO_COLORS } from "@/domain/design-system";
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

function ModeTabs({ mode, onChange }: { mode: "light" | "dark"; onChange: (mode: "light" | "dark") => void }) {
  return (
    <div role="tablist" aria-label="Palette" className="inline-flex w-fit rounded-md border p-0.5 text-sm">
      {(["light", "dark"] as const).map((m) => (
        <button
          key={m}
          type="button"
          role="tab"
          aria-selected={mode === m}
          onClick={() => onChange(m)}
          className={`rounded px-3 py-1 capitalize ${mode === m ? "bg-accent font-medium" : "text-muted-foreground hover:bg-accent/50"}`}
        >
          {m}
        </button>
      ))}
    </div>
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
  const [mode, setMode] = useState<"light" | "dark">("light");
  // The palette shown: the light colors, or what dark mode really is (derived values with this Design System's dark colors on top).
  const palette = mode === "dark" ? { ...element.colors, ...darkPalette(element) } : element.colors;
  const checks = contrastChecks(palette);

  return (
    <div className="relative h-full overflow-y-auto">
      <div className="mx-auto grid max-w-3xl gap-10 px-6 py-8">
        <header className="grid gap-2">
          <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-3xl font-bold tracking-tight" />
          <p className="text-sm text-muted-foreground">
            What {project.name} decides for the projects that use it. {users.length === 0 ? "No project uses it yet." : `Used by ${users.map((user) => user.name).join(", ")}.`}
          </p>
        </header>

        <section className="grid gap-4">
          <div className="grid gap-1">
            <h2 className="text-lg font-semibold tracking-tight">Mode</h2>
            <p className="text-sm text-muted-foreground">The colors differ between light and dark. Pick which palette to edit, and which one an app starts in.</p>
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <ModeTabs mode={mode} onChange={setMode} />
            <div className="flex items-center gap-2 text-sm">
              <Label htmlFor="token-default-mode">Starts in</Label>
              <select
                id="token-default-mode"
                className="h-8 rounded-md border bg-background px-2 text-sm"
                value={element.defaultMode ?? "light"}
                onChange={(event) => update((current) => ({ ...current, defaultMode: event.target.value === "dark" ? "dark" : "light" }))}
              >
                <option value="light">Light</option>
                <option value="dark">Dark</option>
              </select>
            </div>
          </div>
        </section>

        <Section title="Colors" description={mode === "dark" ? "Dark mode. A color you do not set here follows the light palette's brand color, or the neutral dark one." : "Name one in a class, as bg-primary or text-muted-foreground, and it is the color set here."}>
          {STUDIO_COLORS.map((name) => {
            const value = palette[name] ?? "#000000";
            const overridden = mode === "dark" && element.darkColors?.[name] !== undefined;
            const set = (next: string) =>
              update((current) =>
                mode === "dark"
                  ? { ...current, darkColors: { ...current.darkColors, [name]: next } }
                  : { ...current, colors: { ...current.colors, [name]: next } },
              );
            const reset = () =>
              update((current) => ({
                ...current,
                darkColors: Object.fromEntries(Object.entries(current.darkColors ?? {}).filter(([key]) => key !== name)),
              }));
            return (
              <Row key={name} label={name} htmlFor={`token-${name}`}>
                <div className="flex items-center gap-2">
                  <input id={`token-${name}`} type="color" aria-label={`${name} color`} value={/^#[0-9a-f]{6}$/i.test(value) ? value : "#000000"} onChange={(event) => set(event.target.value)} className="h-8 w-12 cursor-pointer rounded border bg-transparent p-0.5" />
                  <Input aria-label={`${name} value`} className="h-8 font-mono text-xs" value={value} onChange={(event) => set(event.target.value)} />
                  {overridden && (
                    <button type="button" aria-label={`Reset ${name} to the derived dark color`} onClick={reset} className="shrink-0 text-xs text-muted-foreground underline underline-offset-2 hover:text-foreground">
                      Reset
                    </button>
                  )}
                </div>
              </Row>
            );
          })}
        </Section>

        <Section title="Contrast" description={`WCAG 2.2 AA for the ${mode} palette: text needs 4.5:1, a control and the focus ring need 3:1.`}>
          {checks.map((check) => (
            <div key={check.label} className="flex items-center justify-between gap-4 px-4 py-2 text-sm">
              <span className="flex items-center gap-2">
                <span className="inline-block size-4 rounded border" style={{ background: check.background }} aria-hidden="true">
                  <span className="block size-full rounded-sm" style={{ background: `linear-gradient(135deg, transparent 50%, ${check.foreground} 50%)` }} />
                </span>
                {check.label}
              </span>
              <span className={check.pass ? "text-emerald-600" : "text-destructive"} role="status">
                {check.ratio === null ? "not a hex color" : `${check.ratio.toFixed(2)}:1 ${check.pass ? "pass" : `needs ${check.required}:1`}`}
              </span>
            </div>
          ))}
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
