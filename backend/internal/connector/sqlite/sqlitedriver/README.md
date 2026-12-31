# sqlitedriver

Vendored, minimal fork of `github.com/glebarez/go-sqlite v1.21.2` (BSD-3-Clause;
see `LICENSE`) used by the Masih Awam SQLite connector.

Why this fork exists: the upstream driver does not expose SQLite's built-in
`sqlite3_set_authorizer` C API (`Xsqlite3_set_authorizer` in the pure-Go
modernc SQLite bindings). This package adds:

- `RegisterAuthorizedDriver(name, auth)` which registers a `database/sql`
  driver whose every connection installs an authorizer callback immediately
  after open (after DSN pragmas and before request SQL).
- `Authorizer` callback plumbing and connection close cleanup for the callback
  context. The callback denies rather than panic/allow if context is missing.
- Removal of the upstream `init()` registration for the default `"sqlite"`
  driver so it cannot collide with the upstream module in multicall binaries.

Source is split into cohesive files to satisfy the repository 800-line limit.
Keep behavior in sync with upstream v1.21.2 except for the authorizer hook and
driver registration; update `backend/internal/connector/sqlite/authorizer_test.go`
whenever the callback policy changes.
