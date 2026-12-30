# Development & Build Workflow

Workspace stays one native Go binary with embedded release SPA and skills. Development separates the UI dev server from the backend so UI edits never trigger Go compilation, asset embedding, or production bundling.

## Quick commands

| Goal | Command |
| --- | --- |
| Full local development (Vite HMR + Go backend watcher) | `npm run dev` |
| Frontend-only Vite dev server | `npm run dev:web` |
| Backend-only dev watcher/build-run | `npm run dev:backend` |
| Production SPA typecheck + build | `npm run build:web` |
| Production embedded Go binary | `npm run build` |
| Production serving path | `npm start` |
| Frontend typecheck (app + tests) | `npm run typecheck` |
| Production app typecheck only | `npm --workspace=masih-awam-workspace-app run typecheck:app` |
| Test-only typecheck | `npm --workspace=masih-awam-workspace-app run typecheck:test` |
| Focused web tests | `npm run test:web` or `npm --prefix apps test -- test/<path>` |
| Backend-only tests | `npm run test:backend` or `cd backend && go test ./internal/<pkg> -run '<Test>' -count=1` |
| Content-aware asset/skills sync | `npm run sync:webui` (`sync:spa` / `sync:skills` for one target) |
| Boundary architecture check | `npm run check:boundaries` (+ `node scripts/check-boundaries.mjs --self-test`) |
| Max 800-line gate | `npm run check:max-lines` |
| Affected-stage plan for changed paths | `node scripts/build-plan.mjs <path>...` |
| Script regressions | `node --test scripts/*.test.mjs` |

## Development mode

- `npm run dev` starts **Vite** on the loopback interface (`localhost:5173` by default, configurable with `MAWAM_DEV_PORT`/`MAWAM_DEV_HOST`) and runs the Go backend on `127.0.0.1:3000` (`MAWAM_BACKEND_PORT`). The backend issuer is set to the dev origin (`http://localhost:5173`) so cookies, OIDC, same-origin/CSRF checks, SSE and WebSocket preview paths continue to work through the same-origin Vite proxy.
- Vite proxies `/api`, `/mcp`, `/oidc`, `/oauth`, `/.well-known`, `/healthz`, `/openapi.json`, and `/docs` to the loopback backend. The dev server does not enable permissive CORS, `allowedHosts: true`, or disable CSRF/CSP. Remote/LAN dev hosts are explicit opt-in via `MAWAM_DEV_ALLOWED_HOSTS` (comma-separated allowlist) plus `MAWAM_DEV_HOST`; no anonymous tunnel is provided.
- The backend watcher ignores `_test.go`, testdata, generated `webui/dist`, `webui/skills`, desktop module files, and all UI files. A Go edit builds to a temporary `bin/mawam-dev-*` binary, stops the previous backend, and starts the new one. A UI edit produces a Vite HMR update only (measured ~152 ms in the agent sandbox) with zero Go build and zero production Vite build.
- A skills edit triggers `sync-webui.mjs --skills-only`, then refreshes the Go backend because skills are embedded in the binary. It never invokes SPA production build or SPA sync.
- `scripts/serve-go.mjs` (`npm start`) remains the production serving path. It ensures the SPA exists, runs the content-aware sync (no-op when unchanged), and rebuilds the Go binary only when backend/assets/skills inputs are newer than `bin/mawam`.

## Production build contract

`npm run build` runs (with timings printed):

1. production app typecheck (`tsc -b tsconfig.app.json` using the incremental cache under `apps/node_modules/.cache/tsc`) and `vite build`;
2. content-aware sync of `apps/dist` and `skills/` into `backend/internal/webui/` with manifest validation;
3. validation that `apps/dist/index.html`, `backend/internal/webui/dist/index.html`, and embedded skills exist and are non-empty;
4. Go production build `go -C backend build -o ../bin/mawam ./cmd/mawam`.

No dev stub assets exist. The released/embedded binary must be built with the default production embed; `npm start` refuses missing SPA output and never falls back to a dev server. The standalone single-binary/one-port contract, native sandbox and connector binaries are unchanged.

## Content-aware sync safety

`scripts/sync-webui.mjs`:

- hashes actual source and destination contents (ignores timestamps/stale markers) and writes only changed files atomically (`tmp` + fsync + rename with bounded Windows retry);
- removes obsolete owned files/directories safely, preserves `dist/.keep`, and skips all writes on a no-op;
- stores a versioned manifest at `backend/internal/webui/.sync-manifest.json` (ignored, never committed); a corrupt/missing manifest or stale `.mawam-sync-*.tmp` recovers by re-checking real contents;
- rejects missing/empty required `dist/index.html`, missing skills, path escapes, symlinks/reparse entries in source/dest, and unsafe temp entries, without deleting the previous healthy destination;
- supports `--spa-only` and `--skills-only`; skills-only never touches the SPA destination.

## TypeScript and affected build matrix

`apps/tsconfig.base.json` holds shared compiler options. `tsconfig.app.json` typechecks only `src` into `node_modules/.cache/tsc/app`; `tsconfig.test.json` typechecks `src` + `test` (plus generated runtime contract imports) into a separate cache. `tsconfig.json` references both for full `tsc -b`; production build invokes only the app project, while `npm run typecheck`/`typecheck:test` remains part of owner-authorized full checks.

`node scripts/build-plan.mjs <paths>` implements the conservative input matrix:

| Changed input | Required stages (dev/verification) |
| --- | --- |
| UI source `apps/src/**` (non-test) | `typecheck:app`, focused `test:web`, `build:web` for production proof; in dev only Vite HMR |
| Web test `apps/test/**` / `*.test.*` | `typecheck:test`, targeted `test:web`; no production bundle |
| Go source `backend/**/*.go` (non-test) | Go package tests + `build:backend`; no web build/sync |
| Go test `*_test.go` / `backend/test/**` | Go tests only; no production binary |
| `skills/**` | `sync:skills` then backend refresh/build; no SPA build |
| `backend/internal/webui/{dist,skills}/**` | `build:backend` |
| lockfiles, `package.json`, `tsconfig*`, `vite.config.ts`, `go.mod/sum`, build scripts, unknown paths | conservative full fallback |

Feature changes propagate to dependents (for example `features/ide` affects `studio`); `scripts/check-boundaries.mjs` owns the declared feature dependency graph.
