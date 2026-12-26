# GitHub Integration (Per-User OAuth & Source Control)

First-party GitHub source control integration for both **Low-Code** and **High-Code** Workspace projects using a single operator-provisioned **GitHub App** with **per-user OAuth (PKCE S256)** and expiring user access tokens.

## Architecture & Flow

```mermaid
flowchart TD
    U["Workspace User"] --> S["Settings -> GitHub -> Connect GitHub"]
    S --> O["GitHub App OAuth (PKCE S256 + single-use state)"]
    O --> C["AES-256-GCM Encrypted Per-User Connection (SQLite)"]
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

## Operator Setup (GitHub App Provisioning)

Users never enter PATs, SSH keys, client IDs, or secrets. The Workspace operator registers one GitHub App once:

1. Create a GitHub App on GitHub.com (`Settings -> Developer settings -> GitHub Apps -> New GitHub App`).
2. Set **Homepage URL** to your Workspace origin (e.g. `https://arch.swordfish-terrapin.ts.net` or `http://localhost:8787`).
3. Set **Callback URL** to `<ISSUER>/api/v1/github/callback` (e.g. `https://arch.swordfish-terrapin.ts.net/api/v1/github/callback` for QA or `http://localhost:8787/api/v1/github/callback` for local dev).
4. Enable **Expire user authorization tokens** (8-hour user access token + 6-month refresh token) and **Request user authorization (OAuth) during installation**.
5. Generate a **Client secret** and configure server environment variables (never in browser bundles, issues, or public source).
6. For dedicated live-provider verification:
   - Use two distinct GitHub test accounts and a dedicated disposable test repository (never production/customer repos).
   - Verify: Connect -> Discover -> Create Private Repo -> Bootstrap/Push -> Pull -> Branch -> PR -> Disconnect/Reconnect.
4. Configure minimal Repository Permissions:

| Permission | Access | Purpose |
| --- | --- | --- |
| **Metadata** | Read-only | List installations and accessible repositories |
| **Contents** | Read & write | Fetch snapshots, bootstrap empty repos, commit & push |
| **Pull requests** | Read & write | Open pull requests from Workspace branches |
| **Repository creation** | Write | Create personal/organization repositories (private by default) |

5. Configure server environment variables (never in browser bundles or public source):

| Variable | Required | Description |
| --- | --- | --- |
| `GITHUB_APP_CLIENT_ID` | Yes | GitHub App OAuth Client ID |
| `GITHUB_APP_CLIENT_SECRET` or `GITHUB_APP_CLIENT_SECRET_FILE` | Yes | GitHub App Client Secret |
| `GITHUB_APP_SLUG` | Recommended | App slug for "Manage Repositories" installation link |
| `GITHUB_APP_CALLBACK_URL` | Optional | Defaults to `<ISSUER>/api/v1/github/callback` |

When unconfigured, Workspace displays a truthful unavailable state in Settings, Import, and Source Control.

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

- **Read tools** (`github_status`, `github_list_repositories`, `github_list_branches`): project-scoped via `AuthorizeProject`.
- **Write tools** (`github_link_repository`, `github_create_branch`, `github_commit_push`, `github_pull`, `github_create_pull_request`): require a single-use `GitHubGrant` bound to `actorId`, `credentialId`, `projectId`, `connectionUserId`, `repoId`, `branch`, `operation`, `expectedLocalRevision`, and `expectedRemoteHead`.

## Recovery & Blocked Live Verification

- **Partial repo creation failure**: If repository creation succeeds on GitHub but linking fails, Workspace returns the created repository metadata so you can link without duplicate creation.
- **Protected branch push rejection**: Workspace preserves local and remote state and prompts creating a new branch and opening a Pull Request.
- **Live provider verification**: Real GitHub.com OAuth and repository smoke tests require an operator-provisioned GitHub App (`GITHUB_APP_CLIENT_ID` / `GITHUB_APP_CLIENT_SECRET`) and dedicated test repository.
