<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/public/favicon-dark.svg">
    <img src="web/public/favicon.svg" alt="Masih Awam Workspace logo" width="44" height="44">
  </picture>
</p>

<h1 align="center">Masih Awam Workspace</h1>

<p align="center">
  Build software with visual editors, source code, and AI agents in one local Go runtime.
</p>

<p align="center">
  <a href="https://workspace.masihawam.com">Website</a> ·
  <a href="https://github.com/Masih-Awam/Masih-Awam-Workspace/releases">Releases</a> ·
  <a href="#documentation">Docs</a> ·
  <a href="CONTRIBUTING.md">Contributing</a> ·
  <a href="AGENTS.md">Agent Rules</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/showcase/hero-workspace-dark.png">
    <img src="docs/assets/showcase/hero-workspace-light.png" alt="Masih Awam Workspace project catalog showing the Atlas Storefront Low-Code project and Atlas Commerce High-Code project" width="100%">
  </picture>
</p>

## Downloads

Pick a published tag and asset from [Releases](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases). The live [website](https://workspace.masihawam.com) shows current availability. Download only assets present on the tag you selected; ARM64 is not released.

The AMD64 release contract defines six assets plus `checksums.txt`:

- **Standalone CLI (headless/terminal):** `mawam-cli-linux-amd64`, `mawam-cli-windows-amd64.exe`, `mawam-cli-macos-amd64`
- **Desktop App (GUI + bundled CLI):** `mawam-desktop-linux-amd64.AppImage`, `mawam-desktop-windows-amd64-setup.exe`, `mawam-desktop-macos-amd64.dmg`

Verify your downloaded file with the [fail-closed checksum recipe](docs/cli-and-env.md#verify-a-downloaded-release-asset) before running or installing it. Desktop packages are unsigned; Windows needs WebView2 (and a one-time `mawam sandbox-setup` for native OS-isolated managed workloads), and Intel macOS needs macOS 12+. See [Native Windows Sandbox](docs/windows-native-sandbox.md). See [Desktop](docs/desktop.md) for install, update, and bundled CLI details.

## Two Modes, One Workspace

### Low-Code Studio

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/showcase/lowcode-dark.png">
  <img src="docs/assets/showcase/lowcode-light.png" alt="Low-Code Interface Designer showing the populated Atlas Storefront screen with navigation, order metrics, recent orders, and storefront activity" width="100%">
</picture>

Model data, logic, and UI visually with code generation. [Workflow guide](docs/projects-and-workflow.md)

### High-Code IDE

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/showcase/highcode-dark.png">
  <img src="docs/assets/showcase/highcode-light.png" alt="High-Code IDE showing the Atlas Commerce source editor with TypeScript code and the populated Dependencies sidebar" width="100%">
</picture>

Edit canonical source revisions with LSP, Git, and live sync. [Dependencies guide](docs/high-code-dependencies.md)

## Features

- **Visual authoring:** Drag-and-drop Data, Logic, and shadcn/ui screens.
- **Source editing:** Committed revisions, diff, history, and LSP diagnostics.
- **AI agents (MCP):** Shared domain engine over Streamable HTTP or local `stdio`.
- **Realtime sync:** Live UI updates after commits without reloading.
- **GitHub:** Per-user Device Flow/OAuth with scoped write grants.
- **Dependencies:** Pinned Workspace runtimes and consent-gated OSV scans.
- **Preview & publish:** Manual verification gates; never triggered by sync.

## Quick Start

Choose the CLI asset for your platform from [Releases](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases), verify it with the [checksum recipe](docs/cli-and-env.md#verify-a-downloaded-release-asset), then run the CLI (Linux example):

```bash
chmod +x mawam-cli-linux-amd64
./mawam-cli-linux-amd64 doctor
./mawam-cli-linux-amd64 start --open
```

Or build from source (Go 1.27.5 and Node.js 26.15.1):

```bash
npm --prefix apps ci --workspaces=false
npm run build        # production typecheck + SPA + content-aware embed sync + native binary
./bin/mawam serve    # or: npm start
```

### Development flow

```bash
npm --prefix apps ci --workspaces=false
npm run dev          # loopback Vite HMR (localhost:5173) + Go backend watcher (127.0.0.1:3000)
npm run dev:web      # frontend-only Vite dev server
npm run dev:backend  # backend-only rebuild/restart watcher
npm run typecheck    # app + test TypeScript projects
npm run test:web     # Vitest suite
npm run test:backend # Go tests
npm run check:boundaries
```

`npm run dev` proxies `/api`, `/mcp`, `/oidc`, `/.well-known`, `/healthz` and preview paths to the loopback backend with the dev origin as issuer, keeping cookies and same-origin/CSRF behavior intact. Production remains one native binary with embedded SPA/skills and no Node/Vite runtime. See [Development & Build Workflow](docs/development-build.md) and [Architecture](docs/architecture.md).

## Product Overview

![Masih Awam Workspace product overview: Desktop, CLI, Web browser, and MCP agents over one Go runtime powering Low-Code Studio and High-Code IDE, backed by local storage and an isolated sandbox](docs/assets/overview.svg)

## Documentation

- **Using Workspace:** [Projects & Workflow](docs/projects-and-workflow.md) · [Realtime Sync](docs/realtime-sync.md) · [MCP Architecture](docs/mcp-architecture.md) · [High-Code Dependencies](docs/high-code-dependencies.md) · [Dependency Provisioning](docs/dependency-provisioning.md) · [GitHub Integration](docs/github-integration.md)
- **Running & building:** [CLI & Environment](docs/cli-and-env.md) · [Production Deployment & Recovery](docs/production-guide.md) · [Desktop](docs/desktop.md) · [Architecture](docs/architecture.md) · [Generated Code Layout](docs/generated-code-layout.md) · [Backend README](backend/README.md)
- **Contributors & verification:** [Security Policy](SECURITY.md) · [Trusted Verification](docs/trusted-verification-provisioning.md) · [CI & Releases](docs/ci-and-releases.md) · [Agent References](docs/agent-references/README.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [AGENTS.md](AGENTS.md)

## Contributing & License

Read [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow and [AGENTS.md](AGENTS.md) for canonical agent rules.

Licensed under **GNU AGPL-3.0 (`AGPL-3.0-only`)**. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
