# Masih Awam Workspace

An agentic AI workspace that takes you from **prompt to low-code to code**, in the spirit of OutSystems but driven by AI agents and orchestration.

This repository contains the marketing landing page and docs in [`web/`](web/), and the workspace product in [`apps/`](apps/). The product is UI-only for now; the Go Fiber backend comes after the UI is verified.

## Masih Awam ecosystem

| Project | What it is | Repository | Live |
| --- | --- | --- | --- |
| Masih Awam Hub | Ecosystem portal that links every Masih Awam sub-app | [Masih-Awam-Hub](https://github.com/Masih-Awam/Masih-Awam-Hub) | - |
| Realm of Numbers | Interactive mathematics world, part of the `Realm of [X]` series | [Masih-Awam-Realm-of-Numbers](https://github.com/Masih-Awam/Masih-Awam-Realm-of-Numbers) | [numbers.masihawam.com](https://numbers.masihawam.com) |
| Masih Awam Workspace | Agentic AI workspace: prompt to low-code to code | [Masih-Awam-Workspace](https://github.com/Masih-Awam/Masih-Awam-Workspace) | [workspace.masihawam.com](https://workspace.masihawam.com) (coming soon) |

Also find us on [YouTube](https://www.youtube.com/@masihawam), [Instagram](https://www.instagram.com/masihawam0_n/), and the [Masih-Awam GitHub organization](https://github.com/Masih-Awam).

## Getting started

Requires Node.js 22 or newer.

```bash
cd web
npm ci
npm run dev
```

## Workspace app

```bash
cd apps
npm ci
npm run dev
```

Log in with any valid email and a non-empty password (demo mode, no backend yet).

## Flow telemetry

The editor's Run button always records steps, messages, and errors in the Debugger. To export OpenTelemetry logs and traces from editor runs, set `VITE_OTEL_EXPORTER_OTLP_ENDPOINT` in `apps/.env.local` (for example, `http://localhost:4318` for a local Collector), then restart Vite. For production editor builds, set the variable at build time. Use the base URL. The SDK appends `/v1/logs` and `/v1/traces` and sends OTLP/HTTP protobuf. Configure the receiver for the editor's origin if it runs on a different origin.

Automatic telemetry includes flow and upstream timing, HTTP response status, and a single log for a failed run. It excludes automatic captures of headers, URL paths and queries, bodies, and raw exception messages. The Debugger keeps its diagnostic output. A Log Message node explicitly supplies its severity, message, and selected scalar attributes, so keep sensitive values out of these fields when telemetry export is enabled.

## Scripts

| Command | Purpose |
| --- | --- |
| `npm run dev` | Start the Vite dev server |
| `npm run lint` | ESLint with `--max-warnings 0` |
| `npm run build` | Typecheck and production build into `dist/` |
| `npm run preview` | Serve the production build locally |

## Docker

A minimal multi-stage image (Node build stage, unprivileged nginx runtime on port 8080, with a `/healthz` check):

```bash
cd web
docker build -t masih-awam-workspace .
docker run --rm -p 8080:8080 masih-awam-workspace
```

## Contributing

Repository rules for humans and agents live in [AGENTS.md](AGENTS.md) (asset generation, scope discipline, and the pre-push quality gates).
