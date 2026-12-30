# Native Windows Sandbox

Masih Awam Workspace runs the same managed development workloads on **Windows AMD64** without requiring WSL2, Docker, or a remote sandbox. The native driver is `windows-restricted` and uses only documented Windows security primitives available to a non-elevated user after a one-time same-account administrator UAC setup.

![Native Windows sandbox architecture](assets/diagrams/windows-native-sandbox.svg)

## Why this mechanism

| Alternative | Result on real developer workloads |
| --- | --- |
| Job Objects alone | Not a security boundary; a job does not restrict filesystem, token, or network access |
| AppContainer / LPAC alone | Strong network containment, but arbitrary Node, Go, Rust, Chromium, and FFmpeg builds need broad filesystem and child-process access that AppContainer does not provide as a drop-in |
| WSL2 / Docker / remote server | Works, but is optional rather than the native supported path required for parity |
| **Native restricted token + ACLs + Job Object + per-account firewall/WFP rules** | Runs real Node/npm, LSP servers, Go/Rust builds, Chromium, and FFmpeg natively; isolates filesystem roots per workload with capability SIDs; contains descendants in a Job Object; separates network roles by dedicated accounts and blocks loopback with WFP |

Outer Workload isolation is enforced by the OS (token/ACL/firewall/job), not by environment variables or path filters in the application. The workload never runs elevated: only the one-time `mawam sandbox-setup` operation requests administrator approval.

## Supported hosts & prerequisites

| Item | Requirement |
| --- | --- |
| OS / architecture | Windows 10 (build 17763 / 1809 or newer) or Windows 11, **AMD64**. ARM64 is intentionally unsupported |
| Sandbox setup | Run the bundled or standalone CLI once from an administrator account and approve the **same-account** UAC consent prompt: see [Running setup on Windows](#running-setup-on-windows); provisions accounts, ACLs, firewall policy, WFP loopback filters, and a verified marker. UAC elevation with different administrator credentials is not supported and fails before changing state |
| Windows Firewall | Service running with active profiles enabled; setup verifies the rules fail-closed |
| PowerShell | Windows PowerShell 5.1 (`powershell.exe`) used only by setup/verification helpers |
| Node.js / TypeScript LSP / video stacks | No host prerequisite; managed from reviewed Windows AMD64 pins into the sandbox state directory |
| Rust SDK + Rust Analyzer | Managed Rust SDK (`rust-sdk`: rustc, cargo, stdlib for `x86_64-pc-windows-msvc`, rust-src, rustfmt, clippy) from reviewed official pins; requires the Visual Studio Build Tools MSVC linker (`link.exe`), detected with actionable setup guidance. Host Rust is only used with explicit `MAWAM_RUST_HOST_OVERRIDE=true` |
| Go SDK + `gopls` | Managed Go SDK (`go-sdk`: go, gofmt, full GOROOT/stdlib) from the reviewed official archive pin; `gopls` builds offline against that managed SDK. Host Go is only used with explicit `MAWAM_GO_BIN` / `MAWAM_GO_HOST_OVERRIDE=true` |
| Desktop package | Microsoft Edge WebView2 Evergreen Runtime (existing requirement) |

WSL2, Docker, and remote `SANDBOX_URL` remain optional alternatives only; they are not required for any managed stack on Windows AMD64.

## Security model

| Control | Enforcement |
| --- | --- |
| **Filesystem read/write roots** | Dedicated local sandbox accounts plus a restricted token. Every workload receives a random per-workload capability SID (`writeCap`) and a shared read capability SID (`readCap`). The shim grants DACL ACEs only to the workload root, temp, scratch/quota, output/socket, toolchain reads, and explicit extra reads. Existing children inherit ACEs via `SetNamedSecurityInfo` propagation; symlinks/reparse points are resolved or rejected during path canonicalization; UNC and alternate-data-stream paths are rejected |
| **Cross-project isolation** | Per-workload capability SIDs mean another workload's restricted token cannot open or modify its project tree even when it uses a different account role. Cross-workload reads/writes are verified by negative tests |
| **Process isolation & cleanup** | Each workload runs under a dedicated logon session and restricted token (`CreateRestrictedToken`) with `DISABLE_MAX_PRIVILEGE` and `LUA_TOKEN`. The process tree is assigned to a Job Object (`KILL_ON_JOB_CLOSE`, job CPU time, job memory, active process limit). Cancellation closes the job handle, terminating descendants; no launch-before-containment race (processes are created suspended, assigned, then resumed) |
| **Network isolation** | Three dedicated accounts separate policies: `offline` (network-denied: no outbound internet or loopback, no inbound non-loopback), `local` (no outbound internet/loopback; loopback listeners allowed for local previews), and `online` (reviewed provisioning egress only, under the strict provisioner path). Windows Firewall rules are scoped to the account SID; persistent WFP `ALE_AUTH_CONNECT_V4/V6` filters block loopback for offline/local accounts (matching account SID + shared read capability SID). Both rule sets are verified during readiness |
| **Credentials** | Sandbox account passwords are random per host, stored with user-scope DPAPI under a restricted-DACL state directory (`credentials.json`), and never exposed to workloads. Workloads use `CreateProcessWithLogonW` to obtain the account token without receiving the password |
| **Resource bounds** | Job Object CPU time, memory, and process limits; storage quota is enforced by the trusted shim supervisor polling the quota directories every 100 ms and terminating the job on exceedance (`storageQuotaEnforcement: "trusted-supervisor"`). Unsupported per-process controls (file-size/open-file limits) are not advertised on Windows |
| **Fail-closed admission** | If setup is missing, the marker/accounts/credentials/firewall policy cannot be verified, or the host is unsupported, `DetectCapabilities` reports `degradedMode=true` (or non-Windows driver), `strictReady=false`, `setupCommand="mawam sandbox-setup"`, and all workload launches fail closed. There is no automatic `basic` fallback; `WORKLOAD_REQUIRE_OS_SANDBOX=false` never weakens Windows-specific denial paths used by product code |
| **Setup boundary** | `mawam sandbox-setup` creates three standard local accounts, a managed local group, hides them from the sign-in screen, creates/replaces the named firewall rules, writes the protected marker/credentials, then re-verifies accounts, password logon, and firewall policy before succeeding. Untrusted workloads are never executed during setup |

### Network roles

| Role | Outbound non-loopback | Outbound loopback | Inbound non-loopback | Use |
| --- | --- | --- | --- | --- |
| `offline` | Blocked | Blocked | Blocked | Builds, tests, LSP probes, browser checks, video renders |
| `local` | Blocked | Blocked | Allowed | Local runtime listeners / previews |
| `online` | Allowed (reviewed provisioning path) | Allowed | Default OS policy | Reviewed dependency downloads only (`npm ci`, `go mod download`) |

Firewall rules are created by `mawam sandbox-setup` with `New-NetFirewallRule` scoped to each role's local user SDDL; `mawam doctor` and readiness verification read back enabled/action/direction/address/user filters and fail closed if anything differs.

Windows Firewall does not filter loopback, so setup also installs persistent Windows Filtering Platform (WFP) filters at `FWPM_LAYER_ALE_AUTH_CONNECT_V4` and `FWPM_LAYER_ALE_AUTH_CONNECT_V6` for the offline and local account roles. Each filter matches the role account SID plus the shared read capability SID and the `FWPM_CONDITION_FLAGS` loopback flag, and blocks with `FWP_ACTION_BLOCK`. The filter security descriptor grants administrators full control and authenticated users read access only, so non-elevated readiness checks verify the filters with `FwpmFilterGetByKey0` instead of trusting the state marker. Setup deletes and replaces the deterministic filter keys under a WFP transaction, and readiness fails closed if any filter is missing, has the wrong layer, sublayer, provider, action, persistent/disabled state, condition field/match/value, or account/capability SID or mask, or contains unexpected conditions or ACEs.

### Windows-specific handling

- **Path aliases:** `canonicalWindowsSandboxPath` rejects UNC/device paths, alternate data streams, and non-local drives; normalizes case, 8.3 short names, junctions, and symlinks with `GetFinalPathNameByHandle`/`GetLongPathName`.
- **ACL inheritance:** inheritable ACEs on writable roots propagate to pre-existing files and newly created descendants; ancestor lookup rights are verified or granted minimally (traverse, list-directory metadata, and read-attributes only, never file contents).
- **Command arguments:** child commands are built with Windows-compatible quoting and a deterministic Unicode environment block; stdin/stdout/stderr are inherited through an explicit handle list for LSP pipes and build output.
- **LSP/file URIs:** Windows drive paths are encoded as RFC 8089 `file:///C:/...` URIs for TypeScript, Go, and Rust language servers.
- **Node tool execution:** Windows uses `node.exe` with package JS entrypoints (no `.cmd` shell shims) for `npm`, `tsc`, `biome`, `vitest`, and `typescript-language-server`; Node zip archives and Rust Analyzer/Chromium zip archives use a bounded `archive/zip` extractor that rejects traversal, symlinks, absolute/drive paths, and oversized payloads.
- **Atomic activation:** Node revision directories are activated with directory junctions (unprivileged); a Windows-aware replace step swaps an existing active junction without requiring Developer Mode or elevation.
- **Disk space:** available bytes are read with `GetDiskFreeSpaceExW` before provisioning.

## Running setup on Windows

The desktop installer does not add `mawam` to `PATH`. Run the installed executable directly or use the Start Menu shortcut it creates:

| Install type | Exact command | Notes |
| --- | --- | --- |
| Desktop package (default per-user install) | PowerShell: `& "$env:LOCALAPPDATA\Programs\Masih Awam Workspace\mawam.exe" sandbox-setup` | Also available from **Start Menu → Masih Awam Workspace → Masih Awam Workspace CLI**, then `mawam.exe sandbox-setup`. For a custom install directory, run `<install dir>\mawam.exe sandbox-setup` |
| Standalone CLI | `.\mawam-cli-windows-amd64.exe sandbox-setup` | From the directory containing the downloaded CLI |

Approve the Windows UAC consent prompt. The Windows account running Workspace must be an administrator so UAC elevates that same account; entering different administrator credentials at the UAC prompt is not supported. Cross-account elevation is rejected before any state or policy change because sandbox credentials are protected with user-scoped DPAPI for the original Windows account. Setup elevates only for provisioning or repair, waits within a bounded timeout for the elevated process and its exit status, re-verifies readiness under the original non-elevated user, prints `Native Windows sandbox provisioned and verified.`, and fails closed if verification fails. After it completes, open **Settings → Toolchains & LSP** and select **Refresh** or **Recheck sandbox**. No app restart is required; reopen the desktop app only if the settings state does not refresh. Setup is idempotent and repairs missing or drifted accounts, firewall rules, and WFP filters. Confirm readiness with the same bundled executable:

```powershell
& "$env:LOCALAPPDATA\Programs\Masih Awam Workspace\mawam.exe" doctor --json
```

The report must contain `"strictReady": true` and `"activeDriver": "windows-restricted"`.

![Real Windows 11 desktop smoke screenshot of the installed Masih Awam Workspace package](assets/issue-100/windows-desktop-smoke.png)

*Real Windows 11 desktop smoke screenshot of the installed package: native window, bundled Studio SPA, and system-browser sign-in handoff captured after the installed bundled `mawam.exe sandbox-setup` and `doctor --json` readiness check passed.*

## Verification

Run on a real Windows AMD64 machine where the release binary is built natively:

```powershell
# One-time setup from an administrator account (approve same-account UAC)
.\mawam-cli-windows-amd64.exe sandbox-setup

# Readiness, capabilities, and setup guidance
.\mawam-cli-windows-amd64.exe doctor --json
```

Repository checks (from `backend/`):

```powershell
# Windows sandbox unit tests (paths, junction, ACL propagation/cleanup, env block, DPAPI, LSP URI)
go test -count=1 -v .\internal\sandboxd -run 'TestWindows|TestLSPFileURIWindowsDrivePath'

# Real OS isolation, network denial, process-tree cleanup, cross-workload denial, quota
$env:MAWAM_WINDOWS_SANDBOX_TEST_FIXTURE = "1"
$env:SANDBOX_STATE_DIR = "$env:LOCALAPPDATA\mawam\state\sandbox"
go test -count=1 -v -timeout 10m .\internal\sandboxd -run '^TestWindowsSandbox(RealIsolation|NetworkDenial|ProcessTreeCleanup|CrossWorkloadFilesystemIsolation|StorageQuota)$'

# Real provisioning and health probes for all managed stacks (SDKs before dependent LSPs)
$env:MAWAM_REAL_SMOKE = "1"
$env:MAWAM_SMOKE_EXPECT_OS = "windows"
foreach ($stack in "nodejs","ts-lsp","go-sdk","go-lsp","rust-sdk","rust-lsp","video") {
  $env:MAWAM_SMOKE_STATE = "$env:RUNNER_TEMP\mawam-provision-smoke"
  $env:MAWAM_SMOKE_STACK = $stack
  go test -count=1 -v -timeout 25m .\internal\sandboxd -run '^TestRealProvisionSmoke$'
}
```

The release workflow runs these checks on the native Windows AMD64 job and requires `doctor --json` to report `strictReady=true` after `sandbox-setup` (not a degraded/unsupported status). It also verifies the installed desktop package's bundled `mawam.exe sandbox-setup` (invoked by absolute path with `mawam` absent from `PATH`) and bundled `doctor --json` before launching the installed desktop application, and uploads the real Windows desktop screenshot artifact.

## Limitations

- ARM64 Windows is not supported.
- Windows has no Linux Landlock/syscall-level filesystem mediation; isolation depends on the token/ACL/firewall/job boundary and setup integrity. Removing administrator-controlled firewall rules or tampering with the protected sandbox state requires the logged-in user's account (trusted owner), not the sandbox account.
- Storage quota is enforced by a 100 ms trusted-supervisor poll, so a short overshoot is possible before termination; `storageQuotaEnforcement` is reported truthfully as `trusted-supervisor`.
- Windows 10 build 17763 is the minimum (required for modern Job Objects and WFP ALE layers); older builds fail closed with build guidance.
- WFP loopback filters are persistent until removed by a later `mawam sandbox-setup` run or an administrator; they are scoped to the sandbox account and shared read capability SIDs and do not alter loopback behavior for normal user accounts.
- The sandbox accounts are hidden from the sign-in screen and hold random DPAPI-protected passwords; they are not intended for interactive use.
