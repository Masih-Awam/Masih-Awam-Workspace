# Dependency Provisioning

Manage Workspace database connectors, Node.js toolchains, language servers, and video rendering from **Workspace Settings**.

![Dependency provisioning lifecycle from pinned catalog through download, SHA-256 verification, isolated staging, atomic activation, and ready state, with rollback and retry recovery](assets/diagrams/dependency-lifecycle.svg)

## Workspace Settings UI

<table>
  <tr>
    <th width="50%">Toolchains &amp; LSP</th>
    <th width="50%">Databases</th>
  </tr>
  <tr>
    <td><img src="assets/showcase/settings-toolchains.png" alt="Workspace Settings Toolchains & LSP tab showing pinned targets and Install buttons"></td>
    <td><img src="assets/showcase/settings-databases.png" alt="Workspace Settings Databases tab showing embedded connector drivers"></td>
  </tr>
</table>

The **Installation Activity** card shows the latest operation for the selected tab. Earlier history stays persisted in the bounded server API.

## Supported Platforms

| Platform | Managed toolchains &amp; video | Built-in DB connectors |
| --- | --- | --- |
| **Linux AMD64** | Supported (OS sandbox required) | `sqlite`, `postgres`, `mysql`, `mariadb` |
| **Intel macOS AMD64** | Supported (Seatbelt required) | `sqlite`, `postgres`, `mysql`, `mariadb` |
| **Windows AMD64** | Use WSL2 or remote `SANDBOX_URL` | `sqlite`, `postgres`, `mysql`, `mariadb` |

## Troubleshooting

| Symptom | Action |
| --- | --- |
| `checksum_mismatch` / `trust_pin_missing` | Update Workspace to a reviewed build; never bypass verification |
| `missing_prerequisite` | Install host prerequisite (`rustc`/`rust-src`, verified Go `>= 1.27.0`, or Linux libs) and retry |
| `unsupported_platform` on Windows | Use WSL2 or a remote sandbox for managed toolchains |
| Settings closed during install | Reopen Settings; server-owned operations persist across reloads |

Pinned versions, operations API, actor-scoping, and recovery contracts live in [`docs/agent-references/verification-and-platform-evidence.md`](agent-references/verification-and-platform-evidence.md).
