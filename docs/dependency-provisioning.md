# Dependency Provisioning

Manage Workspace database connectors, managed Go/Rust/Node.js SDKs, language servers, and video rendering from **Workspace Settings**. Go, Rust, and Node/TS components are grouped with SDK and LSP rows, explicit prerequisite plans, and ordered **Install all**.

![Dependency provisioning lifecycle from pinned catalog through download, SHA-256 verification, isolated staging, atomic activation, and ready state, with rollback and retry recovery](assets/diagrams/dependency-lifecycle.svg)

## Workspace Settings UI

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/showcase/settings-toolchains-dark.png">
  <img src="assets/showcase/settings-toolchains-light.png" alt="Workspace Settings Toolchains & LSP tab showing pinned Go Language Server (gopls) and Node.js 26 targets with Install and Repair actions" width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/showcase/settings-databases-dark.png">
  <img src="assets/showcase/settings-databases-light.png" alt="Workspace Settings Databases tab showing built-in MariaDB, MySQL, and PostgreSQL connector drivers as Ready" width="100%">
</picture>

The **Installation Activity** card shows the latest operation for the selected tab. Earlier history stays persisted in the bounded server API.

## Supported Platforms

| Platform | Managed toolchains &amp; video | Built-in DB connectors |
| --- | --- | --- |
| **Linux AMD64** | Supported (OS sandbox required); includes managed Go SDK + gopls and Rust SDK + rust-analyzer (native `cc`/`gcc` linker required for Rust) | `sqlite`, `postgres`, `mysql`, `mariadb` |
| **Intel macOS AMD64** | Supported (Seatbelt required); includes managed Go SDK + gopls and Rust SDK + rust-analyzer (Xcode Command Line Tools linker required for Rust) | `sqlite`, `postgres`, `mysql`, `mariadb` |
| **Windows AMD64** | Supported natively (one-time `mawam sandbox-setup`; Windows 10 1809+; OS isolation required); managed Rust SDK targets `x86_64-pc-windows-msvc` and requires Visual Studio Build Tools MSVC `link.exe` | `sqlite`, `postgres`, `mysql`, `mariadb` |

## Troubleshooting

| Symptom | Action |
| --- | --- |
| `checksum_mismatch` / `trust_pin_missing` | Update Workspace to a reviewed build; never bypass verification |
| `missing_prerequisite` | Install the missing prerequisite shown on the row: managed Go SDK (`go-sdk`) or Rust SDK (`rust-sdk`) before its LSP (or use **Install all**), a native Rust linker (gcc/clang on Linux, Xcode Command Line Tools on macOS, Visual Studio Build Tools MSVC `link.exe` on Windows), or Linux Chromium libs; explicit host overrides are opt-in only (`MAWAM_GO_BIN`, `MAWAM_GO_HOST_OVERRIDE`, `MAWAM_RUST_HOST_OVERRIDE`) |
| Windows reports sandbox setup required | Run the bundled or standalone CLI `sandbox-setup` once from an administrator account with same-account UAC consent, then Refresh/Repair; exact commands in [Running setup on Windows](windows-native-sandbox.md#running-setup-on-windows) |
| `unsupported_platform` on Windows ARM64 | Use an AMD64 host; Windows ARM64 is not supported |
| Settings closed during install | Reopen Settings; server-owned operations persist across reloads |

Pinned versions, operations API, actor-scoping, and recovery contracts live in [`docs/agent-references/verification-and-platform-evidence.md`](agent-references/verification-and-platform-evidence.md). Pre-redesign technical reference details are archived at the pinned commit linked from [`docs/agent-references/historical-evidence-archive.md`](agent-references/historical-evidence-archive.md).
