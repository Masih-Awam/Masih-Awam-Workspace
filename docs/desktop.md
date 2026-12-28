# Desktop, CLI & Web Distribution

One Masih Awam Workspace product with three entry points over the **same** authoritative Go runtime and embedded React Studio SPA. **Availability (validated 2026-12-29):** the latest published release `v0.1.0` contains only the three standalone CLI binaries plus `checksums.txt`; desktop packages are part of the planned six-asset AMD64 release contract and are **not published yet**. Desktop commands/install sections below apply once a release includes those assets (`gh release view --repo Masih-Awam/Masih-Awam-Workspace --json assets`).

```mermaid
flowchart LR
  P["Desktop package\nWindows installer / Linux AppImage / Intel macOS DMG"] --> D["mawam desktop / native launcher"]
  C["Standalone CLI or bundled CLI\nmawam_*_amd64"] --> R["Shared Workspace runtime\n127.0.0.1:8787 + embedded Studio SPA + API + MCP"]
  D --> W["Wails v3.2.0 native WebView\ninert bootstrap → verified loopback Studio origin"]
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

| OS | Standalone CLI (published in `v0.1.0`) | Desktop package (planned contract; not published in `v0.1.0`) | Desktop prerequisites |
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

> These instructions apply to a release that includes desktop packages. As of 2026-12-29, `v0.1.0` ships CLI-only assets; do not run the desktop installer commands expecting a current download until a later release publishes them.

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

`scripts/desktop/native-smoke.mjs` runs on every OS build job and requires an interactive GUI session (Xvfb on Linux, desktop session on Windows, Aqua on macOS). It extracts/installs the actual shipped package, launches the native app, verifies `/healthz` version/revision and the embedded Studio SPA, proves a visible native window (X11 probe/screenshot, Win32 `MainWindowHandle`/title, or CoreGraphics window probe), performs a controlled close, and verifies the desktop-owned daemon and metadata exit cleanly.

A second fixture launch through the packaged desktop (`--web-dir`) verifies the native boundary with real WebView behavior: after the inert bootstrap document, the first Studio document immediately attempts an external redirect (before the desktop bridge is injected), then attempts untrusted top-level navigation and a native popup, and all are blocked; later untrusted top-level navigation and server redirect to an external origin are blocked, native popups (including one bypassing the injected JS open handler) are blocked, a sandboxed preview iframe cannot reach the desktop bridge and its spoofed generic message cannot open the system browser, external-browser handoff still works through the bridge, and the packaged file-input/download-attribute surface is usable. Actual OS file-picker/save-dialog interaction is not automated; it remains OS/WebView-managed and is reported separately from verified fixture checks.

## Commands & lifecycle

| Entry | Command | Behavior |
| --- | --- | --- |
| CLI | `mawam serve` / `start` / `stop` / `restart` / `status` / `logs` / `mcp` / `doctor` / `version` | Unchanged standalone behavior and exit codes |
| CLI | `mawam desktop [--port N] [--bind HOST] [--issuer URL] [--web-dir DIR]` | Launches/focuses the installed native desktop entry point; fails clearly with installation guidance when desktop components are missing (never opens a browser) |
| Desktop | Start Menu / AppImage / app bundle or `mawam desktop` | Native Wails window loads the existing loopback Studio origin (once a release includes desktop assets; `v0.1.0` is CLI-only) |

### Shared runtime ownership & lifetime

- Desktop and CLI share XDG paths, `MAWAM_HOME`, projects, credentials, database migrations, logs and the background daemon. There is no second port, proxy or profile.
- **Attach rules:** desktop resolves the same profile ID and only attaches to a loopback-bound runtime after proving ownership locally. `mawam.instance.json` must be a regular non-symlink file owned by the current user with owner-only permissions (Unix mode `0600`; Windows current-user owner and a DACL granting only the current user/SYSTEM/Administrators). Metadata records instance ID, a random metadata secret, PID **and** an OS process-start identity token, owner, profile, version/revision, exact listener host/port, issuer, and start time. The verifier checks PID liveness and process-start identity (rejecting PID reuse), then sends a fresh random challenge (never the secret) directly to the recorded loopback IP/port using a no-proxy, no-redirect HTTP client. `/api/v1/runtime/identity` must return an HMAC-SHA256 proof over the challenge and identity fields using the metadata secret, matching every metadata field and the compiled version/revision. HTTP 200, a spoofed/replayed proof, redirects, a fake listener, or a mismatched port/bind host never verify.
- **Desktop origin binding:** desktop validates that its configured bind host is loopback (`127.0.0.1`, `::1`, or `localhost`), its issuer is loopback, and the issuer port equals the listener port before starting or attaching. The runtime also validates the actual bound listener is loopback before writing metadata.
- **Startup coordination:** CLI/desktop starts, stops, cleanup and foreground `serve` ownership claims serialize on the profile's `mawam.lock` (`flock`/Windows file lock). Launched daemons inherit a flag that the parent already holds the lock during startup verification. A foreground `mawam serve` cannot race into duplicate ownership; a second owner fails clearly. Stale metadata from dead processes or reused PIDs is cleaned under the lock. A foreign listener on the configured port is reported with actionable guidance and is never killed. Incompatible running revisions fail clearly and suggest `mawam stop` before retrying.
- **Authenticated graceful shutdown:** `mawam stop` and owned-window cleanup authenticate the exact runtime process + challenge proof, then call `POST /api/v1/runtime/shutdown` with a fresh challenge-bound HMAC proof (also no secret transmission). The runtime performs its normal graceful Fiber/database shutdown. Only if that times out is forced termination allowed, and only after immediately re-verifying both process-start identity and the live runtime challenge proof. Legacy PID-only files and unverifiable processes are never signalled; on Windows normal stop never calls `TerminateProcess` directly.
- **Desktop-initiated runtime:** when no verified runtime exists, desktop launches the bundled `mawam serve` process detached, tagged `owner=desktop:<launch-token>:<desktop-pid>`. Closing the desktop window gracefully stops that owned daemon. If the desktop crashed, a relaunch adopts the orphaned desktop-owned daemon (only when the recorded desktop PID is dead) so closing the new window cleans it up. If the runtime was started by the CLI (or another live owner), desktop attaches and leaves it running on window close. Use `mawam stop` for an explicit stop; `mawam status` shows owner/verification/version.
- **Double launch:** a per-profile OS file lock (`state/mawam.desktop.lock`) is held for the desktop lifetime. On native platforms with Wails single-instance support the second launch notifies and focuses the existing window and exits. If the native facility is unavailable (for example a bare Linux session without a D-Bus session bus), the second process refuses to create a window and exits with clear guidance; it never opens a second desktop window.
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
- **Desktop handoff transaction:** short-lived (5 min), high-entropy, single-use server-side transaction bound to the initiating desktop instance **and cookie generation** (`mawam_desktop_instance` sealed HttpOnly cookie) plus the successfully authenticated OIDC transaction (`state`/`nonce`/PKCE/issuer/signature/redirect checks). Completion is consumed atomically for the matching instance/generation and delivers a normal fresh HttpOnly session cookie plus a rotated instance generation to the WebView through existing sealing/session machinery. No bearer/refresh/ID token is exposed to JS, storage, URL/query, logs, clipboard or native bridge. Replay, wrong-instance/wrong-generation, expiry, cancellation, rejected callback and provider denial are rejected and covered by focused tests.
- **Desktop logout:** `POST /api/v1/logout` detects the desktop instance cookie, cancels all pending/completed desktop auth transactions and GitHub handoffs for that instance, revokes the tracked session generation, clears the desktop-instance and session cookies, and returns `{"desktop":true}`. It does **not** build or return a provider `end_session_url` (which would contain `id_token_hint`) to desktop JavaScript, and desktop never navigates to the provider logout URL.
- **GitHub desktop handoff:** `POST /api/v1/github/desktop/start` creates a handoff bound to the same authenticated desktop instance/generation/session hash/user and opens `/api/v1/github/desktop/authorize` in the system browser. Status/cancel require the same live generation/session hash; a logout or same-user new login rotates generation/session and invalidates old handoffs. Callback completion and cancellation are coordinated atomically: callback validates the live session/generation before the outbound exchange, then performs the final status/session/generation check plus credential upsert under the desktop auth transition lock that also serializes cancellation and logout. Cancellation/logout/new login therefore prevents the write entirely; no connection is persisted and no rollback disconnect is issued, so an existing GitHub connection is preserved. Completion returns through `/api/v1/github/desktop/status` without sending tokens or a session cookie to the browser. Cancel/error/expiry/replay are bounded; Device Flow and web browser OAuth paths remain unchanged.
- **Desktop login atomicity & no revival:** desktop login completion (consume proof, seal session cookie with its desktop instance/generation binding, rotate generation, activate the authoritative desktop session registry, emit cookies) and desktop logout/cancellation serialize on one transition lock. The registry stores a permanent revocation tombstone per desktop instance; `currentUser` validates every desktop-issued sealed session by its embedded binding against the live generation and the actual accepted session credential; a missing companion cookie cannot bypass validation and malformed or mismatched companion cookies are rejected, so stale/revoked sessions can never reactivate through a late status poll or replayed cookie. Web-issued sealed sessions omit the desktop binding and retain existing web login/logout semantics; a competing legacy cookie never overrides the credential actually accepted. A new sign-in after logout uses a fresh desktop instance.
- **Native navigation/popup policy (platform-level):** the Wails window starts on an inert, scriptless, same-origin bootstrap page (`GET /api/v1/desktop/bootstrap`, CSP `default-src 'none'`, no project code, remote resources or desktop bridge). Only after that inert document finishes loading does the shell install and verify the native policy, and only then navigate to the real Studio URL; policy install/verification failure marks failure and closes the window fail-closed. A native boundary blocks non-first-party top-level navigation, external redirects and popups before Studio page execution: WebKitGTK `decide-policy`/`create` hooks with live signal verification on Linux, injected `WKNavigationDelegate` policy methods with origin verification on macOS, and WebView2 `NavigationStarting` policy plus `NewWindowRequested` handling with pinned-controller verification on Windows. The bridge is injected only after the native layer verifies the current main-frame URI/origin (`webkit_web_view_get_uri`, `WKWebView location.origin`, or WebView2 `location.origin`), never on the bootstrap path, and the injected script also checks top-frame identity, `location.origin` and the bootstrap path. Bridge dispatch requires native security to be ready and the trusted frame origin: macOS requires `IsMainFrame` plus first-party origin; Windows requires both WebView2 top-origin and posting-frame origin to be the loopback origin; Linux uses a dedicated per-launch top-frame-only WebKit message channel with a random handler name and checks the live WebKit URI, rejecting the generic Wails raw bridge. No Go services are bound (`Services` empty, `/wails/runtime.js` is not served on the Workspace loopback server), no generic shell/filesystem/process/eval binding exists. Only the token-bound `open-external:<http(s) URL>` action is dispatched to the system browser after HTTP(S)-without-credentials validation. SPA click/submit/popup guards remain as defense-in-depth. Generated previews/iframes remain under existing sandbox/CSP and cannot acquire the main-frame bridge.
- **Limitations reported honestly:** Linux single-instance focus relies on the Wails v3.2.0 D-Bus session-bus lock; without a session bus a second launch exits with clear guidance instead of opening a duplicate window. Wails v3.2.0 has no public cross-platform navigation-policy or download-manager API. Linux/macOS use OS WebView policy hooks; Windows uses a narrow pinned-v3.2.0 adapter to the Wails WebView2 controller (navigation policy, popup handling, origin evaluation) and fails closed at startup if the pinned controller shape is unavailable, so upgrading Wails requires re-validating this adapter. OS file-picker/save-dialog interaction is not automated in the fixture; the fixture verifies file-input assignment and download-attribute surface plus preview/browser isolation. Browser-tab downloads of generated artifacts and file inputs rely on WebView behavior and are not claimed as uniformly native-save-verified across every OS. No release signing/notarization is provided.

## Troubleshooting

> Dependency installation, update, repair and diagnostics are centralized in **Workspace Settings → Databases / Toolchains & LSP**. The desktop shell and CLI share the same Go operation history/logs under `%LOCALAPPDATA%\mawam` / XDG state. Native Windows managed toolchains remain unsupported; builtin connectors work natively and WSL2 or `SANDBOX_URL` is required for managed toolchains. See [dependency-provisioning.md](dependency-provisioning.md).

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
