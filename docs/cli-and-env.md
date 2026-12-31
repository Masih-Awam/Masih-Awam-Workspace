# CLI & Environment

One pure-Go `mawam` binary serves the Studio UI, API, OIDC, MCP server, and isolated OS sandbox.

![Single mawam Go binary running across Linux (bwrap/Landlock), Intel macOS (Seatbelt), and Windows (native restricted sandbox)](assets/diagrams/cli-sandbox-drivers.svg)

## Verify a Downloaded Release Asset

Pick the release tag you want from [Releases](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases). The example below pins the published `v0.1.2` tag; replace `VERSION` with your selected tag. Pin both downloads to the **same** tag (do not mix `/latest/` redirects). Set `ASSET` to the single asset you downloaded: a CLI executable, installer, AppImage, or DMG. The recipe only verifies the file and fails closed on a missing, duplicate, malformed, or mismatched entry; it never executes installers, AppImages, DMGs, or binaries.

| Platform | Example `ASSET` | Tool |
| --- | --- | --- |
| Linux AMD64 | `mawam-cli-linux-amd64` or `mawam-desktop-linux-amd64.AppImage` | `sha256sum` (POSIX) |
| Intel macOS AMD64 | `mawam-cli-macos-amd64` or `mawam-desktop-macos-amd64.dmg` | `shasum -a 256` (POSIX) |
| Windows AMD64 | `mawam-cli-windows-amd64.exe` or `mawam-desktop-windows-amd64-setup.exe` | PowerShell `Get-FileHash` |

### Linux / Intel macOS (POSIX, verification only)

```bash
set -eu
VERSION=v0.1.2   # Example published tag; use the tag you selected from Releases.
ASSET=mawam-cli-linux-amd64
BASE="https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/$VERSION"
curl -fL -o "$ASSET" "$BASE/$ASSET"
curl -fL -o checksums.txt "$BASE/checksums.txt"

verify_asset() {
  asset="$1"
  expected="$(awk -v f="$asset" '{ n=$2; sub(/^\*/, "", n); sub(/\r$/, "", n); if (n == f) print tolower($1) }' checksums.txt)"
  [ "$(printf '%s\n' "$expected" | grep -c . || true)" -eq 1 ] || {
    echo "checksums.txt must contain exactly one entry for $asset" >&2
    return 1
  }
  printf '%s\n' "$expected" | grep -Eq '^[0-9a-f]{64}$' || {
    echo "invalid sha256 entry for $asset" >&2
    return 1
  }
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$asset" | awk '{print $1}')"
  else
    actual="$(shasum -a 256 "$asset" | awk '{print $1}')"
  fi
  [ "$actual" = "$expected" ] || {
    echo "sha256 mismatch for $asset" >&2
    return 1
  }
}

verify_asset "$ASSET"
echo "Verified $ASSET"
```

### Windows AMD64 (PowerShell, verification only)

```powershell
$ErrorActionPreference = "Stop"
$Version = "v0.1.2"   # Example published tag; use the tag you selected from Releases.
$Asset = "mawam-cli-windows-amd64.exe"
$Base = "https://github.com/Masih-Awam/Masih-Awam-Workspace/releases/download/$Version"
Invoke-WebRequest -Uri "$Base/$Asset" -OutFile $Asset
Invoke-WebRequest -Uri "$Base/checksums.txt" -OutFile checksums.txt
$entries = @(Get-Content checksums.txt | ForEach-Object {
  $parts = $_ -split "\s+", 2
  if ($parts.Count -eq 2 -and (($parts[1] -replace '^\*', '').Trim()) -eq $Asset) { $parts[0].ToLowerInvariant() }
})
if ($entries.Count -ne 1 -or $entries[0] -notmatch '^[0-9a-f]{64}$') {
  throw "checksums.txt must contain exactly one valid sha256 entry for $Asset"
}
$actual = (Get-FileHash -Algorithm SHA256 -Path $Asset).Hash.ToLowerInvariant()
if ($actual -ne $entries[0]) { throw "sha256 mismatch for $Asset" }
Write-Host "Verified $Asset"
```

> Comparing against `checksums.txt` from the same release origin detects corruption/truncation, **not independent publisher authentication**. For an independent trust boundary, use the staged npm wrapper's bundled digests or another trusted channel you already control.

### Run the Verified Asset

- **Standalone CLI executable** (Linux example; use `mawam-cli-macos-amd64` on Intel macOS):

  ```bash
  chmod +x mawam-cli-linux-amd64
  ./mawam-cli-linux-amd64 doctor
  ./mawam-cli-linux-amd64 start --open
  ```

  On Windows: `.\mawam-cli-windows-amd64.exe doctor` then `.\mawam-cli-windows-amd64.exe start --open`. For managed builds, previews, LSP, and video on native Windows AMD64, run the one-time elevated setup first: `.\mawam-cli-windows-amd64.exe sandbox-setup` (approve the UAC prompt). Desktop installs use the bundled CLI at `%LOCALAPPDATA%\Programs\Masih Awam Workspace\mawam.exe sandbox-setup` (no `PATH` entry is added) from an administrator account with same-account UAC consent; cross-account administrator credentials are not supported. See [Running setup on Windows](windows-native-sandbox.md#running-setup-on-windows).

- **Windows desktop installer:** run `mawam-desktop-windows-amd64-setup.exe`; keep WebView2 Evergreen available. It installs the app and bundled CLI; see [Desktop](desktop.md).
- **Linux desktop AppImage:** `chmod +x mawam-desktop-linux-amd64.AppImage && ./mawam-desktop-linux-amd64.AppImage`. If FUSE is unavailable, use `APPIMAGE_EXTRACT_AND_RUN=1 ./mawam-desktop-linux-amd64.AppImage` or `--appimage-extract`.
- **Intel macOS desktop DMG:** open `mawam-desktop-macos-amd64.dmg`, drag **Masih Awam Workspace.app** to Applications, then right-click → Open the first time.

Never run `doctor` or other CLI flags against an installer, AppImage, or DMG. Desktop prerequisites (Windows WebView2, Linux GTK3/WebKitGTK 4.1 + FUSE fallback, Intel macOS 12+, no ARM) are in [Desktop](desktop.md).

## Other Install Options

Production binaries embed generated SPA assets, so `go install ...@latest` alone is **not** a supported production install path (module downloads do not build or sync `apps/dist` into the embedded web UI). Use a verified release asset above, or build from source:

```bash
# Build from source (Node.js 26.15.1 + Go 1.27.5; builds SPA and syncs embedded assets)
npm --prefix apps ci --workspaces=false
npm run build
# or step by step:
# npm --prefix apps run build
# node scripts/sync-webui.mjs && go -C backend build -o ../bin/mawam ./cmd/mawam
```

The staged `@masih-awam/workspace` npm wrapper verifies downloaded AMD64 binaries against its bundled `cli/release-checksums.json` digests; repository copies ship empty and placeholder digests are rejected. npm publication is manual and owner-authorized only.

## Commands

| Command | Purpose |
| --- | --- |
| `mawam serve` | Foreground UI, API, OIDC, `/mcp`, sandbox |
| `mawam start [--open]` | Start background daemon |
| `mawam stop` / `restart` | Stop or restart daemon safely |
| `mawam status` | Show PID, health, XDG paths, URL |
| `mawam logs [-f] [--tail N]` | Stream daemon logs |
| `mawam doctor [--json]` | Check sandbox drivers and health |
| `mawam sandbox-setup` | One-time Windows native sandbox provisioning/repair (same-account administrator UAC; cross-account credentials unsupported) |
| `mawam version` | Print version and source commit |
| `mawam mcp [--projects-dir DIR] [--task-id ID]` | Local `stdio` MCP server |
| `mawam desktop [serve flags]` | Launch installed native Wails shell |
| `mawam reset-admin-password` | Reset local admin via hidden prompt/file/stdin |
| `mawam adopt-unowned-projects (--owner-email EMAIL \| --owner-id ID) (--id ID... \| --all) [--projects-dir DIR]` | Offline explicit assignment of legacy ownerless projects to a verified existing user; requires Workspace stopped (profile lifecycle lock excludes serving/other adoption processes); unknown/invalid IDs fail before mutation, already-owned projects are never reassigned |
| `mawam adopt-legacy-sqlite --project ID --database REL [--force] [--operator ID] [--reason TEXT]` | Offline explicit adoption of an absent/ambiguous legacy flat SQLite file (or explicit `--force` reassignment); requires Workspace stopped via lifecycle lock, verifies existing project and regular legacy main/sidecars/no existing scoped conflict, records authenticated frozen inventory entry without changing the saved connection or database bytes |

## Key Environment Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `MAWAM_HOME` | XDG dirs | Single root for all state/data/config |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen host and port |
| `ISSUER` | `http://localhost:8787` | Workspace public origin (`https://` required outside loopback; enables `Secure` cookies) |
| `SESSION_SECRET` | ephemeral | Optional 32-byte hex/base64 key for sealing local session cookies; malformed values fail startup (ephemeral in dev/test only; set in production) |
| `OIDC_CLIENTS_FILE` | unset | Optional JSON file of downstream clients for Workspace's own OIDC provider (not upstream Nexus device pairing) |
| `TRUSTED_PROXIES` | unset | Comma-separated proxy IPs/CIDRs whose `X-Forwarded-*` headers are honored for origin/client IP; ignored from untrusted peers |
| `INSTANCE_ADMINS` | `ADMIN_EMAIL` | Comma-separated user IDs/emails allowed to mutate instance-global connectors and managed toolchains |
| `WEB_DIR` | unset (embedded SPA) | Override built SPA directory on disk |
| `MAWAM_DESKTOP_BIN` | unset (sibling/PATH) | Explicit path to installed `mawam-desktop` |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD_FILE` | `admin@masihawam.com` / unset | Optional initial local admin seed (browser sign-in remains Nexus device pairing) |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG DB | Primary store (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `SANDBOX_DRIVER` | `auto` | `auto`, `bwrap`, `landlock`, `seatbelt`, `basic` |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `true` | Fail closed without OS isolation |
| `MAWAM_GO_BIN` / `MAWAM_GO_BIN_SHA256` | unset | Explicit host Go compiler opt-in for `gopls` when the managed Go SDK (`go-sdk`) is not installed; verified against SHA-256 when provided |
| `MAWAM_GO_HOST_OVERRIDE` | unset | Set `true` to permit host Go discovery (`PATH`/standard GOROOT roots) for `gopls` when managed `go-sdk` is absent; never used as a silent fallback |
| `MAWAM_RUST_HOST_OVERRIDE` | unset | Set `true` to permit verified host Rust (`rustc`/`cargo` + `rust-src`) for `rust-lsp` when managed `rust-sdk` is absent; never used as a silent fallback |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | unset / XDG `project-dbs` | Allowed project DB hosts and SQLite root; project-scoped files live under `<PROJECT_DB_DIR>/.mawam-projects/<projectID>/`. Preflight never moves data; execution migrates a legacy flat file only when the startup-frozen immutable pre-upgrade ownership inventory has exactly one owner equal to the project, using hashed journal/crash recovery and fail-closed checks for absent/ambiguous/corrupt/conflicting ownership. Ordinary connection create/edit/delete cannot alter ownership; absent/ambiguous files require offline `mawam adopt-legacy-sqlite`. SQL file-access operations are denied both by the engine-level SQLite authorizer installed in the shared standalone/packaged `RunConnector` path and by the lexical filter; Linux additionally applies Landlock confinement to the project DB directory (engine authorizer remains active where kernel confinement is unavailable) |
| `PROJECTS_DIR` | XDG `workspace-projects` | Canonical project models, source revisions, assets, published generations and `.execbroker/` receipts (including `verify/receipt.key`) |
| `MAWAM_TASK_ID` | unset | Governance task ID for `mawam mcp` `stdio` mutations |

See [Production Deployment & Recovery](production-guide.md) for the single-instance topology, proxy/TLS assumptions, backup/restore and upgrade procedure, and [Security Policy](../SECURITY.md) for reporting.

Full pre-redesign environment tables, XDG paths, and sandbox-driver reference details are preserved at the pinned commit linked from [Historical Evidence Archive](agent-references/historical-evidence-archive.md).

Behind a reverse proxy, keep SSE buffering disabled for `/api/v1/projects/*/events` and `/api/v1/catalog/events` (`X-Accel-Buffering: no`, `Cache-Control: no-cache, no-transform`; set `ISSUER` to the public HTTPS origin so OIDC metadata and `Secure` cookies match).

## Sign-In Pairing (Nexus Device Authorization)

Workspace uses one built-in Nexus device pairing flow for desktop, localhost, and custom HTTPS domains. The upstream issuer `https://masihawam.com/oidc` and public client ID `workspace` are fixed; there is no client secret, no callback route, and no per-customer redirect registration.

1. Open Workspace over `http://localhost` / `http://127.0.0.1` or HTTPS (`ISSUER=https://workspace.example.com` behind your TLS reverse proxy). Non-loopback plain HTTP fails closed with an HTTPS guidance error.
2. Ensure the server can make outbound HTTPS requests to `https://masihawam.com` (discovery, device authorization, token, userinfo, JWKS, revocation). No inbound Nexus callback is needed.
3. Click **Sign in with Nexus**, confirm the displayed code on the official Masih Awam page opened in your browser/system browser, then return to Workspace. Pairing state and the bounded positive live-session registry are ephemeral in memory: restarting Workspace invalidates sealed sessions and pending pairings and requires re-pairing, while users, projects, and GitHub credentials remain stored. Pending transactions are cancelled on logout or shutdown. The stable browser credential cookie is refreshed to cover the full 8-hour session lifetime; logout revokes that browser's positive live-session records server-side.
4. Pair only a Workspace instance you trust (not merely because a page requested it), and match the displayed code at the official Masih Awam page. Local logout clears the Workspace session and pending pairings without calling a Nexus end-session redirect.

**Migration:** `OIDC_ISSUER`, `NEXUS_OIDC_ISSUER`, `OIDC_CLIENT_ID`, `NEXUS_OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `NEXUS_OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URI`, `NEXUS_OIDC_REDIRECT_URI`, `OIDC_AUTH_MODE`, and `NEXUS_OIDC_AUTH_MODE` are retired and ignored with a startup warning (names only, never values). Custom upstream IdPs/clients and callback overrides are no longer supported for Workspace login. Existing legacy/ambiguous sealed sessions require one-time re-pairing; users, projects, and local credentials are preserved.
