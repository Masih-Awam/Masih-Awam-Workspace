# Trusted Verification & Provisioning Architecture (Issue #60)

This document defines the fail-closed High-Code trusted-verification boundary and the **owner-approved restricted-release boundary** for Issue #60. It is a reference for what is implemented now versus what is planned and not provisioned.

## Current Guarantees (Verified Now)

| Area | Current behavior |
| --- | --- |
| **High-Code promotion** | `execbroker.VerifyService` exposes an optional `TrustedAttestationVerifier` hook (`verify_publish.go` / `verify_gates.go`); when `nil` (default), `trusted_evidence_boundary` fails closed with `status: "blocked"` / provenance `BLOCKED_UNVERIFIED`. Verified High-Code publication remains blocked. |
| **High-Code development** | Editing, `source_checkout` / `source_checkpoint`, draft repair, and authorized GitHub development (#58) are available as unverified development only. Agent reports stay `AGENT_REPORTED` (`trustedForPublish: false`). |
| **Coverage & tests** | Current runtime `DefaultCoverageThreshold = 0.0`; explicit verification requires critical tests with meaningful assertions and reports numerical coverage as optional diagnostic metadata. There is no mandatory percentage gate. |
| **Low-Code publication** | Separate explicit project gate: validation 0 errors/warnings, codegen, build, lint, critical tests with meaningful assertions, security/browser gates, and atomic promotion; numerical coverage is diagnostic only. |

## Planned Out-of-Process `trusted_evidence_boundary` (Not Deployed)

**The interface hook alone is NOT a deployed verifier.** To satisfy `trusted_evidence_boundary` in a future full-scope release, an external privileged verifier must establish a genuine independent trust boundary (not merely sign workload-originated coverage):

```mermaid
sequenceDiagram
  participant W as Sandboxed workload
  participant V as Host-owned verifier (future, not deployed)
  participant K as Host KMS/HSM (future)
  W->>W: Execute tests with read-only source snapshot and host-owned coverage dir
  V->>V: Read coverage post-exit (workload cannot rewrite/forge outside mount)
  V->>V: Bind coverage metadata + CycloneDX 1.6 SBOM digest + artifact SHA-256
  V->>K: Sign in-toto SLSA v1.2 / DSSE envelope
  K-->>V: Signed attestation
  V-->>V: Return to TrustedAttestationVerifier.VerifyAttestation
  V->>V: Verify signature, subject digest, source/revision/digest binding, policy threshold
```

1. Mount the workload's immutable source snapshot read-only and create a **host-owned, workload-unwritable** coverage directory (`GOCOVERDIR` for Go 1.20+ binary coverage, `NODE_V8_COVERAGE` for Node.js V8 coverage).
2. Execute the sandboxed test binary; the workload cannot truncate, rewrite, or forge coverage files outside its writable mount.
3. Compute coverage post-exit from the host-owned directory via `go tool covdata` / `c8` (diagnostic evidence; any future numerical gate must be explicitly authorized under then-current owner policy, which currently forbids a mandatory percentage gate), bind the result + CycloneDX 1.6 SBOM digest + output artifact SHA-256 into an in-toto SLSA v1.2 statement (`https://in-toto.io/Statement/v1`), and sign a DSSE envelope with a host-held KMS/HSM key.
4. Return the signed attestation to `TrustedAttestationVerifier.VerifyAttestation(...)` to verify signature, subject digest, revision/treeDigest binding, and required policy checks.

*No external privileged verifier daemon, KMS/HSM, or additional services are authorized or deployed in the current restricted release.*

## External Provisioning Prerequisites (Deferred)

| Capability | Required binary / database | Current sandbox state |
| --- | --- | --- |
| CycloneDX 1.6 JSON Schema | Pinned CycloneDX 1.6 JSON Schema validator | Structural invariants validated only (`sbom_schema_conformance` blocked) |
| Go Vulnerability Audit | `govulncheck` + offline Go vuln DB mirror (`GOVULNDB`) + `GOMODCACHE` | Not provisioned in offline sandbox |
| TypeScript Verification | `tsc` + instrumented critical test runner (`vitest`/`c8`) + npm cache & offline advisory DB | Sandboxed TypeScript test runner not provisioned |
| Rust Verification | `cargo` + `cargo-llvm-cov` (or `tarpaulin`) + `cargo-audit` + RustSec advisory DB | Not provisioned in sandbox |
| Web / Fullstack E2E | Sandboxed headless Chromium / Playwright runner | Not provisioned in sandbox |
| Media Verification | Sandboxed media renderer / validator | Not provisioned in sandbox |
| SQL Engine Execution | Live DB migration execution | **Blocked by `AGENTS.md` §6** (must fail closed in trusted verification) |

## Owner-Approved Restricted-Release Boundary

- **Low-Code**: existing explicit verified Low-Code gates remain preserved with no regression.
- **High-Code**: editing, `source_checkout`/`source_checkpoint`, draft repair, and authorized GitHub development (#58) are available as **unverified development only** (`provenance: "BLOCKED_UNVERIFIED"` / `"UNVERIFIED"`). All High-Code verified publication/promotion remains **fail-closed (`blocked`)**.

### Deferred Capability Ledger — NOT implemented / NOT passed

- [ ] Independent trusted High-Code verification/instrumentation and artifact-bound attestation, including positive and adversarial negative verification. The interface hook alone does not satisfy this.
- [ ] Fresh runtime/toolchain advisory evidence and safe dependency restoration/mirrors; Go, Node, TypeScript, Rust, browser/API/fullstack and media trusted runners where applicable.
- [ ] Positive verified High-Code publication across the advertised stack matrix, with independently attributable evidence, critical tests with meaningful assertions, and zero known vulnerabilities/warnings/errors (numerical coverage remains optional diagnostic metadata under current owner policy).
- [ ] Any missing actual external client/provider smoke evidence must be explicitly recorded; mock/in-process evidence is not live verification. No new infrastructure or broader GitHub App permissions are authorized by this scope decision.
- [ ] SQL execution remains restricted by `AGENTS.md` §6; no external privileged verifier daemon, KMS/HSM, or additional services are deployed in this release.
