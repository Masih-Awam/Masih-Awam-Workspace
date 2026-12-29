# Issue #77 Route & State Audit

Source of truth: [`route-state-audit.json`](route-state-audit.json) (66/66 checks passed; 0 console errors) and [`theme-behavior.json`](theme-behavior.json). Captured against the built SPA served by the built Go backend with an isolated local SQLite fixture, seeded projects, and a local HttpOnly session cookie. Manual theme cases use `mawam.theme` with the opposite OS color-scheme; synthetic transport states use Playwright route interception as noted.

| Route / surface | States verified | Evidence |
| --- | --- | --- |
| `/login` | Manual light with OS dark and manual dark with OS light; signed-out form; favicon and `Plus Jakarta Sans` brand mark; loading skeleton in both themes; unreachable + Retry; `auth_error` alert | [`login-light.png`](login-light.png) · [`login-dark.png`](login-dark.png) · [`login-skeleton-light.png`](login-skeleton-light.png) · [`login-skeleton-dark.png`](login-skeleton-dark.png) |
| `/projects` | Populated catalog; filter tab; New Project dialog; Import from GitHub dialog; Workspace Settings Agent & MCP/GitHub/Databases/Toolchains & LSP/Security tabs in both themes; loading skeleton; empty state; 503 error + working Retry; single theme-matched banner asset (`projects-workspace-banner-light.webp` light, `projects-workspace-banner.jpg` dark) | [`../../showcase/hero-workspace-light.png`](../../showcase/hero-workspace-light.png) · [`../../showcase/hero-workspace-dark.png`](../../showcase/hero-workspace-dark.png) · [`projects-loading-light.png`](projects-loading-light.png) · [`projects-empty-dark.png`](projects-empty-dark.png) · [`projects-error-light.png`](projects-error-light.png) |
| `/projects/:projectId` (Low-Code) | Atlas Storefront loads in both manual themes; Interface / Logic / Data tabs switch; project iframe visible; no horizontal overflow | [`../../showcase/lowcode-light.png`](../../showcase/lowcode-light.png) · [`../../showcase/lowcode-dark.png`](../../showcase/lowcode-dark.png) · [`../../showcase/lowcode-logic-light.png`](../../showcase/lowcode-logic-light.png) · [`../../showcase/lowcode-logic-dark.png`](../../showcase/lowcode-logic-dark.png) |
| `/projects/:projectId/code` (High-Code IDE) | Atlas Commerce loads in both manual themes; Explorer + `server.ts` editor; Dependencies (`7 packages`); Source Control; Revision History; Terminal & Diagnostics | [`../../showcase/highcode-light.png`](../../showcase/highcode-light.png) · [`../../showcase/highcode-dark.png`](../../showcase/highcode-dark.png) · [`../../showcase/dependencies-sidebar-light.png`](../../showcase/dependencies-sidebar-light.png) · [`../../showcase/dependencies-sidebar-dark.png`](../../showcase/dependencies-sidebar-dark.png) |
| `/projects/:projectId/preview` | Standalone preview loads the Atlas Storefront iframe in both themes; generated default brand mark renders `0...n` | Checks in [`route-state-audit.json`](route-state-audit.json) |
| Unknown route | Redirects to `/projects` | Check in [`route-state-audit.json`](route-state-audit.json) |
| Theme lifecycle | Manual override against opposite OS, favicon media switch (`light`/`dark` `all`/`not all`), system preference switching updates banner + favicon, manual dark persists across reload | [`theme-behavior.json`](theme-behavior.json) |
| Destructive tinted labels | Computed browser contrast for `bg-destructive/10` and `/15` + `text-destructive`: light **5.20 / 4.78:1**, dark **6.81 / 6.41:1** | Details in [`route-state-audit.json`](route-state-audit.json) |

## Intentional fixed-color exceptions

- Low-Code project canvas keeps the project's own design tokens and `colorMode` instead of the host Workspace theme.
- `web/` landing remains the approved fixed dark-only design.
- Generated project templates and third-party framework logos retain project/trademark styling.
- PPTX slide preview, PDF page preview, and video/GLB/timeline media surfaces keep their documented fixed-color presentation.

## Not exercised in this browser pass

GitHub remote/device flows, OSV audit execution and toolchain installation progress, binary/media/PPTX/PDF artifact viewers, SQL execution/migration apply, and runtime start/stop mutations are not claimed as tested here; focused automated suites cover their non-browser contracts.
