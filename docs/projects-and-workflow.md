# Projects & Workflow

Two authoring modes share one Go runtime, project catalog, live sync, and explicit verification gate.

![Two authoring modes: Low-Code progresses Data to Logic to Interface to App code; High-Code uses Editor or agent checkout to checkpoint to updated revision; both converge on explicit manual verify](assets/diagrams/projects-two-modes.svg)

## Authoring Modes

| Mode | Best for | Workflow |
| --- | --- | --- |
| **Low-Code Studio** | Visual apps, forms, APIs | `Data` → `Logic` → `Interface` → generated app |
| **High-Code IDE** | Custom source repos | Editor or `source_checkout` → edit → `source_checkpoint` |

### Low-Code Logic Flow

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/showcase/lowcode-logic-dark.png">
  <img src="assets/showcase/lowcode-logic-light.png" alt="Low-Code Logic canvas showing the ReviewCart client action with Start, Confirm add to cart, Open checkout, and Done nodes plus inspector parameters" width="100%">
</picture>

Client Actions belong to a screen and declare explicit local variables. The canvas wires feedback, navigation, and debugger steps without leaving Studio.

## Generated Stacks (Low-Code)

| Kind | Output |
| --- | --- |
| **Frontend** | React + Vite + Tailwind + shadcn/ui |
| **Backend** | Express, Fastify, NestJS, or Hapi + OpenAPI 3.1.0 + Scalar `/docs` |
| **Full-stack** | Next.js App Router + TypeScript + Native SQL |
| **Database** | PostgreSQL, MySQL, MariaDB, or SQLite migrations |

## Development vs Publication

- **Routine edits:** Run targeted checks in agent-owned compute. Background sync updates visible UI without triggering builds or scans.
- **Explicit publish:** Low-Code 1-Click Publish runs validation, codegen, build, lint, critical tests, and browser checks. High-Code promotion remains fail-closed on `trusted_evidence_boundary`.

See [Generated Code Layout](generated-code-layout.md) and [Trusted Verification](trusted-verification-provisioning.md) for details.
