import type { ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";

function toKebabSlug(name: string): string {
  return name
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .replace(/[^a-zA-Z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .toLowerCase();
}

/** Resolves a relative `.html` href (e.g. `../attendance/clock-in-out.html`) or route to a ScreenElement. */
export function resolveUiuxScreenByHref(project: Project, href: string): ScreenElement | undefined {
  const clean = href.split("#")[0]?.split("?")[0]?.trim() ?? "";
  if (!clean) return undefined;
  const screens = project.elements.filter((el): el is ScreenElement => el.kind === "screen");
  const byRoute = screens.find((s) => s.route === clean);
  if (byRoute) return byRoute;
  const file = clean.split("/").pop() ?? "";
  const stem = file.replace(/\.html?$/i, "").toLowerCase();
  if (!stem) return undefined;
  return screens.find((s) => toKebabSlug(s.name) === stem || s.id.toLowerCase() === stem);
}
