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

## Layering & Reactive Scoping

```mermaid
flowchart LR
  Data["Data (Entities · Structures · ClientVars)"] --> Logic["Logic (Shared Actions · APIs)"]
  Logic --> UI["Screen / Block (Locals · Owned Actions · Events)"]
```

- **Unidirectional Flow**: Lower layers never depend on upper layers; Structures hold schemas only, Variables hold data only.
- **Transient vs Persistent State**: UI/form state lives in `screen.locals` / `block.locals`; cross-session preferences (`Language`, `Theme`) live in `clientVariable`.
- **Owned Actions & Block Isolation**: UI events bind to owned Screen/Block Actions (`ownerId`) with explicit `inputs`/`outputs`/`locals`; Blocks pass data down via `inputs` and notify up via `events`.

## Design Systems & 1-Click Publish Quality Gates

```mermaid
flowchart LR
  V["TrueChange (0 err/warn)"] --> CG["Codegen (ui-* runtime)"]
  CG --> LT["Biome + TypeScript"]
  LT --> VT["Vitest (>90% cov)"]
  VT --> AU["Audit (0 vuln)"]
  AU --> RT["Live Runtime / ZIP"]
```

- **6 Style Presets**: `shadcn`, `fluent`, `material`, `apple`, `linear`, `brutalist` (`@layer components`, light/dark `colorMode`, native `<video>`/`<svg>`, Three.js/GSAP `motionScript`), paired with a resizable split file tree + code viewer in Studio.
