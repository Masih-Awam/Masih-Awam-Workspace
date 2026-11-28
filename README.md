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
