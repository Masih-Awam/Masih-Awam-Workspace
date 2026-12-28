# Desktop, CLI & Web Distribution

One Masih Awam Workspace product with three entry points over the **same** authoritative Go runtime and embedded React Studio SPA:

```mermaid
flowchart LR
  P["Desktop package\nWindows installer / Linux AppImage / Intel macOS DMG"] --> D["mawam desktop / native launcher"]
  C["Standalone CLI or bundled CLI\nmawam_*_amd64"] --> R["Shared Workspace runtime\n127.0.0.1:8787 + embedded Studio SPA + API + MCP"]
  D --> W["Wails v3.2.0 native WebView\nwindow loads loopback Studio origin"]
  W --> R
  B["System browser\nweb mode / auth handoff"] --> R
  R --> S["Shared projects, DB, config, credentials, sandbox & daemon"]
  W -. "external browser only" .-> A["Nexus / GitHub authorization\nRFC 8252 external user-agent"]
  A --> R
```

- **Not a second backend:** the desktop layer is a thin Wails v3.2.0 Go presentation shell (`backend/cmd/mawam-desktop`, its own `go.mod` so the headless CLI never links GTK/WebKit/Wails). The existing `mawam serve` runtime remains authoritative on one loopback origin.
- **Not a browser tab:** the native window uses OS window chrome, taskbar/Dock/application menu, and the canonical `0...n` app icon from `brand/`. External links and authorization open in the system browser; `mawam desktop` never silently falls back to a browser window.
- **Standalone headless CLI preserved:** raw `mawam_linux_amd64`, `mawam_windows_amd64.exe`, and `mawam_darwin_amd64` remain pure-Go `CGO_ENABLED=0` builds with all existing commands, exit codes, stdio MCP framing, healthcheck and `_connector` multicall dispatch. They require no GTK/WebKit, desktop package, or display server.

## Packages & platform prerequisites

| OS | Standalone CLI (unchanged) | Desktop package | Desktop prerequisites |
| --- | --- | --- | --- |
| Windows x64 | `mawam_windows_amd64.exe` | `mawam_windows_amd64_setup.exe` (per-user NSIS installer) | 64-bit Windows + Microsoft Edge WebView2 Evergreen Runtime; installer detects it and offers the official remediation link |
| Linux x64 | `mawam_linux_amd64` | `mawam_linux_amd64.AppImage` | x86-64 Linux with FUSE or `--appimage-extract-and-run`; GTK3 + WebKitGTK 4.1 baseline (bundled in the AppImage; system crypto/loader ABI providers may be used) |
| Intel macOS x64 | `mawam_darwin_amd64` | `mawam_darwin_amd64.dmg` containing `Masih Awam Workspace.app` | macOS 12+ on Intel x64; Apple Silicon (ARM64) and universal builds are out of scope |

- Architecture is **AMD64 (x64) only**; there are no ARM builds.
- Wails is pinned to **v3.2.0**. Linux desktop is built with the Wails **GTK3 + WebKitGTK 4.1** backend (`-tags production,gtk3`), not GTK4/WebKitGTK 6.0. CI installs Wails/native GTK packages only in the desktop build steps.
- Packaging tools are pinned: `linuxdeploy` `1-alpha-20251107-1`, `appimagetool` `1.9.1` (SHA-256 verified in `scripts/desktop/common.mjs`), Wails's embedded `linuxdeploy-plugin-gtk.sh` from v3.2.0. Windows packaging uses NSIS 3.10; macOS uses native `hdiutil`/`codesign`.
- Packages are unsigned: Windows SmartScreen and macOS Gatekeeper warn on first launch. Do not disable OS security controls; follow the normal "More info → Run anyway"/right-click Open flow. Signing/notarization is out of scope.
- Windows desktop launch does **not** add Windows workload isolation. Keep the documented Windows degraded sandbox/WSL2 guidance; GUI launch never requires WSL2.

## Install, update, uninstall

### Windows x64

1. Run `mawam_windows_amd64_setup.exe`. It installs per-user under `%LOCALAPPDATA%\Programs\Masih Awam Workspace` and creates a Start Menu shortcut (desktop shortcut is optional in Components).
2. Start **Masih Awam Workspace** from the Start Menu. The installer bundles `mawam.exe` next to the GUI launcher; terminal access is explicit at `%LOCALAPPDATA%\Programs\Masih Awam Workspace\mawam.exe` (the installer does not blindly rewrite `PATH`). A Start Menu CLI shortcut opens a prompt in that folder.
3. Uninstall from Settings/Apps or `uninstall.exe`. Program files and shortcuts are removed; user projects, credentials, databases and runtime state under `%LOCALAPPDATA%\mawam` (or `MAWAM_HOME`) are preserved by default.

### Linux x64

1. Verify and run the AppImage:

   ```bash
   chmod +x mawam_linux_amd64.AppImage
   ./mawam_linux_amd64.AppImage
   ```

   If FUSE is unavailable, use `APPIMAGE_EXTRACT_AND_RUN=1 ./mawam_linux_amd64.AppImage` or `./mawam_linux_amd64.AppImage --appimage-extract` then `./squashfs-root/AppRun`.
2. The AppImage contains a desktop entry and icon, plus the compatible CLI. Terminal access without extracting: `./mawam_linux_amd64.AppImage cli version` / `cli doctor` / `cli start`. Extracting exposes `squashfs-root/usr/bin/mawam` and `squashfs-root/usr/bin/mawam-desktop`.
3. To install/update for your desktop, extract or use your desktop environment's AppImage integration; there is no DEB/RPM/Flatpak/Snap package in scope. Remove the AppImage and its integration entry to uninstall; user data in XDG directories or `MAWAM_HOME` is preserved.
4. Supported baseline is x86-64 glibc Linux with GTK3/WebKitGTK 4.1; the AppImage is built on the current Ubuntu x64 runner and bundles the GTK/WebKit stack. Not every distribution/container is claimed. `mawam cli doctor` reports the active sandbox driver.

### Intel macOS x64

1. Open `mawam_darwin_amd64.dmg`, drag **Masih Awam Workspace.app** to Applications, then right-click → Open the first time (unsigned). The bundle has native Info.plist, icon, Dock integration and the CLI inside `Contents/MacOS`.
2. Terminal access is explicit: `"/Applications/Masih Awam Workspace.app/Contents/MacOS/mawam" version` (add a user-approved symlink yourself if desired). The bundled CLI works headlessly and uses the same shared state.
3. Update by replacing the app; uninstall by deleting the app. User data under XDG/`MAWAM_HOME` paths is preserved. Apple Silicon is not supported by this Intel DMG.

## Native smoke evidence (Linux)

![Linux AppImage native window under Xvfb showing the Studio login and external-browser waiting state](assets/desktop-smoke-linux.png)

The contributor smoke launched the built AppImage under Xvfb, verified the `/healthz` version/revision and embedded Studio SPA, captured the real Wails window, observed the external-browser handoff URL through a controlled `xdg-open`, and verified graceful shutdown removed the desktop-owned daemon metadata/process. Windows/macOS package contents and CLI/installer behavior are verified on native runners when available; interactive GUI launch on hosted Windows/macOS runners is reported explicitly rather than assumed.

## Commands & lifecycle

| Entry | Command | Behavior |
| --- | --- | --- |
| CLI | `mawam serve` / `start` / `stop` / `restart` / `status` / `logs` / `mcp` / `doctor` / `version` | Unchanged standalone behavior and exit codes |
| CLI | `mawam desktop [--port N] [--bind HOST] [--issuer URL] [--web-dir DIR]` | Launches/focuses the installed native desktop entry point; fails clearly with installation guidance when desktop components are missing (never opens a browser) |
| Desktop | Start Menu / AppImage / app bundle or `mawam desktop` | Native Wails window loads the existing loopback Studio origin |

### Shared runtime ownership & lifetime

- Desktop and CLI share XDG paths, `MAWAM_HOME`, projects, credentials, database migrations, logs and the background daemon. There is no second port, proxy or profile.
- **Attach rules:** desktop resolves the same profile ID and only attaches to a running runtime after proving ownership locally: mode-`0600` `mawam.instance.json` in the shared state directory (instance id, random token, PID, profile id, version, revision, issuer), PID liveness, same-user/file-permission check, and a token-authenticated `/api/v1/runtime/identity` response matching the metadata and exact compiled version/revision. HTTP 200 or a spoofable header alone is never trusted.
- **Startup coordination:** CLI/desktop starts serialize on the profile's `mawam.lock` (`flock`/Windows file lock). Stale PID/instance metadata from dead processes is cleaned. A foreign listener on the configured port is reported with actionable guidance and is never killed. Incompatible running revisions fail clearly and suggest `mawam stop` before retrying.
- **Desktop-initiated runtime:** when no verified runtime exists, desktop launches the bundled `mawam serve` process detached, tagged `owner=desktop:<launch-token>:<desktop-pid>`. Closing the desktop window gracefully stops that owned daemon. If the desktop crashed, a relaunch adopts the orphaned desktop-owned daemon (only when the recorded desktop PID is dead) so closing the new window cleans it up. If the runtime was started by the CLI (or another live owner), desktop attaches and leaves it running on window close. Use `mawam stop` for an explicit stop; `mawam status` shows owner/verification/version.
- **Double launch:** Wails single-instance data uses the profile-scoped OS lock and focuses/shows the existing window instead of spawning another desktop window.
- **Crash/relaunch:** a crashed desktop leaves metadata pointing at its daemon (if the daemon is still alive) or stale metadata is cleaned on the next start; relaunch re-verifies and attaches or starts cleanly.
- **No browser/WebView cookie sharing claim:** browser and WebView have separate cookie jars by design; sign-in uses the handoff below.

## Authentication, navigation & security

```mermaid
sequenceDiagram
  participant W as Desktop WebView
  participant R as Loopback Workspace runtime
  participant B as System browser (separate cookie jar)
  participant P as Nexus / GitHub
  W->>R: POST /api/v1/auth/desktop/start (same-origin JSON)
  R-->>W: transactionId + loopback browser URL (sets HttpOnly desktop-instance cookie)
  W->>B: open URL in system browser
  B->>R: GET /api/v1/auth/desktop/authorize?tx=...
  R->>P: PKCE S256 + state + nonce redirect
  P->>R: /api/v1/auth/callback with code/state + browser OIDC tx cookie
  R->>R: verify issuer/PKCE/state/nonce/signature; store completed proof bound to tx+instance
  R-->>B: completion HTML only (no tokens in URL/JS; no browser cookie delivery)
  W->>R: POST /api/v1/auth/desktop/status (instance cookie)
  R-->>W: one-time consume + fresh HttpOnly mawam_sso_session cookie; JSON status only
```

- **RFC 8252:** Nexus credential entry and GitHub direct/broker OAuth always happen in the system browser; existing Device Flow remains supported (verification URL opens externally). Existing web-only login is unchanged.
- **Desktop handoff transaction:** short-lived (5 min), high-entropy, single-use server-side transaction bound to the initiating desktop instance (`mawam_desktop_instance` HttpOnly cookie) and the successfully authenticated OIDC transaction (`state`/`nonce`/PKCE/issuer/signature/redirect checks). Completion is consumed atomically for the matching instance and delivers a normal fresh HttpOnly session cookie to the WebView through existing sealing/session machinery. No bearer/refresh/ID token is exposed to JS, storage, URL/query, logs, clipboard or native bridge. Replay, wrong-instance, expiry, cancellation, rejected callback and provider denial are rejected and covered by focused tests.
- **GitHub desktop handoff:** `POST /api/v1/github/desktop/start` creates a server-side handoff bound to the same authenticated desktop instance/profile, opens `/api/v1/github/desktop/authorize` in the system browser, and returns completion through `/api/v1/github/desktop/status` without sending tokens or a session cookie to the browser. Cancel/error/expiry/replay are bounded. Device Flow and all web browser OAuth paths remain unchanged.
- **Native window restrictions:** the Wails window loads only the verified loopback origin. No Go services are bound (`Services` empty, `/wails/runtime.js` is not served on the Workspace loopback server), no generic shell/filesystem/process/eval binding exists. A narrow raw bridge accepts only a per-launch random token over the first-party origin and only an `open-external:<http(s) URL>` action validated to HTTP(S) without credentials; SPA click/submit/popup guards keep same-origin navigation in-window and send external links to the system browser. Generated previews/iframes remain under existing sandbox/CSP (`sandbox allow-scripts`, `connect-src 'none'`, no top navigation/popups/forms) and cannot acquire the main-frame bridge.
- **Limitations reported honestly:** Linux single-instance focus relies on the Wails v3.2.0 D-Bus session-bus lock; headless sessions without a session bus run with a warning and cannot focus an earlier window. Wails v3.2.0 has no cross-platform download-manager/native navigation-policy API; desktop therefore combines first-party URL loading, SPA/native click-popup guards, sandboxed preview CSP and the isolated bridge (verified no bound Wails services). Browser-tab downloads of generated artifacts and file inputs rely on WebView behavior and are not claimed as uniformly native-save-verified across every OS. No release signing/notarization is provided.

## Troubleshooting

| Symptom | Action |
| --- | --- |
| `mawam desktop` says desktop components are not installed | Install the desktop package for the OS, or set `MAWAM_DESKTOP_BIN` to the installed `mawam-desktop` executable. For browser mode use `mawam start --open`; desktop never substitutes a browser window. |
| Desktop says the runtime is incompatible / unverified | Run `mawam status`; if it is an old build run `mawam stop` then relaunch the desktop app. Never kill arbitrary listeners on the port. |
| Port already in use by a foreign process | Stop that process or pass another loopback `--port`/`--issuer` (for example `mawam desktop --port 8790 --issuer http://localhost:8790`) to both desktop/CLI as needed. |
| Windows startup shows WebView2 requirement | Install Microsoft Edge WebView2 Evergreen Runtime (installer offers the official download link), then rerun setup. |
| Linux AppImage will not mount | Use `APPIMAGE_EXTRACT_AND_RUN=1 ./mawam_linux_amd64.AppImage` or extract with `--appimage-extract`. Ensure GTK3/WebKitGTK 4.1 baseline on the distro. |
| macOS refuses to open unsigned app | Right-click the app → Open (or System Settings → Privacy & Security) instead of disabling Gatekeeper. |
| Sign-in browser tab closed / expired | Return to the desktop window and click Retry (or Cancel then Continue with Nexus). Transactions expire after 5 minutes and cannot be replayed. |
| Background runtime status | `mawam status` shows PID, verified metadata, owner and version; `mawam stop` stops it explicitly. |

References: [Wails v3.2.0](https://github.com/wailsapp/wails/releases/tag/v3.2.0), [Wails platform docs](https://v3.wails.io/), [RFC 8252](https://www.rfc-editor.org/rfc/rfc8252.html) (external user-agent, loopback redirects), [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html) (OAuth security), [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html) (API problem details).
