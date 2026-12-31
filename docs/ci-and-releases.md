# CI & Releases

All checks and AMD64 native releases live in one **manual-only** workflow ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml), `workflow_dispatch`). Pushes, PRs, merges, and tags never trigger it.

![Manual CI and release pipeline from dev through review, protected main merge, owner dispatch, six AMD64 asset verification, and release, with fail-closed no-tag branch](assets/diagrams/ci-release-pipeline.svg)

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

## Failure & Retry Reference

| Outcome | State | Action |
| --- | --- | --- |
| Check or build fails | No tag, no draft | Fix root cause, review, retry |
| Upload or pre-`PATCH` drift | Draft only | Re-run safely replaces draft |
| Same-run rerun | Pinned run marker | Verifies existing release, assets, checksum manifest, tag SHA and latest |
| Published release | Immutable policy required | Never overwrite tag; publisher fails closed unless repository Immutable Releases is enabled; next run bumps patch |

Release publication also generates a CycloneDX 1.6 SBOM (`scripts/release/sbom.mjs`) and build provenance attestations (`actions/attest-build-provenance`, pinned SHA) for the six assets, checksums subject, and SBOM (`gh attestation verify <asset> --repo Masih-Awam/Masih-Awam-Workspace`).

Detailed job matrix, ruleset IDs (`29077342`, `29078727`), artifact retry internals, and installer trust boundary live in [`docs/agent-references/contribution-and-release-policy.md`](agent-references/contribution-and-release-policy.md).
