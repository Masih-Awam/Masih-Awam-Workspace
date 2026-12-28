<p align="center">
  <img src="web/public/favicon.svg" alt="Masih Awam Workspace logo" width="44" height="44">
</p>

<h1 align="center">Masih Awam Workspace</h1>

<p align="center">
  Build software with visual editors, source code, and AI agents in one local Go runtime.
</p>

<p align="center">
  <a href="https://github.com/Masih-Awam/Masih-Awam-Workspace/releases">Releases</a> ·
  <a href="#documentation">Docs</a> ·
  <a href="CONTRIBUTING.md">Contributing</a> ·
  <a href="AGENTS.md">Agent Rules</a>
</p>

<p align="center">
  <img src="docs/assets/showcase/landing-hero.png" alt="Masih Awam Workspace landing page hero showing visual studio, source editor, and Git surfaces" width="100%">
</p>

## Downloads

Latest published release: **`v0.1.0`** (CLI binaries + `checksums.txt`). Desktop packages are part of the planned six-asset AMD64 contract and are not published yet. Verify available assets with `gh release view --repo Masih-Awam/Masih-Awam-Workspace --json assets`.

| Platform | CLI (`v0.1.0`) | Desktop (planned) | Notes |
| --- | --- | --- | --- |
| **Windows AMD64** | [`mawam_windows_amd64.exe`](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.0/mawam_windows_amd64.exe) | `setup.exe` (not published) | WSL2 for OS sandbox |
| **Linux AMD64** | [`mawam_linux_amd64`](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.0/mawam_linux_amd64) | `AppImage` (not published) | `bwrap` or Landlock |
| **Intel macOS AMD64** | [`mawam_darwin_amd64`](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.0/mawam_darwin_amd64) | `dmg` (not published) | Seatbelt · Intel only |

ARM64 / Apple Silicon builds are not released. Always verify [`checksums.txt`](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/v0.1.0/checksums.txt) using the [fail-closed recipe](docs/cli-and-env.md#verify-a-downloaded-release-asset) before running a binary.

## Two Modes, One Workspace

<table>
  <tr>
    <th width="50%">Low-Code Studio</th>
    <th width="50%">High-Code IDE</th>
  </tr>
  <tr>
    <td>
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/assets/showcase/lowcode-dark.png">
        <img src="docs/assets/showcase/lowcode-light.png" alt="Masih Awam Workspace Low-Code visual flow Studio">
      </picture>
      <br>Model data, logic, and UI visually with code generation. <a href="docs/projects-and-workflow.md">Workflow guide →</a>
    </td>
    <td>
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/assets/showcase/highcode-dark.png">
        <img src="docs/assets/showcase/highcode-light.png" alt="Masih Awam Workspace High-Code IDE with sidebar Dependencies">
      </picture>
      <br>Edit canonical source revisions with LSP, Git, and live sync. <a href="docs/high-code-dependencies.md">Dependencies guide →</a>
    </td>
  </tr>
</table>

## Features

- **Visual authoring:** Drag-and-drop Data, Logic, and shadcn/ui screens.
- **Source editing:** Committed revisions, diff, history, and LSP diagnostics.
- **AI agents (MCP):** Shared domain engine over Streamable HTTP or local `stdio`.
- **Realtime sync:** Live UI updates after commits without reloading.
- **GitHub:** Per-user Device Flow/OAuth with scoped write grants.
- **Dependencies:** Pinned Workspace runtimes and consent-gated OSV scans.
- **Preview & publish:** Manual verification gates; never triggered by sync.

## Quick Start

Verify your downloaded CLI first with the [checksum recipe](docs/cli-and-env.md#verify-a-downloaded-release-asset), then run:

```bash
chmod +x mawam_linux_amd64
./mawam_linux_amd64 doctor
./mawam_linux_amd64 start --open
```

Or build from source (Go 1.27.5+ and Node.js 26 LTS):

```bash
npm --prefix apps ci --workspaces=false
npm --prefix apps run build
node scripts/sync-webui.mjs
go -C backend build -o ../bin/mawam ./cmd/mawam
./bin/mawam serve
```

## Overview

![Masih Awam Workspace product overview: Desktop, CLI, Web browser, and MCP agents over one Go runtime powering Low-Code Studio and High-Code IDE](docs/assets/overview.svg)

## Documentation

| Guide | Topic |
| --- | --- |
| [Projects & Workflow](docs/projects-and-workflow.md) | Low-Code and High-Code authoring |
| [Architecture](docs/architecture.md) | Runtime layers, storage, trust boundaries |
| [Realtime Sync](docs/realtime-sync.md) | Live updates, lazy tabs, conflict safety |
| [MCP Architecture](docs/mcp-architecture.md) | HTTP/SSO vs local `stdio` agent paths |
| [High-Code Dependencies](docs/high-code-dependencies.md) | Sidebar graph and OSV consent flow |
| [Dependency Provisioning](docs/dependency-provisioning.md) | Settings installers and recovery |
| [GitHub Integration](docs/github-integration.md) | Auth, grants, and repository sync |
| [Generated Code Layout](docs/generated-code-layout.md) | Output trees and target stacks |
| [CLI & Environment](docs/cli-and-env.md) | Install, checksums, commands, env vars |
| [Desktop](docs/desktop.md) | Platform lifecycle and runtime ownership |
| [CI & Releases](docs/ci-and-releases.md) | Manual CI, assets, patch versioning |
| [Trusted Verification](docs/trusted-verification-provisioning.md) | Implemented vs deferred boundary |
| [Backend README](backend/README.md) | Go entry points and quick start |
| [Agent References](docs/agent-references/README.md) | Deep contracts, inventories, evidence |

## Contributing & License

Read [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow and [AGENTS.md](AGENTS.md) for canonical agent rules.

Licensed under **GNU AGPL-3.0 (`AGPL-3.0-only`)**. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
