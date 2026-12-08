# Masih Awam Workspace backend

Go + Fiber + GORM. For now it does one thing: **login**. It is the sign-in for the Workspace app, and an OpenID Connect provider (authorization code + PKCE) so other apps can use it as SSO. It also serves the built React app, so the whole product is **one port, one origin**.

## How sign-in works

The Workspace app holds **no token**. Signing in sets one `HttpOnly` session cookie and that is the only credential; page scripts cannot read it, so an XSS bug cannot steal it.

```mermaid
sequenceDiagram
  participant A as React app
  participant G as Go server
  A->>G: POST /api/login {email, password}
  G-->>A: 204 + Set-Cookie mawam_session (HttpOnly, SameSite=Lax)
  A->>G: GET /api/me (cookie)
  G-->>A: {email, name}
  A->>G: POST /api/logout (cookie)
  G-->>A: 204, cookie cleared, session deleted
```

- The cookie holds a random value; the server keeps only its SHA-256 hash, so a database leak does not yield usable sessions. Sessions last 8 hours and logout deletes them server-side.
- Every state-changing `/api` request must be JSON from the same origin (`Origin` and `Sec-Fetch-Site` are checked, forms are refused), which is the CSRF defence. New `/api` routes that change data must use the same `sameOriginJSON` guard.
- Other apps that use this server as SSO go through OIDC (`/oidc/authorize`, PKCE, tokens). Those apps are the ones that receive tokens.

```mermaid
flowchart LR
  B[Browser] -- "/ , /projects ..." --> G[Go server :8787]
  B -- "/oidc/login, /oidc/token ..." --> G
  G --> S[(SQLite, WAL)]
  G -. "static files" .-> D[apps/dist]
```

## Run it

Needs Go 1.27+ (a newer toolchain is downloaded automatically) and Node 26 LTS.

```bash
cd apps && npm ci && npm run build
cd ../backend && go run ./cmd/server
```

Open <http://localhost:8787>. Working on the UI: run `npm run dev` in `apps/` (it rebuilds `dist/` on every save, no server of its own) and refresh; the Go server picks up the new files.

Do not open the app through any other port (for example a Vite dev server on 5173): the sign-in needs the Go server's own origin, and the form will say it is on the wrong server.

## Initial administrator account

There is no registration (this is on-premise software, not a SaaS). A fresh install creates one administrator account on first boot only:

- Email: `ADMIN_EMAIL` (default `admin@masihawam.com`)
- Password: `ADMIN_PASSWORD` / `ADMIN_PASSWORD_FILE` (min 12 characters). If unset, the server generates a unique cryptographically random password, stores its argon2id hash, and logs it **once** at startup.

Changing `ADMIN_PASSWORD` after the first boot has no effect on an existing database. Changing or resetting a password is not built yet.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `BIND_HOST` | `127.0.0.1` | Listen host (`0.0.0.0` inside Docker `app` container; Compose still publishes on `127.0.0.1` by default) |
| `PORT` | `8787` | The one port |
| `ISSUER` | `http://localhost:8787` | Public URL of this server, exactly as the browser uses it (it is the OIDC issuer and the allowed `Origin`). `https://` also turns on `Secure` cookies |
| `WEB_DIR` | `../apps/dist` | Built React app. Missing → API only, with a warning |
| `DB_DRIVER` | `sqlite` | `sqlite`, `postgres`, `mysql` or `mariadb` |
| `DB_DSN` | `data/masihawam.db` | SQLite path, or the DSN for the other drivers |
| `ADMIN_EMAIL` | `admin@masihawam.com` | First-boot administrator email |
| `ADMIN_PASSWORD` | auto-generated | First-boot administrator password (min 12 characters); auto-generated once if unset |
| `OIDC_CLIENTS` | none | JSON array of extra apps that sign in through this server |
| `SANDBOX_URL` | none | Where the sandbox answers (`http://sandbox:9000` in Docker). Without it the database features say the sandbox is not configured |
| `SANDBOX_TOKEN_FILE`, `SANDBOX_TOKEN` | none | The shared secret the app presents to the sandbox: a file path, or the value (for a local run) |
| `ADMIN_PASSWORD_FILE`, `OIDC_CLIENTS_FILE` | none | Read that setting from a file (a Docker secret). The file wins over the variable |
| `NEXUS_URL` | none | Masih Awam Nexus as browsers open it. Set it to turn on the Masih Awam assistant |
| `NEXUS_INTERNAL_URL` | `NEXUS_URL` | Nexus as this server reaches it (`http://nexus:8790` on the shared `masih-awam` network) |
| `NEXUS_CLIENT_ID` | `workspace` | The Workspace's client id at Nexus |
| `NEXUS_CLIENT_SECRET`, `NEXUS_CLIENT_SECRET_FILE` | none | The Workspace's client secret at Nexus (at least 32 characters); also keys the sealing of stored tokens |

SQLite opens with `journal_mode=WAL`, `busy_timeout=5000` and `foreign_keys=ON`, and the server refuses to start if WAL did not take effect. Database files live in `data/` (git-ignored).

## Using it as SSO for another app

There are no clients by default (the Workspace app does not need one). Register each app in `OIDC_CLIENTS`; leave `secret` out for a public PKCE client, otherwise use at least 32 random characters:

```bash
export OIDC_CLIENTS='[{"id":"other-app","name":"Other App","secret":"<32+ random characters>","redirect_uris":["https://other.example/callback"],"post_logout_uris":["https://other.example/"]}]'
```

Then point the app at `ISSUER` (it reads `/.well-known/openid-configuration`). PKCE with `S256` is required for every client, `redirect_uri` is matched exactly, and there is no consent screen because accounts are administrator-provisioned.

Whether a third-party product accepts a custom provider is up to that product. ChatGPT only offers it on Business, Enterprise and Edu plans, and needs an issuer reachable over public HTTPS. Claude and Gemini are not verified yet.

## The Masih Awam assistant

The Workspace keeps its own accounts. Its assistant (chat) runs on Masih Awam Nexus, which is the single sign-on for the Masih Awam apps. Each Workspace user links their own Masih Awam account once from the **Assistant** panel:

```mermaid
sequenceDiagram
  participant B as Browser (Workspace)
  participant W as Workspace server
  participant N as Masih Awam Nexus
  B->>W: GET /api/ai/connect
  W-->>B: 303 to Nexus /oidc/auth (code + PKCE, offline_access, prompt=consent; state, nonce, verifier sealed in a 10-minute cookie)
  B->>N: Masih Awam sign-in
  N-->>B: 303 to /api/ai/callback?code=…
  W->>N: code → tokens (confidential client); ID token checked (RS256 signature, issuer, audience, nonce)
  W->>W: tokens sealed (AES-256-GCM) in nexus_links
  B->>W: POST /api/ai/messages
  W->>N: POST /api/chat/messages (Bearer, app "workspace"), SSE streamed back to the browser
```

- The browser never sees a Nexus token. Tokens are sealed with a key derived (HKDF-SHA256) from `NEXUS_CLIENT_SECRET`.
- Access tokens are refreshed shortly before they expire, one refresh at a time per user, because Nexus rotates refresh tokens and treats a reused one as stolen. A link Nexus no longer accepts is forgotten, and the panel asks the person to connect again.
- Disconnect revokes the refresh token at Nexus and forgets the link.
- Run it with the overlay: `docker network create masih-awam`, then `COMPOSE_FILE=compose.yaml:compose.nexus.yaml` with `NEXUS_URL` and `NEXUS_CLIENT_SECRET` in `.env`. At Nexus, register the Workspace in `OIDC_CLIENTS` as `{"client_id":"workspace","client_name":"Masih Awam Workspace","client_secret":"<same secret>","redirect_uris":["<ISSUER>/api/ai/callback"]}`.
- Without `NEXUS_URL` the assistant is off and the panel does not appear.
- A chat starts with a mode, then a project. Each message carries a snapshot of the project, built here from the Workspace's own store:
  - **UI/UX design** works on UI/UX projects and gets their screens' HTML, with a 60 KB budget shared fairly.
  - **Plan a project** (the planner) works on any project. It gets the screens, or for a project without screens its document compacted to 16 KB.
- The planner writes a spec in three phases: requirements, then design, then tasks. The panel shows the phases with an **Approve** button and a **Spec** view with Copy and Download (`.md`). Approving asks the planner for the next phase. The planner never changes the project.

## Endpoints

| Path | Purpose |
| --- | --- |
| `/.well-known/openid-configuration` | Discovery |
| `/oidc/authorize` | Authorization endpoint |
| `/api/login` | Workspace sign-in: checks the password, sets the session cookie |
| `/api/me` | Who the session cookie belongs to |
| `/api/logout` | Ends the session |
| `/api/connectors` | The database connectors and their state (needs a session) |
| `/api/connectors/{engine}/install`, `/skip` | Install or update a connector, or skip its waiting update |
| `/api/db/test` | Tests the database connection entered for a project, through the sandbox (needs a session) |
| `/api/projects` | `GET` lists all workspace projects; `POST` creates a new project |
| `/api/projects/{id}` | `GET` fetches one project; `PUT` saves a project; `DELETE` deletes a project and its sandbox connection |
| `/api/projects/{id}/migrations` | `GET` lists 1-Click Publish migration journal entries for the project |
| `/api/projects/{id}/publish` | `POST` previews (`dryRun`) or executes full schema sync (`CREATE`/`ALTER`/`DROP`) and records a migration journal entry |
| `/api/projects/{id}/migrations/{migration}/rollback` | `POST` previews (`dryRun`) or executes rollback `DownSQL` in one transaction and optionally restores the model snapshot |
| `/api/projects/{id}/connection` | `PUT` saves a project's database connection (password included) in the sandbox, `GET` says who it points at, `DELETE` forgets it |
| `/api/projects/{id}/data` | One operation on the project's real database: describe a table, list, insert, update or delete rows, create tables |
| `/api/ai/status` | Whether the assistant is set up and this user has linked their Masih Awam account |
| `/api/ai/connect`, `/api/ai/callback` | Link the user's Masih Awam account (OIDC code + PKCE at Nexus) |
| `/api/ai/disconnect` | Revoke and forget the link |
| `/api/ai/conversations`, `/api/ai/conversations/{id}` | The user's assistant conversations (`GET`, `DELETE`), from Nexus |
| `/api/ai/conversations/{id}/spec`, `/spec/approve` | A planner conversation's spec (`GET`), approve its current phase (`POST`), from Nexus |
| `/api/ai/messages` | Send a message; the reply streams back as server-sent events |
| `/oidc/login` | Hosted login page, used when another app signs in through this server |
| `/oidc/token` | `authorization_code` and `refresh_token` (rotated, reuse revokes the family) |
| `/oidc/userinfo` | Claims for an access token |
| `/oidc/jwks` | Signing keys (RS256) |
| `/oidc/logout` | End session |
| `/healthz` | Health check |

Everything else is the React app. `/api/*` and anything under the paths above never fall back to it, and a missing file such as `/assets/gone.js` is a real 404.

## Project databases and the sandbox

The new-project form lets a user pick the database of a project, and each project's Data tab reads and writes it. **SQLite**, **PostgreSQL**, **MySQL** and **MariaDB** are all supported.

The app never opens a project's database. A second container, the **sandbox**, holds one small program per engine (a *connector*), and the app asks it over the private network. Nothing is installed by default:

```mermaid
flowchart LR
  B[Browser] --> A[app]
  A -- "token, private network" --> S[sandbox]
  S -- runs --> C1[connector-postgres]
  S -- runs --> C2[connector-sqlite]
  C1 --> P[(shared-postgres)]
```

- **Install / update / skip.** The engine picker shows each connector as *Not installed*, a version (`v1.0.0`) or *Update*. Choosing an engine that is not installed asks to **Install** it before the form appears; an installed one with a newer bundled version offers **Update** or **Skip** (a newer version asks again). The connectors are bundled in the sandbox image, so installing copies and verifies one (SHA-256) into the sandbox's state volume, and an update arrives with a new sandbox image. A copy that changed after install is not trusted and not run.
- **The version on a card is the driver's own** (pgx 5.13.0, go-sqlite 1.21.2), read from the program's build, so an update means the library really changed.
- **A connector is a program** that answers `--info` and otherwise reads one JSON request on stdin and writes one JSON answer on stdout ([internal/connector/protocol](internal/connector/protocol/protocol.go)). It sees only two settings (`PROJECT_DB_HOSTS`, `PROJECT_DB_DIR`), is killed with everything it started after a timeout, and its stderr is dropped, because a request holds a password.
- **The sandbox** ([cmd/sandbox](cmd/sandbox/main.go)) has no published port. Every call but `/healthz` needs a bearer token; it creates that token itself on first start in a volume the app reads.

| Sandbox setting | Default | Meaning |
| --- | --- | --- |
| `PROJECT_DB_HOSTS` | none | The only database servers a connector may dial, comma separated (the shared database's name on the Docker network). Empty means none |
| `PROJECT_DB_DIR` | `/data/projects` | Folder SQLite project files live in; a project's file path stays inside it |
| `SANDBOX_TOKEN_FILE` | `/run/sandbox/token` | Created with a random value when missing |
| `SANDBOX_BUNDLE_DIR`, `SANDBOX_STATE_DIR` | `/opt/connectors`, `/state` | Where connectors ship and where installs and choices are kept |

Using a database:

- **PostgreSQL**: host, port, database, user, password and the encryption mode (`disable`, `allow`, `prefer`, `require`, `verify-ca`, `verify-full`, with CA and client certificates). A successful test answers with one short line (`Connected to PostgreSQL 17.12.`) and **reads the real schemas** from the server (system schemas and ones the user may not use are left out). The **Schema** dropdown stays disabled until a test has succeeded and then offers exactly those. Changing any setting clears the list. SQLite, MySQL, MariaDB and Oracle have no schema level, so the form does not show one.
- **SQLite**: a file path relative to `PROJECT_DB_DIR`. Absolute paths, `..` and symlinks that leave the folder are refused. The test never creates the file.
- The password is only in the request body for that one test; it is not stored or logged, and error messages never echo what the server said.
- A test is a connection made on a user's behalf, so it needs a session and the same-origin guard, is limited to 20 per minute per IP (the Data tab's calls to 240), and the connector only dials hosts listed in `PROJECT_DB_HOSTS`.

### Saved connections (the password is write-only)

Saving the database dialog (or finishing the new-project wizard) sends the connection, password and certificates to the sandbox, which keeps them **encrypted at rest** (AES-256-GCM, a random key created in the sandbox's state volume, the project id authenticated so a copied file does not open for another project). The browser can write a connection and read back who it points at (`hasPassword: true`), never the secrets. A blank password keeps the saved one only while the connection still points at the same server, so editing a host never sends the old password somewhere new. Deleting a project forgets its connection.

### The Data tab: real rows

A table's **Data** view reads and writes the project's real database through `POST /api/projects/{id}/data`. The request never carries credentials or SQL: the sandbox adds the saved connection (and schema) itself and the connector builds the SQL.

- **Rows**: 50 per page, search (every column, case-insensitive, `%` and `_` are literal), sort by clicking a heading, refresh. Booleans read and write as `True`/`False`.
- **Add, edit, delete** when the table has an `Id` column (every table the platform creates does) and the table is not read-only in the project. A table without `Id` can be read but not changed. Identity and auto-number columns are filled in by the database.
- **Safety**: table names, column names and sort columns are checked against the database's own catalog; values are bound parameters (PostgreSQL casts them to the column's type; SQLite converts them by the column's type); identifiers are always quoted. Refusals are written for the person editing (`"Name" is required.`, `Other rows still point to this row.`), never the server's raw text.
- **Missing table**: the view offers **Preview SQL** and then **Create**, after a confirmation. It creates every table of the project that is not in the database yet; tables that exist are skipped and nothing is ever altered or dropped. The SQL is built by the connector from the table model. Everything runs in one transaction. A real run is logged (who, which project, how many).
- **PostgreSQL types**: text/email/phone `varchar(length)`, integer `integer`, long integer and references `bigint`, decimal and currency `numeric(37,8)`, boolean `boolean`, date `date`, time `time`, date time `timestamp`, binary `bytea` (shown, not editable). Every table gets `"Id" bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY`; names are kept exactly as modelled and quoted. References become foreign keys added after every table exists: *Protect* is `ON DELETE RESTRICT`, *Delete* is `CASCADE`, *Ignore* creates no key. The `CREATE` privilege on the schema is needed.
- **SQLite**: the same, in a file inside `PROJECT_DB_DIR`: `"Id" INTEGER PRIMARY KEY AUTOINCREMENT`, foreign keys inside `CREATE TABLE` and enforced (`foreign_keys=ON`), WAL journal. A preview or a look never creates the file; a real create does. SQLite can only auto-number the `Id` column.
- Static table records and changing an existing table's columns (migrations) are not built yet.

## Local shared databases

[compose.shared-dbs.yaml](../compose.shared-dbs.yaml) runs a PostgreSQL, a MySQL and a MariaDB for development, on the Docker network `shared`, with deliberately simple credentials because their ports are only published on `127.0.0.1`:

```bash
docker compose -f compose.shared-dbs.yaml up -d --wait
docker compose -f compose.yaml -f compose.shared.yaml up -d --no-build
```

| Engine | Host (from the app) | Host (from your machine) | Database / user / password |
| --- | --- | --- | --- |
| PostgreSQL | `shared-postgres:5432` | `localhost:5432` | `shared` / `postgres` / `postgres` |
| MySQL | `shared-mysql:3306` | `localhost:3309` | `shared` / `mysql` / `mysql` |
| MariaDB | `shared-mariadb:3306` | `localhost:3308` | `shared` / `mariadb` / `mariadb` |

The sandbox may only dial the hosts listed in `PROJECT_DB_HOSTS` (default `shared-postgres,shared-mysql,shared-mariadb`).

The **Shared Data** project is seeded with this connection (the password is never stored: type it in the dialog).

Another shared database needs a role and a database for the tests to use, for example:

```sql
CREATE ROLE app LOGIN PASSWORD '<password>';
CREATE DATABASE app OWNER app;
```

## Docker

```bash
docker compose pull && docker compose up -d --no-build
```

[compose.yaml](../compose.yaml) runs **two containers** with zero DB container dependencies, both distroless (no shell), non-root, read-only, all capabilities dropped:

| | Image | Does |
| --- | --- | --- |
| `app` | [Dockerfile](../Dockerfile), 38 MB | The API, the login and the built React app, on one port (published on `127.0.0.1` only) |
| `sandbox` | [Dockerfile.sandbox](../Dockerfile.sandbox), 35 MB | The connectors. No published port; only `app` reaches it |

- **External databases (primary & projects)**: By default `app` keeps accounts and metadata in SQLite on the `data` volume. Set `DB_DRIVER` / `DB_DSN` in `.env` to point `app` at an external primary database, and set `PROJECT_DB_HOSTS` in `.env` to allow external project database hosts.
- **Optional local shared dev DBs**: Adding [compose.shared.yaml](../compose.shared.yaml) attaches the **sandbox** (not the app) to an existing external network (`SHARED_NETWORK`, default `shared`) and sets `PROJECT_DB_HOSTS` to `shared-postgres,shared-mysql,shared-mariadb`.
- **Exposure**: `compose.yaml` binds `app` and `runner` to `127.0.0.1` by default. Put a reverse proxy with HTTPS in front of the app and set `ISSUER` to its public URL (see [docs/docker-and-env.md](../docs/docker-and-env.md)).
- **Admin password**: if unset, a unique one-time password is generated and logged on first boot. To pre-seed one instead, create `secrets/admin_password` (git-ignored) and enable the `ADMIN_PASSWORD_FILE` lines in `compose.yaml`.

If `go mod download` fails with "connection reset by peer" during a build (seen on WSL2), build both images with the host network and then start without building:

```bash
docker build --network host -t masih-awam-workspace:local .
docker build --network host -f Dockerfile.sandbox -t masih-awam-sandbox:local .
docker compose up -d --no-build
```

## Checks

```bash
gofmt -l .
go vet ./...
go test -race ./...
govulncheck ./...
```

The PostgreSQL tests are skipped unless a server is given (the local one works: `TEST_POSTGRES_HOST=localhost TEST_POSTGRES_USER=postgres TEST_POSTGRES_PASSWORD=postgres TEST_POSTGRES_DB=shared`). They cover connecting, wrong passwords, the real schema list, creating tables (types, defaults, keys and the delete rules, repeat runs, rollback, privileges), and every TLS mode (`TEST_POSTGRES_HOST`, `TEST_POSTGRES_PORT`, `TEST_POSTGRES_USER`, `TEST_POSTGRES_PASSWORD`, `TEST_POSTGRES_DB`, plus `TEST_POSTGRES_SCHEMA`, `TEST_POSTGRES_PRIVATE_SCHEMA`, and `TEST_POSTGRES_TLS_PORT`, `TEST_POSTGRES_CA_FILE`, `TEST_POSTGRES_OTHER_CA_FILE` for a server with TLS).

## Not built yet

Password change or reset, a UI to manage clients, key rotation, MFA, a Docker image.
