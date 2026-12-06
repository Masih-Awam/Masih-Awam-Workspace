import type { ScreenElement } from "./model";
import type { Project } from "./project";

export const SHELL_SLOT_RE = /<!--\s*@slot:content\s*-->|\{\{\s*content\s*\}\}/i;

export function hasShellSlot(shellHtml: string): boolean {
  return SHELL_SLOT_RE.test(shellHtml);
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function normalizeRoute(route: string): string {
  const trimmed = (route || "/").trim();
  const withSlash = trimmed.startsWith("/") ? trimmed : `/${trimmed}`;
  return withSlash.length > 1 ? withSlash.replace(/\/+$/, "") : withSlash;
}

const ACTIVE_NAV_SCRIPT = `<script data-mawam-nav-active>(function(){function norm(p){var s=String(p||'/').trim().toLowerCase();if(!s.startsWith('/'))s='/'+s;return s.length>1?s.replace(/\\/+$/,''):s;}function sync(){var cur=norm(window.__MAWAM_ROUTE__||'/');document.querySelectorAll('a[href]').forEach(function(a){var href=a.getAttribute('href')||'';if(!href.startsWith('/'))return;var match=norm(href)===cur;if(match){a.setAttribute('aria-current','page');a.classList.add('is-active');}else{a.removeAttribute('aria-current');a.classList.remove('is-active');}});}if(document.readyState==='loading'){document.addEventListener('DOMContentLoaded',sync);}else{sync();}})();</script>`;

function shellErrorHtml(screenName: string, message: string): string {
  return `<!doctype html><html lang="en"><head><meta charset="UTF-8"/><title>${escapeHtml(screenName)}</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,sans-serif;background:#FEF2F2;color:#991B1B;padding:24px}.box{max-width:480px;background:#fff;border:1px solid #FECACA;border-radius:12px;padding:20px}h2{margin:0 0 8px;font-size:15px}p{margin:0;font-size:13px;line-height:1.5}</style></head><body><div class="box"><h2>App Shell Error (${escapeHtml(screenName)})</h2><p>${escapeHtml(message)}</p></div></body></html>`;
}

/**
 * Composes a UI/UX screen with `project.uiuxShell` when `screen.shell === "app"`.
 * Standalone screens (without `shell: "app"`) return `screen.html` unchanged.
 */
export function composeUiuxHtml(
  screen: Pick<ScreenElement, "name" | "route" | "html" | "shell">,
  uiuxShell?: string,
): string {
  if (screen.shell !== "app") return screen.html ?? "";
  const shell = (uiuxShell ?? "").trim();
  if (!shell) {
    return shellErrorHtml(
      screen.name,
      `Screen "${screen.name}" uses shell="app", but this project has no App Shell (<shell>...</shell>) defined yet.`,
    );
  }
  if (!hasShellSlot(shell)) {
    return shellErrorHtml(
      screen.name,
      `App Shell is missing the <!-- @slot:content --> placeholder required to inject "${screen.name}".`,
    );
  }

  const route = normalizeRoute(screen.route);
  const routeScript = `<script>window.__MAWAM_ROUTE__=${JSON.stringify(route)};</script>`;

  let out = shell;
  if (/<title\b[^>]*>[\s\S]*?<\/title>/i.test(out)) {
    out = out.replace(/<title\b[^>]*>[\s\S]*?<\/title>/i, () => `<title>${escapeHtml(screen.name)}</title>`);
  }
  if (/<head\b[^>]*>/i.test(out)) {
    out = out.replace(/<head\b[^>]*>/i, (m) => `${m}${routeScript}`);
  } else {
    out = routeScript + out;
  }

  out = out.replace(SHELL_SLOT_RE, () => screen.html ?? "");

  if (!out.includes("data-mawam-nav-active")) {
    out = /<\/body>/i.test(out)
      ? out.replace(/<\/body>/i, () => `${ACTIVE_NAV_SCRIPT}</body>`)
      : `${out}${ACTIVE_NAV_SCRIPT}`;
  }
  return out;
}

/** Validates project-level Shared App Shell integrity for UI/UX projects. */
export function uiuxShellIssues(project: Project): string[] {
  if (project.kind !== "uiux") return [];
  const issues: string[] = [];
  const shell = (project.uiuxShell ?? "").trim();
  const appScreens = project.elements.filter(
    (e): e is ScreenElement => e.kind === "screen" && e.shell === "app",
  );

  if (appScreens.length > 0 && !shell) {
    issues.push(
      `[error] Screen "${appScreens[0]!.name}" uses shell="app" but the project has no App Shell (<shell>...</shell>).`,
    );
  }
  if (shell && !hasShellSlot(shell)) {
    issues.push(`[error] App Shell is missing the <!-- @slot:content --> placeholder.`);
  }
  for (const s of appScreens) {
    const raw = (s.html ?? "").trim();
    if (!raw) continue;
    if (/<(?:!doctype|html)\b/i.test(raw) || /<aside\b[^>]*\bfixed\b/i.test(raw)) {
      issues.push(
        `[error] Screen "${s.name}" (${s.route}) uses shell="app" so it must NOT repeat <!doctype>, <html>, or the shared <aside> sidebar — emit only the main content fragment.`,
      );
    }
  }
  return issues;
}
