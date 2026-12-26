# Trusted Verification & Provisioning Architecture (Issue #60)

This document defines the concrete external provisioning prerequisites, out-of-process `trusted_evidence_boundary` verifier design, affected advertised stacks, and the **owner-approved restricted-release boundary** for Issue #60.

## 1. Out-of-Process `trusted_evidence_boundary` Architecture
`execbroker.VerifyService` exposes an optional `TrustedAttestationVerifier` interface hook (`verify_publish.go` / `verify_gates.go`). **The interface hook alone is NOT a deployed verifier.** When `nil` (default), `trusted_evidence_boundary` fails closed (`status: "blocked"`, receipt `provenance: "BLOCKED_UNVERIFIED"`), ensuring blocked or unattested receipts never imply `TRUSTED_VERIFIED` or permit High-Code promotion.

To satisfy `trusted_evidence_boundary` in a future full-scope release, an external privileged verifier must establish a genuine independent trust boundary (not merely sign workload-originated coverage):
1. Mount the workload's immutable source snapshot read-only and create a **host-owned, workload-unwritable** coverage directory (`GOCOVERDIR` for Go 1.20+ binary coverage, `NODE_V8_COVERAGE` for Node.js V8 coverage).
2. Execute the sandboxed test binary; the workload process cannot truncate, rewrite, or forge coverage files outside its writable mount.
3. Compute coverage post-exit from the host-owned directory via `go tool covdata` / `c8`, verify **strictly `> 90%`** project coverage, bind the result + CycloneDX 1.6 SBOM digest + output artifact SHA-256 into an in-toto SLSA v1.2 statement (`https://in-toto.io/Statement/v1`), and sign a DSSE envelope with a host-held KMS/HSM key.
4. Return the signed attestation to `TrustedAttestationVerifier.VerifyAttestation(...)` to verify the signature, subject digest, and strictly `> 90%` coverage threshold.

*Note: No external privileged verifier daemon, KMS/HSM, or additional services are authorized or deployed in the current restricted release.*

## 2. External Provisioning Prerequisites (Deferred)
| Capability | Required Binary / Database | Current Local Sandbox State |
|---|---|---|
| CycloneDX 1.6 JSON Schema | Pinned CycloneDX 1.6 JSON Schema validator | Structural invariants validated only (`sbom_schema_conformance` blocked) |
| Go Vulnerability Audit | `govulncheck` + offline Go vuln DB mirror (`GOVULNDB`) + `GOMODCACHE` | Not provisioned in offline sandbox |
| TypeScript Verification | `tsc` + instrumented test/coverage runner (`vitest`/`c8`, strictly `> 90%`) + npm cache & offline advisory DB | Not provisioned in offline sandbox |
| Rust Verification | `cargo` + `cargo-llvm-cov` (or `tarpaulin`) + `cargo-audit` + RustSec advisory DB | Not provisioned in sandbox |
| Web / Fullstack E2E | Sandboxed headless Chromium / Playwright runner | Not provisioned in sandbox |
| Media Verification | Sandboxed media renderer / validator | Not provisioned in sandbox |
| SQL Engine Execution | Live DB migration execution | **Permanently blocked by `AGENTS.md` §6** |

## 3. Owner-Approved Restricted-Release Boundary
Under the owner-approved restricted-release amendment on Issue #60:
- **Low-Code**: Existing verified Low-Code gates remain preserved with no regression.
- **High-Code**: Editing, `source_checkout` / `source_checkpoint`, draft repair, and authorized GitHub development (#58) are available as **unverified development only** (`provenance: "BLOCKED_UNVERIFIED"` / `"UNVERIFIED"`). All High-Code verified publication/promotion remains **fail-closed (`blocked`)**.

### Deferred Capability Ledger — NOT implemented / NOT passed
- [ ] Independent trusted High-Code verification/instrumentation and artifact-bound attestation, including positive and adversarial negative verification. The interface hook alone does not satisfy this.
- [ ] Fresh runtime/toolchain advisory evidence and safe dependency restoration/mirrors; Go, Node, TypeScript, Rust, browser/API/fullstack and media trusted runners where applicable.
- [ ] Positive verified High-Code publication across the advertised stack matrix, with independently attributable evidence, strictly >90% coverage, and zero known vulnerabilities/warnings/errors.
- [ ] Any missing actual external client/provider smoke evidence must be explicitly recorded; mock/in-process evidence is not live verification. No new infrastructure or broader GitHub App permissions are authorized by this scope decision.
- SQL execution remains restricted by `AGENTS.md`; no external privileged verifier daemon/KMS/HSM or additional services in this release.
