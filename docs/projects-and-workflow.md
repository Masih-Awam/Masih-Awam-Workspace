# Projects & Workflow

## End-to-End Build Flow

```mermaid
flowchart LR
  P["1. Prompt / Spec"] --> Split["2. Domain Projects"]
  Split --> DB["Database (Tables)"]
  Split --> BE["Backend (APIs & Logic)"]
  Split --> FE["Frontend / Full-stack (React + Vite)"]
  DB --> Pub["3. 1-Click Publish (Migrations + Codegen)"]
  BE --> Pub
  FE --> Pub
  Pub --> Run["4. OS Sandbox Runtime & Tests"]
```

## Capabilities by Project Kind

| Feature | Frontend | Backend | Full-stack | Database |
| --- | :---: | :---: | :---: | :---: |
| Screens & Folders | Yes | — | Yes | — |
| Visual Widgets & Client Flows | Yes | — | Yes | — |
| Server Actions, Workflows & Timers | — | Yes | Yes | — |
| Exposed REST APIs & OpenAPI 3.1.0 | — | Yes | Yes | — |
| Entities & SQL Migrations | — | Yes | Yes | Yes |
| Sandbox Tests & Live Runtime | Vitest + Vite | Node + API | Both | Migrations |

## Layering & OutSystems Reactive Scoping

- **Strict Unidirectional Flow**: `Data => Logic => Interface` (and `Data => Repository => Logic => Handlers` on backends). Lower layers never reference upper layers; Structures hold schemas only while Variables hold data only.
- **Screen & Block Scoping**:
  - Transient UI/form state (modals, active slides/tabs, form inputs) lives in `screen.locals` / `block.locals`; persistent cross-session preferences (`Language`, `Theme`) live in `clientVariable` (`localStorage`).
  - Widget events (`onClick`, `onSubmit`) and lifecycle handlers (`onInitialize`, `onReady`) bind to **owned Screen/Block Actions** (`clientAction` with `ownerId`), which declare explicit `inputs`/`outputs`/`locals` and delegate to shared `clientAction`s when reusable.
  - Blocks receive data down via `block.inputs`, manage internal state in `block.locals`, and notify parents up via `block.events` (`triggerEvent`).

## Design Systems & 1-Click Publish Quality Gates

- **6 Style Presets**: `shadcn`, `fluent`, `material`, `apple`, `linear`, `brutalist`, layered under `@layer components` with per-screen `colorMode` (`light` | `dark`), native `<video>` / `<svg>` widgets, and Three.js/GSAP `motionScript`.
- **Publish Gate**: 1-Click Publish (`project_verify_publish`) blocks on any TrueChange error/warning, runs Biome + TypeScript + Vite build, audits npm dependencies (0 vulnerabilities), and requires **>90% measured coverage** across targets, nodes, branches, and meaningful AAA assertions. Studio's bottom **1-Click Publish** panel provides independent scrolling for the file tree and code viewer with a resizable divider bar.
