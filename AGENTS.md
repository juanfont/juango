# AGENTS.md

Guidance for AI coding agents working in the **juango** repo, or helping a user
bootstrap a brand-new project from it.

> Like Django, but made by Juan in Go.

## What juango is

juango is a scaffolding CLI for building
Go + Vite/React web apps with batteries included: OIDC authentication, cookie
sessions (SQLite-backed), admin mode with audit logging, user impersonation, an
admin API/UI, a health endpoint, and optional Redis-backed background tasks
(Asynq).

Use it when a user wants to start a new full-stack web app and would otherwise
hand-roll auth, sessions, admin tooling, and frontend/backend wiring. It is *not*
a library you bolt onto an existing app, and a generated project does not import
it: `juango init` copies the frame (`admin`, `apitoken`, `auth`, `clientip`,
`database`, `frontend`, `middleware`, `tasks`, `types`) into the project's
`internal/web/`,
tests included, with imports rewritten to the project's module. The copy belongs
to the project; nothing updates it afterwards.

In this repo those packages are the single source of what gets copied. `main.go`
embeds them, with `go.mod`, `go.sum` and `LICENSE`, and `cli/frame.go` copies
them. Keep their imports of each other in a group of their own, after the
third-party ones: the copy only changes the import path, and a test checks the
result is still gofmt-formatted. A new frame package goes in both lists: the
`//go:embed` line in `main.go` and `framePackages` in `cli/frame.go`.

The queries are not in the frame. The packages define the interfaces they need
(`auth.UserStore`, `apitoken.Store`, `admin.ServiceAccountStore`), and the
generated project implements them in `internal/database/`, from the templates.

Current CLI version: see `cli/version.go` (`Version`).

## Prerequisites

- **Go** (to build the CLI and generated projects).
- **Keep the installed CLI current.** `go install github.com/juanfont/juango@latest`.
  An old `juango` on the PATH generates an old project: before v0.5.0 its frontend
  install crashes npm 10, and before v0.6.0 the project imports juango as a library.
- **Node.js 22.13+ and npm** — required for scaffolding: a 22, a 24, or 26 and
  later. That is what the tools the frontend template pins support (vite, vitest,
  jsdom). `juango init` checks the version before `npm install` in `frontend/`: it
  aborts if Node is missing or older, and warns on 23 and 25, which those tools
  leave out. The rule is `nodeSupport` in `cli/init.go`; look at it again when the
  template's pins move.

## Build / install the CLI

```bash
# From the juango repo
go build -o juango .
# or
just build

# Or install from anywhere
go install github.com/juanfont/juango@latest
```

## Create a new project

```bash
juango init <name> -m <module-path> [-p <port>] [-d "<description>"] [--existing]
```

- `<name>` (positional, required): lowercase alphanumeric with hyphens only.
- `-m, --module` (**required**): Go module path, e.g. `github.com/myorg/myapp`.
- `-p, --port` (default `8080`): default port baked into config and templates.
- `-d, --description`: project description.
- `--existing`: generate into `<name>/` even if it is already there (run from its
  parent). Files already in it are never overwritten; `init` lists the ones it kept.
  Without the flag an existing directory is refused.

Concrete example:

```bash
juango init acme-portal -m github.com/acme/acme-portal -p 8080 -d "Acme internal portal"
```

`init` generates the project, runs `npm install` in `frontend/`, then `go mod tidy`.
The project's `go.mod` is juango's own under the project's module path, so it starts
from the versions the frame was tested with; `tidy` drops what only the CLI needs.

## Greenfield workflow (after init)

```bash
cd acme-portal

# 1. Create the real config from the example
cp config.example.yml config.yml

# 2. Set OIDC details in config.yml:
#    oidc.issuer, oidc.client_id, oidc.client_secret

# 3. Generate the two session keys (each must be EXACTLY 32 bytes).
#    openssl rand -hex 16 emits a 32-char hex string -> 32 bytes.
openssl rand -hex 16   # -> session.authentication_key
openssl rand -hex 16   # -> session.encryption_key

# 4. Run dev (Vite on :5173 + Go server on the configured port, with proxy)
juango dev
# or build + serve for a production-style run:
just build && ./acme-portal serve -c config.yml

# 5. Sign in once, then make yourself an admin. Signing in makes nobody one.
go run ./cmd/acme-portal make-admin -c config.yml <email>
```

`juango dev` must be run from inside the project (it requires `go.mod` and
`frontend/package.json`) and refuses to start if `config.yml` is missing.

## Generated project layout

```
<name>/
├── cmd/<name>/             # Entry point + Cobra CLI (serve, worker, make-admin, db, ...)
├── internal/
│   ├── api/                # HTTP app: route registration + your handlers (app.go),
│   │                       #   the API for scripts (v1.go, scopes.go, openapi/v1.yaml)
│   ├── database/           # DB wrapper + sql/schema.sql (squibble-managed)
│   ├── tasks/              # Background task definitions + handler registry
│   ├── types/              # Config struct + viper loading
│   └── web/                # The project's own copy of the juango frame
├── frontend/               # Vite/React SPA (pages, components, contexts, lib)
├── app.go                  # Wires config -> DB -> API -> server
├── config.example.yml      # Copy to config.yml
├── README.md               # For people: setup, configuration, commands, deployment
├── AGENTS.md               # For coding agents: the code, and how to extend it
└── justfile                # Project-local dev commands
```

## Where to extend

- **API routes** — `internal/api/app.go`, at the marker
  `// Add your application-specific routes here` inside `registerRoutes()`.
  Wrap handlers with `a.sessionMiddleware.RequireAuth(...)` (and optionally
  `RequireAdmin`/`RequireAdminMode`) as the existing routes do.
- **Endpoints for scripts** — `internal/api/v1.go`, in `v1Routes`, each with the
  scope it requires. Declare a new scope in `internal/api/scopes.go` and describe
  the endpoint in `internal/api/openapi/v1.yaml`. `internal/api/openapi_test.go`
  fails until the three agree. These routes take API tokens, never the session.
- **Background tasks** — define the task type + handler (see
  `internal/tasks/dummy.go` as the template), then register it in
  `internal/tasks/registry.go` at `// Add your application-specific task handlers here`.
  Tasks require `tasks.enabled: true` and a reachable Redis (`redis.addr`) in
  `config.yml`, and a running worker: `juango`/binary `worker` (or `just worker`).
  Enqueue from API handlers via `a.taskClient` (see `internal/api/tasks.go`).
- **DB tables** — edit `internal/database/sql/schema.sql` below
  `-- Add your application-specific tables below`. Keep statements idempotent
  (`CREATE TABLE IF NOT EXISTS`). The schema is squibble-managed; see
  `internal/database/README.md` for greenfield vs. migration-rule workflow.
- **Frontend routes** — `frontend/src/App.tsx`, at the marker
  `{/* Add your application-specific routes here */}` inside the `Layout` route.

## Running tests (juango repo)

```bash
just test               # go test ./... -short -v  (unit tests)
just test-integration   # go test ./integration/... -v -timeout 10m
just smoke              # containerized scaffold -> build -> serve -> worker (needs Docker)
```

Integration and smoke tests scaffold a real project, so they need **Node/npm**.
Browser-based tests need **Chrome/Chromium** (they skip if unavailable), and the
smoke / task tests need **Redis** (the smoke test brings up Redis via Docker
Compose). `just dev-test` spins up a scaffolded app against a mock OIDC server
for manual testing.

## Key gotchas

- **Signing in makes nobody an admin.** The first admin is made by hand, after
  their first sign-in: `<name> make-admin -c config.yml <email>`. `serve` logs a
  warning while there is none.
- **Sessions change ID when they gain rights or change hands.** Login, turning admin
  mode on, and impersonation start, stop and expiry call the store's `Renew`; logout
  calls `Delete`. Turning admin mode off keeps the ID: the page does it as it unloads,
  and the next page still sends the old cookie. Never log out by removing values and saving. The store is
  `github.com/juanfont/sqlitestore`, the one piece a generated project imports.
- **Two ways in, one per route.** The frontend's routes take the session; routes
  under `/api/v1` take an API token through `apitoken.Auth.Require` and never read
  the session, so a token never acts in admin mode. Token prefix:
  `api.token_prefix` in the config, `jgo` by default.
- **Service accounts are users that are not people.** `IsServiceAccount` users
  never sign in, are never admins, can't be impersonated, and are left out of the
  queries that list or count users.
- **Deactivated users have no access.** The session middleware, sign-in and the
  token check all refuse them, and end the session they have.
- **Client addresses come from `clientip`.** `X-Forwarded-For` is believed only
  from `trusted_proxies` (default loopback). Read the address with
  `clientip.FromRequest(r)`, never from the header.
- **Background tasks are opt-in.** `tasks.enabled` defaults to `false`. When
  disabled, the task API handler returns 503 and `worker` exits with an error.
  Enabling tasks requires Redis.
- **Session keys must be exactly 32 bytes.** `validateConfig` rejects any
  `session.authentication_key` or `session.encryption_key` whose length is not 32.
  `openssl rand -hex 16` produces a correct 32-byte value.
- **Schema drift refuses startup.** squibble compares `schema.sql` against the
  live DB; in greenfield, just edit `schema.sql` and recreate the dev DB. Any
  table a library creates at runtime (e.g. `sessions`) must be declared in
  `schema.sql` too.
