# GitHub Integration (Per-User OAuth & Source Control)

First-party GitHub source control integration for both **Low-Code** and **High-Code** Workspace projects using the built-in public-client **GitHub App Device Flow (RFC 8628)** by default, with optional explicit centralized broker (`GITHUB_CONNECTOR_BROKER_URL`) or direct GitHub App OAuth (PKCE S256) modes and expiring user access tokens.

## Architecture & Flow

```mermaid
flowchart TD
    U["Workspace User"] --> S["Settings -> GitHub -> Connect GitHub"]
    S -->|"Default"| DF["Built-in Public GitHub App Device Flow (RFC 8628)"]
    S -.->|"Optional (GITHUB_CONNECTOR_BROKER_URL / Direct App)"| B["Explicit OAuth Broker or Direct GitHub App OAuth (PKCE S256)"]
    DF --> C["AES-256-GCM Encrypted Per-User Connection (SQLite)"]
    B -->|"One-time code / PKCE callback"| C
    W["New Project / Import / Studio / IDE"] --> G["Shared GitHub Sync Service"]
    A["Scoped MCP Agent"] -->|"Single-use GitHubGrant"| G
    C --> G
    G --> L["Low-Code Bundle Adapter (mawam-workspace.json v1)"]
    G --> H["High-Code Canonical Source Adapter"]
    G --> P["Native Go GitHub REST/GraphQL Client"]
    P --> R["GitHub.com (createCommitOnBranch + expectedHeadOid)"]
    L --> V["Existing Verified Publication (unchanged)"]
    H --> V
```

## Zero-Config Onboarding & Product Provisioning

End users and routine Workspace deployment operators do **not** create GitHub Apps, copy client IDs/secrets, generate PATs, or configure SSH keys.

- **Default Device Flow Mode**: When `GITHUB_APP_CLIENT_ID`, `GITHUB_APP_CLIENT_SECRET`, and `GITHUB_CONNECTOR_BROKER_URL` are unset (unless `GITHUB_APP_DISABLE_DEFAULT=1`), Workspace uses the built-in public-client GitHub App Device Flow (RFC 8628, `DefaultGitHubAppClientID` / `DefaultGitHubAppSlug`) with no client secret or central broker required.
- **Explicit Broker Mode**: Centralized OAuth broker mode is enabled only when `GITHUB_CONNECTOR_BROKER_URL` is explicitly set (and direct App credentials are not configured); it is **not** automatically derived from `NEXUS_URL` or `OIDC_ISSUER`.
- **App Permissions**: Repository, pull-request, and issue operations require the corresponding permissions on the active GitHub App and user installation.
- **Independent Core Workspace**: When GitHub connectivity is disabled (`GITHUB_APP_DISABLE_DEFAULT=1` without broker or direct credentials) or unreachable, Workspace honestly reports `unavailable` while local editing, preview, and local MCP remain fully functional.
- **Optional Direct Override**: Dedicated isolated deployments may still supply `GITHUB_APP_CLIENT_ID`, `GITHUB_APP_CLIENT_SECRET` (or `GITHUB_APP_CLIENT_SECRET_FILE`), `GITHUB_APP_SLUG`, and `GITHUB_APP_CALLBACK_URL`.

## User Flow

1. **Connect**: Open `Settings -> GitHub -> Connect GitHub`, authorize on GitHub, and select repository access.
2. **Import or Link**:
   - **New Project**: Click `Import from GitHub` on `/projects`, choose installation, repository, branch, and authoring mode (`High-Code` or `Low-Code`).
   - **Existing Project**: Open the `GitHub` source control button in the Studio or IDE top bar to link an existing repository or create a new repository (private by default; public visibility requires explicit confirmation).
3. **Sync**: View file-level diffs, enter a commit message, `Commit & Push` (using GraphQL `createCommitOnBranch` + `expectedHeadOid`), `Pull` (blocked if editor buffers are dirty or histories diverged), switch/create branches, or open a Pull Request.

## Low-Code Portable Bundle Contract (`mawam-workspace.json` v1)

Low-Code repositories use a versioned bundle format:

| File | Purpose |
| --- | --- |
| `mawam-workspace.json` | Manifest (`schemaVersion: 1`, `format: "masih-awam-lowcode-bundle"`, metadata & digests) |
| `model.yaml` | Semantic Studio IR without canvas coordinates or `ownerId` |
| `layout.json` | Visual canvas coordinates and diagram routing |
| `assets/<storageKey>` | Referenced project assets |

Arbitrary source repositories without a valid `mawam-workspace.json`, `model.yaml`, and `layout.json` are rejected for Low-Code import and must be imported as **High-Code**.

## Policy Boundaries, Limits & Exclusions

- **Publish Verified Boundary**: GitHub push/PR is development source control only. It never produces a trusted verification receipt, bypasses `m6-failclosed-v2`, or triggers automatic deployment.
- **Bounds**: Max `2,000` files, `1 MiB` per file, `50 MiB` total snapshot, `16 MiB` API response. Truncated trees, symlinks (`120000`), submodules/gitlinks (`160000`), executable mode (`100755`), and Git LFS pointers are rejected fail-closed on import/pull.
- **Fail-Closed Scope Limits**:
  - **Low-Code Asset-Bearing Pull**: Importing an asset-bearing Low-Code bundle into a new project is atomic; pulling an asset-bearing bundle into an existing project is blocked fail-closed until atomic asset revision markers are supported.
  - **Derived Generated Code Payload (`IncludeGenerated`)**: Disabled fail-closed until exact revision-pinned provenance is supported.
- **Exclusions**: `.git`, `.mawam`, `node_modules`, `target`, `.revisions`, `.revision.json`, `.checkpoints`, `.handoff.json`, `.reports`, `dist`, `build`, `.cache`, `__pycache__`, `.env`, `.env.*` (except `.env.example`), `*.db`, `*.sqlite*`, `*.pem`, `*.key`, and `.github/workflows/*` are excluded by default and never deleted from remote repositories.
- **No Raw Token Exposure**: OAuth access/refresh tokens are encrypted at rest with AES-256-GCM and never returned to UI, logs, exports, sandbox, or MCP agents.

## Scoped MCP Operations

- **Read tools** (`github_status`, `github_list_repositories`, `github_list_branches`, `github_list_issues`, `github_get_issue` with bounded `commentsOrder: "latest"`/`"oldest"` pagination, `github_list_pull_requests`, `github_get_pull_request`, `github_check_status`, `github_history`, `github_commit_detail`, `github_file_diff`, `github_commit_file_diff`, `github_refresh`): project-scoped via `AuthorizeProject`; issue/PR payloads are always tagged `untrustedData: true`.
- **Write tools** (`github_link_repository`, `github_import_repository`, `github_ensure_dev_branch`, `github_create_branch`, `github_switch_branch`, `github_stage`, `github_unstage`, `github_commit`, `github_push`, `github_commit_push`, `github_pull`, `github_create_pull_request`, `github_review_pull_request`, `github_create_issue`, `github_update_issue`, `github_close_issue`, `github_reopen_issue`, `github_comment_issue`, `github_edit_issue_comment`, `github_delete_branch`, `github_revert_commit`): require a single-use `GitHubGrant` bound to `actorId`, `credentialId`, `projectId`, `connectionUserId`, `repoId`, `branch`, `operation`, and (as applicable) `baseBranch`, `expectedLocalRevision`, `expectedRemoteHead`, or `issueNumber`. MCP exposes **34 GitHub tools** in total when the GitHub service is configured (13 read-only + 21 write/mutation); all require authenticated agent identity.
- **Per-User Dev Branch (`dev/<username>`)**: `github_ensure_dev_branch` derives `<username>` strictly from the authenticated linked GitHub login (never `dev:<username>` or display names), reuses existing `dev/<username>` or creates it from the authorized base, and reports Low-Code asset-bearing pull limitations (`github_non_atomic_assets_pull`) truthfully.

## Recovery, Conflict & Verification Boundaries

| Situation | Behavior |
| --- | --- |
| Partial repository creation failure | Repository exists on GitHub; Workspace returns created metadata to link without duplicate creation |
| Protected branch push rejection | Preserves local/remote state and prompts creating a new branch + Pull Request |
| Interrupted branch switch / revert / uncertain remote outcome | Reports `syncState: "recovery_required"`; writes fail closed; owner explicitly reconciles via `POST /api/v1/projects/:project/github/recovery/reconcile` with `confirm: true` (and `confirmResolution: confirm_remote_not_applied`/`confirm_remote_applied` + pinned `expectedRemoteHead` when remote outcome is uncertain). Never delete `.github-sync-journals/` manually or discard local drafts blindly |
| GitHub remote vs canonical truth | Canonical Workspace storage is the authority for Studio/IDE; GitHub push/pull/checkpoint are explicit mutations with OCC/revision checks, never background sync or trusted verification (`m6-failclosed-v2` receipt not bypassed) |
| Live provider verification | Real GitHub.com authentication/smoke requires an authorized GitHub App installation (default Device Flow, explicit broker, or direct App credentials) and dedicated disposable repositories; routine tests use an in-process `httptest` GitHub API mock |
