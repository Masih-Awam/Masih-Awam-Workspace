# Projects & Workflow

Workspace supports two project authoring modes under one Go runtime and project catalog. The **Workspace app** implementation is Go (`backend/`); generated code and SQL migrations belong to individual **Workspace projects** and always use the stacks in this document.

## Authoring Modes & End-to-End Flow

```mermaid
flowchart LR
  P["Prompt / issue / existing repository"] --> Mode{"Authoring mode"}
  Mode -- "Low-Code" --> LC["Studio model + MCP tools\nDesign Tokens -> Data -> Logic -> Interface"]
  Mode -- "High-Code" --> HC["Canonical source + IDE / agent checkout\nsource_checkout -> edit -> checkpoint/changeset"]
  LC --> CanonLC["Committed model.yaml + layout.json + assets"]
  HC --> CanonHC["Committed source revision + treeDigest"]
  CanonLC --> Sync["Authenticated realtime sync (invalidation + authoritative heads)"]
  CanonHC --> Sync
  CanonLC --> Dev["Focused development checks in agent-owned compute"]
  CanonHC --> Dev
  Dev --> Review["Review / merge completes without mandatory publication"]
  User["Explicit user request (separate optional lane)"] -. "only on request" .-> Pub["Project publication / verification"]
  Pub --> Run["OS sandbox runtime / preview (explicit only)"]
  Sync --> Visible["Visible Studio / IDE panels update without reload"]
```

Focused development and review finish without a publication step; project publication/verification is optional and runs only when the user explicitly requests it.

| Mode | Canonical authority | Authoring surface | Code / runtime output |
| --- | --- | --- | --- |
| **Low-Code** | `model.yaml`, `layout.json`, `.revision.json`, assets | Visual Studio tabs or semantic MCP tools (`data_*`, `logic_*`, `api_*`, `ui_*`, `asset_*`, `tests_upsert_suite`) | Generated frontend/backend/full-stack files or SQL migrations |
| **High-Code** | `source/.revision.json`, immutable revisions + `treeDigest` | IDE explorer/editor/preview/LSP or MCP `source_*` tools; agents check out into agent-owned compute | Canonical source runnable in explicit preview/jobs; trusted publication stays fail-closed on `trusted_evidence_boundary` |

## Generated Project Stacks

| Project kind | Stack / framework | Generated output |
| --- | --- | --- |
| **Frontend** | React 19 + Vite + TypeScript + Tailwind CSS v4 + shadcn/ui | Feature-based SPA (`src/features/<feature>/`, `src/shared/`, `ui-*` runtime, `tests/`) |
| **Backend** | Node.js + TypeScript — `express`, `fastify`, `nestjs`, or `hapi` | Feature-based API, migrations, RFC 9457 infra, OpenAPI 3.1.0 `GET /openapi.json` + Scalar `GET /docs` |
| **Full-stack** | Next.js App Router + TypeScript + Tailwind + Native SQL (`pg`/`mysql2`) | `src/app/` routes, `src/lib/server-actions.ts`, Route Handlers for explicit exposed services, shared React runtime |
| **Database** | PostgreSQL, MySQL, MariaDB, or SQLite | Entity schema + versioned up/down SQL migrations and Migration Journal |

- **7 design-system presets**: `shadcn`, `fluent`, `material`, `apple`, `linear`, `brutalist`, `avalonia` (`@layer components`, semantic OKLCH/light-dark tokens, native `<video>`/`<svg>`, Three.js/GSAP `motionScript`). Studio pairs a resizable file tree with a code viewer; see [generated-code-layout.md](generated-code-layout.md).
- **Layering**: strict `Data => Logic => Interface` for Low-Code; `Data` holds schema-only structures and data-only variables, `Logic` owns Repository/Server/Client actions and optional exposed/external services, `Interface` owns screens/blocks/components/design tokens and binds owned actions/locals/handlers.

## Realtime Convergence

Agent changes from Streamable HTTP MCP, separate stdio `mawam mcp` processes, or another authorized browser session converge visible IDE/Studio/catalog/panel state automatically after a durable canonical commit. SSE carries invalidation hints and lightweight heads only; one shared coordinator per project/catalog reconciles authoritative reads, preserves dirty drafts and conflicts, keeps hidden panels lazy, and never triggers install, build, OSV scan, DB query, Git operation, preview, publish, or CI. See [realtime-sync.md](realtime-sync.md).

## Focused Development vs Explicit Publication

```mermaid
flowchart TD
  D["Focused development\nagent-owned compute · targeted tests/typecheck"] --> R["Independent REVIEWER — APPROVED\nexact head SHA"]
  R --> M["Protected merge to dev / main"]
  U["User explicitly requests\nproject publish or verify"] --> PG{"Explicit project gate"}
  PG -- "Low-Code" --> LC["validate 0 err/warn + missing assets\ncodegen · build · lint · critical tests with meaningful assertions · security/browser"]
  PG -- "High-Code" --> HC["source_verify: critical tests · static checks · SBOM/security\nfail-closed trusted_evidence_boundary"]
  LC --> Receipt["Revision-bound verification receipt / published artifact"]
  HC --> Receipt
```

| Gate | Low-Code (`project_verify_publish` / 1-Click Publish / REST publish) | High-Code (`source_verify`) |
| --- | --- | --- |
| Trigger | Explicit user request only; Studio/REST or HTTP MCP (stdio MCP returns `codegen_only`, never `verified=true`) | Explicit user request only (`TRUSTED_VERIFIED` receipt) |
| Required checks | Validation 0 errors/warnings, assets, codegen, build, lint, critical tests with meaningful assertions, security/browser gates | Server-owned checkout, hygiene/SBOM inventory, fail-closed gates, critical tests where provisioned, `trusted_evidence_boundary` |
| Coverage policy | Numerical coverage is optional diagnostic metadata; meaningful assertions are required, with no fixed percentage threshold | Optional diagnostic only |
| Current restriction | Sandbox availability required; publish stays blocked on any gate failure | Promotion remains fail-closed until an external `TrustedAttestationVerifier` is provisioned ([trusted-verification-provisioning.md](trusted-verification-provisioning.md)) |

- **High-Code dependencies** live in the IDE sidebar only; graph inspection is read-only and explicit OSV scans require a user-approved, actor-bound `consentId` (stdio start fails closed). See [high-code-dependencies.md](high-code-dependencies.md).
- **GitHub** provides per-user Device Flow/OAuth credentials, Low-Code bundle import/sync, High-Code source sync, and explicit checkpoint/revert recovery; GitHub push is development source control, not trusted verification. See [github-integration.md](github-integration.md).
- **No automatic lanes**: background sync never runs full tests, OSV, installs, builds, publishes, or CI. Repository CI/release is a separate owner-authorized manual dispatch ([ci-and-releases.md](ci-and-releases.md)).
