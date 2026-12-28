# CLI & Environment

One pure-Go `mawam` binary serves the Studio UI, API, OIDC, MCP server, and isolated OS sandbox.

![Single mawam Go binary running across Linux (bwrap/Landlock), Intel macOS (Seatbelt), and Windows (WSL2 or remote sandbox)](assets/diagrams/cli-sandbox-drivers.svg)

## Verify a Downloaded Release Asset

Pin both downloads to the **same published release tag** (e.g. `VERSION=v0.1.0`; do not mix `/latest/` redirects). Verify only the file you downloaded against its single unambiguous entry in `checksums.txt` before `chmod` or execution.

| Platform | `ASSET` | Tool |
| --- | --- | --- |
| Linux AMD64 | `mawam_linux_amd64` | `sha256sum` (POSIX) |
| Intel macOS AMD64 | `mawam_darwin_amd64` | `shasum -a 256` (POSIX) |
| Windows AMD64 | `mawam_windows_amd64.exe` | PowerShell `Get-FileHash` |

### Linux / Intel macOS (POSIX)

```bash
set -eu
VERSION=v0.1.0
ASSET=mawam_linux_amd64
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
chmod +x "$ASSET"
./"$ASSET" doctor
./"$ASSET" start --open
```

### Windows AMD64 (PowerShell)

```powershell
$ErrorActionPreference = "Stop"
$Version = "v0.1.0"
$Asset = "mawam_windows_amd64.exe"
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
& ".\$Asset" version
```

> Comparing against `checksums.txt` from the same release origin detects corruption/truncation, **not independent publisher authentication**.

## Other Install Options

```bash
# Go install
go install github.com/Masih-Awam/Masih-Awam-Workspace/backend/cmd/mawam@latest

# Build from source (Node.js 26 LTS + Go 1.27.5+)
npm --prefix apps ci --workspaces=false && npm --prefix apps run build
node scripts/sync-webui.mjs && go -C backend build -o ../bin/mawam ./cmd/mawam
```

## Commands

| Command | Purpose |
| --- | --- |
| `mawam serve` | Foreground UI, API, OIDC, `/mcp`, sandbox |
| `mawam start [--open]` | Start background daemon |
| `mawam stop` / `restart` | Stop or restart daemon safely |
| `mawam status` | Show PID, health, XDG paths, URL |
| `mawam logs [-f] [--tail N]` | Stream daemon logs |
| `mawam doctor [--json]` | Check sandbox drivers and health |
| `mawam mcp [--task-id ID]` | Local `stdio` MCP server |
| `mawam desktop` | Launch installed native Wails shell |
| `mawam reset-admin-password` | Reset local admin via hidden prompt/file/stdin |

## Key Environment Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `MAWAM_HOME` | XDG dirs | Single root for all state/data/config |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen host and port |
| `ISSUER` | `http://localhost:8787` | Local public origin (`https://` enables `Secure` cookies) |
| `OIDC_ISSUER` | `https://masihawam.com/oidc` | Upstream Nexus OIDC issuer (PKCE S256) |
| `OIDC_CLIENT_ID` | `workspace` | Upstream OIDC client ID |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG DB | Primary store (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `SANDBOX_DRIVER` | `auto` | `auto`, `bwrap`, `landlock`, `seatbelt`, `basic` |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `true` | Fail closed without OS isolation |
| `MAWAM_GO_BIN` | unset | Verified Go compiler path for `gopls` provisioning |

Behind a reverse proxy, keep SSE buffering disabled for `/api/v1/projects/*/events` and `/api/v1/catalog/events` (`X-Accel-Buffering: no`).
