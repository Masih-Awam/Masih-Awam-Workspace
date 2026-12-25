---
name: highcode-languages
description: High-Code language guidance for Go, Rust, and Node.js/TypeScript projects, manifests, lockfiles, and test discipline.
---

# High-Code Language Guidance (Go, Rust, Node.js/TS)

## Manifests & Lockfiles

- **Go**: Preserve `go.mod`, `go.sum`, and explicit `vendor/` if present. Keep packages cohesive and run `go test ./...` / `go vet ./...` in your agent environment when Go is available.
- **Rust**: Preserve `Cargo.toml` and `Cargo.lock`. Exclude `target/` from canonical source. Run `cargo test` / `cargo check` in your agent environment when Cargo is available.
- **Node.js / TypeScript**: Preserve `package.json` and `package-lock.json`. Exclude `node_modules/` and `dist/` from canonical source.
- **General / Blank**: Arbitrary text/source files are supported for inspection, editing, checkout, and checkpointing even without a runtime profile.

## Capability Boundary

- Workspace-managed sandbox toolchain installation, LSP diagnostics, and trusted final verification are not enabled in Milestone 3. Report your actual local environment and exact commands in `source_report_submit`.
