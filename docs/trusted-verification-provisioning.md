# Trusted Verification Boundary

Truthful status of what is implemented today versus deferred for High-Code trusted publication (Issue #60).

![Trust boundary separating Implemented Today (Low-Code explicit sandbox verify and High-Code fail-closed BLOCKED_UNVERIFIED) from Deferred / Not Deployed (host verifier daemon, KMS/HSM attestation, offline SBOM and advisory DBs)](assets/diagrams/trusted-verification-boundary.svg)

## Current Status

| Area | Status | Behavior |
| --- | --- | --- |
| **Low-Code publication** | Implemented | Manual sandbox verify (validation, codegen, build, lint, critical tests, browser) |
| **High-Code development** | Implemented | Editing, checkout/checkpoint, draft repair, GitHub sync (`AGENT_REPORTED`) |
| **High-Code promotion** | Fail-closed | Blocked with `BLOCKED_UNVERIFIED` until an external verifier exists |
| **Numerical coverage** | Diagnostic only | `DefaultCoverageThreshold = 0.0` (no mandatory percentage gate) |
| **External verifier / KMS** | Deferred | Not deployed or provisioned in this release |

Detailed deferred capability ledger and planned SLSA/DSSE attestation flow live in [`docs/agent-references/verification-and-platform-evidence.md`](agent-references/verification-and-platform-evidence.md).
