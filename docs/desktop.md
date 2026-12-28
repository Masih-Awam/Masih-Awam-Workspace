# Desktop Distribution

A thin Wails v3.2.0 native window over the **same** loopback Go runtime and state as the CLI.

> **Availability:** Published `v0.1.0` ships CLI binaries only. Desktop installers are part of the planned six-asset AMD64 contract and are not published yet.

![Desktop Wails shell and CLI sharing one loopback runtime with HMAC attach, while Nexus OIDC and GitHub OAuth run in the system browser](assets/diagrams/desktop-runtime-ownership.svg)

## Platform Install &amp; Uninstall (Planned Assets)

| OS | Asset | Install | Uninstall |
| --- | --- | --- | --- |
| **Windows AMD64** | `mawam_windows_amd64_setup.exe` | Per-user installer (WebView2 required) | Settings / Apps (data preserved) |
| **Linux AMD64** | `mawam_linux_amd64.AppImage` | `chmod +x` and run (GTK3/WebKitGTK 4.1) | Delete AppImage (XDG data preserved) |
| **Intel macOS AMD64** | `mawam_darwin_amd64.dmg` | Drag to Applications; right-click Open | Delete app (Intel Macs only) |

Packages are unsigned; SmartScreen and Gatekeeper warn on first launch. ARM64 / Apple Silicon is out of scope.

## Runtime Ownership

- **Shared state:** Desktop and CLI share XDG / `MAWAM_HOME` paths, projects, DB, and logs.
- **Daemon lifetime:** Closing Desktop stops only a desktop-owned daemon. CLI-owned runtimes stay running.
- **External auth (RFC 8252):** Nexus SSO and GitHub OAuth open in the system browser; no tokens are exposed to desktop JS.

## Troubleshooting

| Symptom | Action |
| --- | --- |
| `mawam desktop` says missing | Install the desktop package or set `MAWAM_DESKTOP_BIN` |
| Incompatible / unverified runtime | Run `mawam status` or `mawam stop`, then relaunch |
| AppImage will not mount | Use `APPIMAGE_EXTRACT_AND_RUN=1` or `--appimage-extract` |
| Sign-in expired | Return to Desktop and click Retry (5-minute transactions) |

Native smoke evidence, HMAC attach checks, and WebView policy internals live in [`docs/agent-references/verification-and-platform-evidence.md`](agent-references/verification-and-platform-evidence.md).
