# CI & Releases

All checks and AMD64 native releases live in one **manual-only** workflow ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml), `workflow_dispatch`). Pushes, PRs, merges, and tags never trigger it.

![Manual CI and release pipeline from dev through review, protected main merge, owner dispatch, six AMD64 asset verification, SBOM and provenance attestation before publication, and fail-closed no-tag/no-public-release branches](assets/diagrams/ci-release-pipeline.svg)

## Owner Dispatch Commands

Agents never dispatch or rerun CI without explicit owner authorization for that specific run.

```bash
# Optional validation-only check on dev (never publishes)
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref dev

# Release from main (publishes only when every check and asset passes)
gh workflow run ci.yml --repo Masih-Awam/Masih-Awam-Workspace --ref main
```

## Release Assets

Pick the tag you want from [Releases](https://github.com/Masih-Awam/Masih-Awam-Workspace/releases); the live landing page reflects current availability. Older tags may contain fewer assets. New releases require all six assets and `checksums.txt`; any failed gate prevents publication.

| Platform | Standalone CLI (headless/terminal) | Desktop App (GUI + bundled CLI) |
| --- | --- | --- |
| **Windows AMD64** | `mawam-cli-windows-amd64.exe` | `mawam-desktop-windows-amd64-setup.exe` |
| **Linux AMD64** | `mawam-cli-linux-amd64` | `mawam-desktop-linux-amd64.AppImage` |
| **Intel macOS AMD64** | `mawam-cli-macos-amd64` | `mawam-desktop-macos-amd64.dmg` |

ARM64 / Apple Silicon builds and code signing are out of scope. Verify the exact asset available on your chosen tag with the [canonical verification-only recipe](cli-and-env.md#verify-a-downloaded-release-asset) before running or installing it.

## Pre-Publication Provenance & SBOM

Before the draft becomes public, the publish job generates and checks:

1. **CycloneDX 1.6 SBOM** (`scripts/release/sbom.mjs`) from required, committed dependency manifests: `apps/package-lock.json`, `web/package-lock.json`, managed `ts-lsp`/`video` lockfiles, and the Go module files for the server/CLI, desktop shell, and managed `gopls`. The SBOM is a manifest inventory with manifest/scope properties, not a vulnerability-free claim. It is retained as the workflow artifact `release-sbom` (never an extra release asset).
2. **Publication checksum subject** (`scripts/release/checksums.mjs`) over the exact six local assets. `publish.mjs` refuses to continue if this prepared subject differs from the bytes it will upload.
3. **Build provenance attestations** (`actions/attest-build-provenance`, pinned SHA) for the six assets plus `checksums.txt` and `sbom.cdx.json`.
4. **Prepublication attestation verification:** before any public PATCH, the workflow verifies every attestation with `gh attestation verify --signer-workflow github.com/<owner>/<repo>/.github/workflows/ci.yml --source-digest $GITHUB_SHA --source-ref $GITHUB_REF --predicate-type https://slsa.dev/provenance/v1 --deny-self-hosted-runners` and runs `scripts/release/verify-attestations.mjs`, which checks exact local SHA-256 subject digests, checksum-manifest matches, certificate source repository/owner/ref/digest/ signer workflow identity, and SLSA workflow predicate fields. Failure stops before publication (no draft/public release); reruns re-verify from scratch.
5. **Draft upload and verification** of the six assets and `checksums.txt`, digest re-download checks, fresh-main/tag checks, then public `PATCH`.
6. **Immutable release preflight:** the workflow-scoped `GITHUB_TOKEN` cannot query GitHub's immutable-releases policy endpoint. `publish.mjs` requires `MAWAM_IMMUTABLE_RELEASES_TOKEN` and calls `GET /repos/{owner}/{repo}/immutable-releases`; missing token, 401/403 permission errors, 404 (disabled/unreadable), or `enabled != true` abort before any draft or public release.

Verify provenance after an authorized release: `gh attestation verify <asset> --repo Masih-Awam/Masih-Awam-Workspace`. The SBOM artifact can be downloaded from the same workflow run.

## Owner Settings Prerequisites (Not Changed by Contributors)

The current repository settings were verified **not** ready for immutable publication; the workflow fails closed until the owner performs these actions:

1. Enable GitHub **Immutable Releases** for this repository in repository settings.
2. Configure a repository Actions secret `MAWAM_IMMUTABLE_RELEASES_TOKEN` containing a **fine-grained, expiring read-only token scoped to this repository with only Administration: read** (no contents write or other repositories). Use the shortest practical expiration and rotate/remove it when unused. Do not elevate the workflow `GITHUB_TOKEN` or use a broad classic token.
3. For confidential vulnerability reports, separately enable GitHub private vulnerability reporting or designate an approved private route; see [SECURITY.md](../SECURITY.md).

Contributors do not modify repository settings, releases, or these secrets.

## Failure & Retry Reference

| Outcome | State | Action |
| --- | --- | --- |
| Check, SBOM, checksum, attestation, or prepublication attestation verification fails | No public release; no tag | Fix root cause, review, rerun all verification from scratch |
| Upload or pre-`PATCH` drift | Draft only | Re-run safely replaces draft |
| Same-run rerun | Pinned run marker | Verifies existing release, assets, checksum manifest, tag SHA and latest |
| Published release | Immutable policy required | Never overwrite tag; publisher fails closed unless immutable policy and `release.immutable=true` are verified; next run bumps patch |

Detailed action pins, SBOM scope, remaining mutable inputs, ruleset IDs (`29077342`, `29078727`), artifact retry internals, and installer trust boundary live in [`docs/agent-references/contribution-and-release-policy.md`](agent-references/contribution-and-release-policy.md).
