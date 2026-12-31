# Desktop Distribution

A thin Wails v3.2.0 native window over the **same** loopback Go runtime and state as the CLI.

> **Before installing:** choose a release tag and asset from [Releases](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases), then verify the downloaded file with the [fail-closed asset verification recipe](cli-and-env.md#verify-a-downloaded-release-asset). Desktop packages use `mawam-desktop-windows-amd64-setup.exe`, `mawam-desktop-linux-amd64.AppImage`, and `mawam-desktop-macos-amd64.dmg`; download only assets present on your selected tag. Packages are unsigned.

![Desktop Wails shell and CLI sharing one loopback runtime with HMAC attach, while Nexus device pairing and GitHub OAuth run in the system browser](assets/diagrams/desktop-runtime-ownership.svg)

## Platform Install, Update &amp; Uninstall

### Windows AMD64

- **Asset:** `mawam-desktop-windows-amd64-setup.exe` (per-user installer).
- **Prerequisites:** 64-bit Windows AMD64 + Microsoft Edge WebView2 Evergreen Runtime; the installer detects WebView2 and offers the official remediation link. For managed toolchains, previews, LSP, and video, run the bundled CLI once from an administrator account and approve its same-account UAC consent prompt: `& "$env:LOCALAPPDATA\Programs\Masih Awam Workspace\mawam.exe" sandbox-setup` (or Start Menu → Masih Awam Workspace → Masih Awam Workspace CLI → `mawam.exe sandbox-setup`). UAC elevation with different administrator credentials is not supported and fails before modifying setup. After it reports provisioned and verified, select Refresh in Settings → Toolchains & LSP; no restart or `PATH` entry is required. See [Running setup on Windows](windows-native-sandbox.md#running-setup-on-windows). WSL2 is not required.
- **Update / uninstall:** run a newer installer to update; uninstall via Settings / Apps. Project data is preserved.
- **Bundled CLI:** `%LOCALAPPDATA%\Programs\Masih Awam Workspace\mawam.exe` (PATH is not modified).

### Linux AMD64

- **Asset:** `mawam-desktop-linux-amd64.AppImage`.
- **Prerequisites:** x86-64 glibc Linux with GTK3/WebKitGTK 4.1 bundled. If FUSE is unavailable, use `APPIMAGE_EXTRACT_AND_RUN=1` or `--appimage-extract`.
- **Update / uninstall:** replace or remove the AppImage. Project data is preserved.
- **Bundled CLI:** `./mawam-desktop-linux-amd64.AppImage cli <command>`, or extracted `squashfs-root/usr/bin/mawam`.

### Intel macOS AMD64

- **Asset:** `mawam-desktop-macos-amd64.dmg` containing **Masih Awam Workspace.app**.
- **Prerequisites:** macOS 12+ on Intel x64 (Apple Silicon and universal builds are out of scope). Right-click → Open the unsigned app the first time.
- **Update / uninstall:** replace or delete the app. Project data is preserved.
- **Bundled CLI:** `"/Applications/Masih Awam Workspace.app/Contents/MacOS/mawam"`.

Installing, updating, or uninstalling a desktop package never deletes projects, credentials, databases, or runtime state under XDG / `MAWAM_HOME`. Windows SmartScreen and macOS Gatekeeper warn on first launch; do not disable OS security controls.

Verify every CLI, installer, AppImage, or DMG with the verification-only recipe in [CLI &amp; Environment](cli-and-env.md#verify-a-downloaded-release-asset) before opening or running it. Execution commands are separated there by asset type (standalone CLI vs desktop package).

## Runtime Ownership

- **Shared state:** Desktop and CLI share XDG / `MAWAM_HOME` paths, projects, DB, and logs.
- **Daemon lifetime:** Closing Desktop stops only a desktop-owned daemon. CLI-owned runtimes stay running.
- **External auth (RFC 8252):** Nexus device pairing and GitHub OAuth open in the system browser; no tokens are exposed to desktop JS.
- **Replacement access:** `mawam desktop` launches the installed native shell; use `mawam start --open` for browser mode.

## Troubleshooting

| Symptom | Action |
| --- | --- |
| `mawam desktop` says missing | Install the desktop package or set `MAWAM_DESKTOP_BIN` |
| Incompatible / unverified runtime | Run `mawam status` or `mawam stop`, then relaunch |
| AppImage will not mount | Use `APPIMAGE_EXTRACT_AND_RUN=1` or `--appimage-extract` |
| Sign-in expired | Return to Desktop and click Retry (5-minute transactions) |

Native smoke evidence, HMAC attach checks, and WebView policy internals live in [`docs/agent-references/verification-and-platform-evidence.md`](agent-references/verification-and-platform-evidence.md). Pre-redesign CLI/environment and desktop reference details remain available at the pinned commit linked from [`docs/agent-references/historical-evidence-archive.md`](agent-references/historical-evidence-archive.md).
