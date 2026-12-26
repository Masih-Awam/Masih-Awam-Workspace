# Trusted Verification & Provisioning Architecture (Issue #60)

This document defines the concrete external provisioning prerequisites, out-of-process `trusted_evidence_boundary` verifier design, affected advertised stacks, and safe restricted-release boundary for High-Code verification and promotion.

## 1. Out-of-Process `trusted_evidence_boundary` Architecture
`execbroker.VerifyService` exposes an optional `TrustedAttestationVerifier` interface (`verify_publish.go` / `verify_gates.go`). By default (`nil`), `trusted_evidence_boundary` **fails closed (`status: "blocked"`)** so unattested in-process coverage (`-coverprofile` / stdout LCOV) can never promote a High-Code artifact to `verified`.

To satisfy `trusted_evidence_boundary`, an external privileged verifier daemon must:
1. Mount the workload's immutable source snapshot read-only and create a **host-owned, workload-unwritable** coverage directory (`GOCOVERDIR` for Go 1.20+ binary coverage, `NODE_V8_COVERAGE` for Node.js V8 coverage).
2. Execute the sandboxed test binary; the workload process cannot truncate, rewrite, or forge coverage files outside its writable mount.
3. Compute coverage post-exit from the host-owned directory via `go tool covdata` / `c8`, bind the result + CycloneDX 1.6 SBOM digest + output artifact SHA-256 into an in-toto SLSA v1.2 statement (`https://in-toto.io/Statement/v1`), and sign a DSSE envelope with a host-held KMS/HSM key.
4. Return the signed attestation to `TrustedAttestationVerifier.VerifyAttestation(...)`, which verifies the signature, subject digest, and `>= 90%` coverage threshold before marking `trusted_evidence_boundary` as `passed`.

## 2. External Provisioning Prerequisites
| Capability | Required Binary / Database | Current Local Sandbox State |
|---|---|---|
| Go Vulnerability Audit | `govulncheck` + offline Go vuln DB mirror (`GOVULNDB`) + `GOMODCACHE` | Not provisioned in offline sandbox |
| TypeScript Verification | `tsc` + instrumented test/coverage runner (`vitest`/`c8`, `>90%`) + npm cache & offline advisory DB | Not provisioned in offline sandbox |
| Rust Verification | `cargo` + `cargo-llvm-cov` (or `tarpaulin`) + `cargo-audit` + RustSec advisory DB | Not provisioned in sandbox |
| Web / Fullstack E2E | Sandboxed headless Chromium / Playwright runner | Not provisioned in sandbox |
| Media Verification | Sandboxed media renderer / validator | Not provisioned in sandbox |
| SQL Engine Execution | Live DB migration execution | **Permanently blocked by `AGENTS.md` §6** (explicit owner approval required) |

## 3. Affected Advertised Stacks & Safe Restricted-Release Boundary
- **Blocked from full `verified` High-Code promotion until provisioned**:
  - All **High-Code** stacks (`go`, `node`, `typescript`, `rust`, `web`, `fullstack`, `api`, `media`) remain fail-closed (`blocked` on `trusted_evidence_boundary` and unprovisioned advisory/toolchain checks).
  - **SQL** workloads remain blocked on `sql_engine_exec` per `AGENTS.md` §6.
- **Safe Restricted-Release Boundary (requires explicit owner scope approval, not contributor/reviewer inference)**:
  - **Low-Code** Studio projects (validated via `project_validate` + codegen + `CycloneDX 1.6` SBOM) and **unverified draft/checkpointed High-Code** workspaces (explicitly labeled unattested / `verified=false` under #60 research governance and #58 source-control gates) may operate within a restricted scope **only** with explicit owner sign-off; no restricted release may claim `verified` or SLSA provenance compliance.
