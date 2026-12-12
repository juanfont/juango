# juango

> Like Django, but made by Juan in Go.

A scaffolding CLI for building Go + Vite/React web applications with batteries included: OIDC authentication, session management, admin mode, audit logging, and more.

Each project it generates carries its own copy of that code and does not depend on juango afterwards. juango can change, or go away, and the project still builds.

## Disclaimer

This project has been created with [Claude](https://claude.ai) (Anthropic's AI assistant). I had several internal projects that shared the same patterns - OIDC auth, session management, admin mode, etc. - but the code was just copy-pasted between them with no actual shared library. I used Claude to extract the minimum common denominator from these projects and refactor it into this reusable framework. The patterns come from real-world production code, but the extraction, refactoring, and documentation were done through AI pair programming.

## Features

- **CLI scaffolding** - `juango init myapp` creates a complete project structure
- **Yours to change** - The project owns its copy of the frame, in `internal/web`, with its tests
- **OIDC authentication** - Plug-and-play with any OIDC provider (Entra ID, Okta, Auth0, etc.)
- **Explicit admins** - Signing in makes nobody an admin; `make-admin <email>` grants the first one
- **Session management** - Sessions in SQLite ([sqlitestore](https://github.com/juanfont/sqlitestore)), renewed at login and ended at logout
- **Admin mode** - Time-limited elevated privileges with audit logging
- **User impersonation** - Debug issues as another user (admin only)
- **Admin API** - User management, stats, and audit log querying with filtering/pagination
- **API for scripts** - `/api/v1` with API tokens, scopes, a rate limit per token, and an OpenAPI description a test keeps in step with the routes
- **API docs page** - The application documents its own API from that description, with no documentation library
- **Service accounts** - Identities for programs: they never sign in, are never admins, and act only through tokens an admin issues
- **Audit logging** - Track all sensitive operations with actor/impersonator awareness
- **Proxy-aware client addresses** - `X-Forwarded-For` is believed only from `trusted_proxies`
- **Return after login** - `?next=` brings users back to the page they asked for, never to another site
- **Health endpoint** - `GET /api/health` with database connectivity check
- **Frontend serving** - Dev proxy to Vite, embedded SPA in production
- **SQLite with WAL** - Simple, fast, single-file database
- **Background tasks** - Asynq integration for Redis-backed job queues
- **React UI library** - Pre-built admin pages, components with shadcn/ui styling
- **Generated CLI commands** - `make-admin`, `list-admins`, `remove-admin`, `db backup`, `db stats`
- **Generated docs** - Each project gets its own `README.md` for people and `AGENTS.md` for coding agents

## Installation

```bash
go install github.com/juanfont/juango@latest
```

Creating a project also needs Node.js 22.13 or newer with npm: a 22, a 24, or 26
and later. `juango version` says which juango is installed; run the command above
again to update it.

## Quick Start

```bash
# Create a new project
juango init myapp -m github.com/you/myapp
cd myapp

# Configure OIDC (edit config.yml with your provider details)
cp config.example.yml config.yml
vim config.yml

# Start development (runs Vite + Go concurrently)
juango dev

# Visit http://localhost:8080 and sign in, then make yourself an admin
go run ./cmd/myapp make-admin -c config.yml you@example.com
```

> **Using an AI coding agent?** See [`AGENTS.md`](AGENTS.md) for a concise guide to
> bootstrapping and extending a project with juango. Every generated project also
> ships its own `AGENTS.md` tailored to that app.

## Project Structure

A generated project looks like this:

```
myapp/
├── cmd/myapp/
│   ├── myapp.go              # Entry point
│   └── cli/
│       ├── root.go           # CLI setup
│       ├── serve.go          # Server command
│       ├── make_admin.go     # Promote user to admin
│       ├── list_admins.go    # List admin users
│       ├── remove_admin.go   # Revoke admin from user
│       ├── worker.go         # Background task worker
│       └── db.go             # Database utilities (backup, stats)
├── internal/
│   ├── api/
│   │   ├── app.go            # API routes and handlers
│   │   ├── v1.go             # The API for scripts, under /api/v1
│   │   ├── scopes.go         # The scopes an API token can have
│   │   ├── openapi.go        # Serves the API's description
│   │   ├── openapi/v1.yaml   # The API's description (OpenAPI 3.1)
│   │   └── tasks.go          # Task-enqueueing endpoints
│   ├── database/
│   │   ├── db.go             # Database wrapper
│   │   ├── api_token.go      # API token queries
│   │   ├── service_account.go # Service account queries
│   │   ├── README.md         # Schema & squibble migration guide
│   │   └── sql/
│   │       └── schema.sql    # Your tables
│   ├── tasks/
│   │   ├── registry.go       # Task handler registration
│   │   └── dummy.go          # Example task
│   ├── types/
│   │   └── config.go         # Configuration struct
│   └── web/                  # The project's copy of the juango frame
│       ├── admin/            # Admin mode, impersonation, admin API, service accounts, health
│       ├── apitoken/         # API tokens, scopes, the bearer check for /api/v1
│       ├── auth/             # OIDC sign-in and session middleware
│       ├── clientip/         # Client address behind trusted proxies
│       ├── database/         # SQLite, schema checks, users, audit log
│       ├── frontend/         # SPA serving (Vite proxy in dev, embedded in prod)
│       ├── middleware/       # Logging, metrics, recovery, frame headers
│       ├── tasks/            # Asynq client and server
│       └── types/            # Users, audit log, errors, nullable types
├── frontend/
│   ├── src/
│   │   ├── App.tsx           # React app
│   │   ├── pages/            # Your pages (including admin/)
│   │   ├── components/       # Your components
│   │   ├── contexts/         # Auth, Admin, Breadcrumb contexts
│   │   └── lib/              # API client, types, utilities
│   ├── src/test/            # Vitest setup
│   ├── package.json
│   └── vite.config.ts
├── app.go                    # Main application
├── justfile                  # Dev commands (dev, build, serve, worker, test)
├── README.md                 # Setup, configuration, commands, deployment
├── AGENTS.md                 # Guidance for AI coding agents
├── go.mod                    # No juango in it
├── config.example.yml
└── .gitignore
```

## CLI Commands

### `juango init <project-name>`

Creates a new project with all the scaffolding. The module path is required.

```bash
juango init myapp -m github.com/org/myapp
```

To scaffold into a directory that is already there, such as a repository you have
just cloned, run it from the parent directory with `--existing`. No file already in
the directory is overwritten; the ones kept are listed so you can merge them by hand.
Without the flag an existing directory is refused.

```bash
juango init myapp -m github.com/org/myapp --existing
```

### `juango dev`

Starts the development environment:
- Vite dev server with HMR on port 5173
- Go server on port 8080 (proxies to Vite for frontend)

```bash
cd myapp
juango dev
```

### `juango version`

Shows version information.

## Generated Project CLI Commands

Every scaffolded project includes these commands out of the box:

### `myapp serve`

Starts the HTTP server.

```bash
myapp serve -c config.yml
```

### `myapp make-admin <email>`

Promotes a user to admin by email address. The user must have signed in once.
Signing in makes nobody an admin, so this is how the first admin is made; `serve`
logs a warning while there is none.

```bash
myapp make-admin -c config.yml user@example.com
```

### `myapp list-admins`

Lists all admin users.

```bash
myapp list-admins -c config.yml
```

### `myapp remove-admin <email>`

Revokes admin privileges from a user. Refuses to remove the last admin.

```bash
myapp remove-admin -c config.yml user@example.com
```

### `myapp db backup <path>`

Creates a database backup using SQLite `VACUUM INTO`.

```bash
myapp db backup -c config.yml /backups/myapp.db
```

### `myapp db stats`

Shows database statistics: user count, admin count, audit log entries, and file size.

```bash
myapp db stats -c config.yml
```

### `myapp worker`

Runs the background task worker (Asynq). Requires `tasks.enabled: true` in config
and a reachable Redis. Register handlers in `internal/tasks/registry.go`.

```bash
myapp worker -c config.yml
```

## The Frame

`juango init` copies these packages into the project's `internal/web/`, tests
included, with their imports rewritten to the project's module. From then on they
belong to the project: change them as it needs. Nothing updates the copy, and
`go.mod` starts from the dependency versions the packages were tested with.

They live in this repository as ordinary packages, where they are built and
tested, but they are not a library to import: there is no promise that they stay
compatible from one release to the next.

The examples below use `github.com/you/myapp` as the project's module.

### `internal/web/frontend`

SPA serving with automatic dev/prod detection.

```go
import "github.com/you/myapp/internal/web/frontend"

//go:embed frontend/dist
var frontendFS embed.FS

func main() {
    router := mux.NewRouter()
    frontend.Setup(router, frontendFS, "frontend/dist")
}
```

### `internal/web/auth`

OIDC authentication and session middleware.

```go
import "github.com/you/myapp/internal/web/auth"

// Create OIDC provider
provider, _ := auth.NewOIDCProvider(ctx, auth.OIDCProviderConfig{
    ServerURL: "http://localhost:8080",
    OIDCConfig: types.OIDCConfig{
        Issuer:       "https://login.microsoftonline.com/...",
        ClientID:     "your-client-id",
        ClientSecret: "your-client-secret",
    },
})

// sessionStore is an auth.SessionStore: a gorilla/sessions store that can also Renew
// and Delete a session, such as github.com/juanfont/sqlitestore.

// Setup handlers
handlers := auth.NewOIDCHandlers(provider, sessionStore, "session", userStore, auditLogger)
router.HandleFunc("/api/auth/login", handlers.LoginHandler)
router.HandleFunc("/api/auth/logout", handlers.LogoutHandler).Methods("POST")
router.HandleFunc(provider.CallbackPath(), handlers.CallbackHandler)

// Protect routes
middleware := auth.NewSessionMiddleware(sessionStore, "session", userStore, auditLogger, 30*time.Minute)
router.HandleFunc("/api/protected", middleware.RequireAuth(myHandler))
router.HandleFunc("/api/admin-only", middleware.RequireAuth(middleware.RequireAdmin(adminHandler)))
```

**Interfaces**: Your database layer implements these to integrate with the auth system:

- `auth.UserStore` - `CreateOrUpdateUserFromClaim`, `GetUserByID`
- `auth.AuditLogger` - `CreateAuditLog`
- `auth.AdminUserStore` - Extends UserStore with `GetAllUsers`, `GetUserByEmail`, `UpdateUser`, `CountUsers`, `CountAdminUsers`, `CountActiveUsers`, `CountNewUsers`
- `auth.AdminAuditStore` - Extends AuditLogger with `GetAuditLogs`, `CountAuditLogs`, `GetDistinctActions`, `GetDistinctResourceTypes`

### `internal/web/admin`

Admin mode, impersonation, user management API, audit log API, and health check.

```go
import "github.com/you/myapp/internal/web/admin"

// Admin mode and impersonation
handlers := admin.NewHandlers(sessionStore, "session", userStore, auditLogger, 30*time.Minute)

router.HandleFunc("/api/admin/mode/enable", middleware.RequireAdmin(handlers.AdminModeEnableHandler)).Methods("POST")
router.HandleFunc("/api/admin/mode/disable", middleware.RequireAdmin(handlers.AdminModeDisableHandler)).Methods("POST")
router.HandleFunc("/api/admin/mode/status", handlers.AdminModeStatusHandler).Methods("GET")

router.HandleFunc("/api/admin/impersonate/start", middleware.RequireAdminMode(handlers.ImpersonationStartHandler)).Methods("POST")
router.HandleFunc("/api/admin/impersonate/stop", handlers.ImpersonationStopHandler).Methods("POST")

// Admin API (user management + audit logs)
adminAPI := admin.NewAdminAPIHandlers(adminUserStore, adminAuditStore)

router.HandleFunc("/api/admin/users/stats", middleware.RequireAdminMode(adminAPI.GetUserStatsHandler)).Methods("GET")
router.HandleFunc("/api/admin/users", middleware.RequireAdminMode(adminAPI.ListUsersHandler)).Methods("GET")
router.HandleFunc("/api/admin/users/{id}", middleware.RequireAdminMode(adminAPI.GetUserHandler)).Methods("GET")
router.HandleFunc("/api/admin/users/{id}", middleware.RequireAdminMode(adminAPI.UpdateUserHandler)).Methods("PATCH")

router.HandleFunc("/api/admin/audit-logs/stats", middleware.RequireAdminMode(adminAPI.GetAuditLogStatsHandler)).Methods("GET")
router.HandleFunc("/api/admin/audit-logs", middleware.RequireAdminMode(adminAPI.ListAuditLogsHandler)).Methods("GET")

// Health check (no auth required)
healthHandler := admin.NewHealthHandler(database) // database implements admin.DBPinger
router.HandleFunc("/api/health", healthHandler.ServeHTTP).Methods("GET")
```

### `internal/web/apitoken`

API tokens for the API under `/api/v1`: the token format, scopes, the bearer check,
and the endpoints people manage their tokens with.

```go
import "github.com/you/myapp/internal/web/apitoken"

prefix := apitoken.Prefix("jgo_")
scopes := apitoken.Scopes{{Scope: "items:read", Description: "List your items"}}

// The check in front of /api/v1. It never reads the session cookie.
tokens := apitoken.NewAuth(prefix, "myapp", db)
router.HandleFunc("/api/v1/items", tokens.Require("items:read", listItems)).Methods("GET")

// The endpoints signed-in people create and revoke tokens with.
handlers := apitoken.NewHandlers(prefix, scopes, db, db)
router.HandleFunc("/api/tokens", session.RequireAuth(handlers.CreateHandler)).Methods("POST")
```

- A token is the prefix, 32 random bytes in base62 and a CRC32 checksum, so a typo
  is refused without a database lookup. Only its SHA-256 is stored.
- Each token may make 60 requests a minute.
- A handler behind `Require` finds the token's owner with `auth.GetUserFromContext`
  and the token with `apitoken.TokenFromContext`.

### `internal/web/middleware`

Common HTTP middleware.

```go
import "github.com/you/myapp/internal/web/middleware"

router.Use(middleware.Logging(logger))    // Request logging with zerolog
router.Use(middleware.Metrics())          // Prometheus metrics
router.Use(middleware.Recovery())         // Panic recovery
router.Use(middleware.NoFrames())         // Keep pages out of other sites' frames
router.Use(middleware.CORS(nil))          // CORS (nil = permissive defaults)
```

### `internal/web/clientip`

The address of the client behind a reverse proxy. `X-Forwarded-For` is read only
when the peer is a trusted proxy, and from the right, the end a proxy appends to.
`X-Real-IP` is never read. Audit records use it.

```go
import "github.com/you/myapp/internal/web/clientip"

resolver, err := clientip.NewClientIP(config.TrustedProxies) // empty means loopback
router.Use(resolver.Middleware)                              // resolve once per request

ip := clientip.FromRequest(r) // in a handler; the peer address if the middleware didn't run
```

### `internal/web/database`

SQLite helpers with WAL mode and migrations.

```go
import "github.com/you/myapp/internal/web/database"

//go:embed sql/schema.sql
var schema string

db, _ := database.New("app.db", schema)
defer db.Close()

// Once the database holds data you can't drop, pass the squibble update rules
// that take an older schema to the current one, oldest first:
//   database.New("app.db", schema, updates...)

// Transactions
db.WithTx(ctx, func(tx *sqlx.Tx) error {
    // ...
    return nil
})
```

### `internal/web/tasks`

Asynq task queue wrappers.

```go
import "github.com/you/myapp/internal/web/tasks"

// Client (enqueue tasks): NewClient(redisAddr, redisPassword, redisDB)
client := tasks.NewClient("localhost:6379", "", 0)
defer client.Close()
client.Enqueue("email:send", payload) // returns (*asynq.TaskInfo, error)

// Server (process tasks)
cfg := tasks.DefaultServerConfig("localhost:6379", "", 0)
server := tasks.NewServer(cfg)
server.HandleFunc("email:send", handleSendEmail)
server.Run() // blocks until shutdown
```

### `internal/web/types`

Common types used across packages.

```go
import "github.com/you/myapp/internal/web/types"

// Core types
// types.User, types.OIDCClaims, types.OIDCConfig
// types.AdminModeState, types.ImpersonationState

// Audit logging
// types.AuditLog, types.AuditLogFilter

// Admin API
// types.UserStats, types.AuditLogStats
// types.UpdateUserRequest, types.HealthResponse
```

## Frontend Components

Scaffolded projects include a complete React frontend with:

- **Contexts**: `AuthContext`, `AdminContext`, `BreadcrumbContext`
- **Components**: `ProtectedRoute`, `Layout`, `AdminGuard`, `AdminModeToggle`, `ImpersonationBanner`, `AuditLogDetailModal`
- **Admin pages**: `admin/Users` (user management with sorting/pagination), `admin/AuditLogs` (filterable logs with CSV export)
- **UI components**: Button, Card, Dialog, Table, Badge, Select, Input, Tooltip, etc. (shadcn/ui)
- **Utilities**: `ApiClient` for backend communication, `cn()` for class names

### Example App.tsx

```tsx
import { Routes, Route } from 'react-router-dom'
import { AuthProvider } from './contexts/AuthContext'
import { AdminProvider } from './contexts/AdminContext'
import { ProtectedRoute } from './components/ProtectedRoute'
import Layout from './components/Layout'

export default function App() {
  return (
    <AuthProvider>
      <AdminProvider>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/" element={<ProtectedRoute><Layout /></ProtectedRoute>}>
            <Route index element={<Home />} />
          </Route>
        </Routes>
      </AdminProvider>
    </AuthProvider>
  )
}
```

## Configuration

Example `config.yml`:

```yaml
listen_addr: ":8080"
advertise_url: "http://localhost:8080"
admin_mode_timeout: 30m

# Proxies allowed to say who the client is, in X-Forwarded-For.
trusted_proxies:
  - 127.0.0.0/8
  - ::1/128

database:
  path: "myapp.db"

session:
  cookie_name: "myapp_session"
  cookie_expiry: 24h
  authentication_key: "32-byte-key-for-authentication!!"  # exactly 32 bytes
  encryption_key: "32-byte-key-for-encryption-here"      # exactly 32 bytes

oidc:
  issuer: "https://login.microsoftonline.com/{tenant}/v2.0"
  client_id: "your-client-id"
  client_secret: "your-client-secret"
  scopes:
    - openid
    - profile
    - email

# API tokens start with this and an underscore: jgo_...
api:
  token_prefix: "jgo"

# Background tasks (opt-in). When enabled, the app connects to Redis and the
# `worker` command processes queued jobs.
tasks:
  enabled: false

redis:
  addr: "localhost:6379"

logging:
  level: info
  format: text
```

Generate secure keys:

```bash
openssl rand -hex 16  # generates 32-character hex string
```

## API Endpoints

Every scaffolded project comes with these endpoints pre-wired:

| Endpoint | Method | Auth | Description |
|---|---|---|---|
| `/api/health` | GET | None | Health check with database status |
| `/api/auth/login` | GET | None | Initiates OIDC login flow |
| `/api/auth/logout` | POST | None | Destroys session |
| `/api/auth/session` | GET | None | Returns current session info |
| `/api/admin/mode/status` | GET | Auth | Admin mode status |
| `/api/admin/mode/enable` | POST | Admin | Enable admin mode (with reason) |
| `/api/admin/mode/disable` | POST | Admin | Disable admin mode |
| `/api/admin/impersonate/start` | POST | Admin Mode | Start impersonating a user |
| `/api/admin/impersonate/stop` | POST | Auth | Stop impersonation |
| `/api/admin/impersonate/status` | GET | Auth | Impersonation status |
| `/api/admin/users` | GET | Admin Mode | List users (with search) |
| `/api/admin/users/stats` | GET | Admin Mode | User statistics |
| `/api/admin/users/{id}` | GET | Admin Mode | Get user details |
| `/api/admin/users/{id}` | PATCH | Admin Mode | Update user (admin flag, active status) |
| `/api/admin/audit-logs` | GET | Admin Mode | List audit logs (with filtering/pagination) |
| `/api/admin/audit-logs/stats` | GET | Admin Mode | Audit log statistics |
| `/api/admin/tasks/dummy` | POST | Admin Mode | Enqueue the example background task |
| `/api/tokens` | GET | Auth | The caller's own API tokens |
| `/api/tokens` | POST | Auth | Create an API token (shown once) |
| `/api/tokens/scopes` | GET | Auth | The scopes a token can have |
| `/api/tokens/{id}` | DELETE | Auth | Revoke one of the caller's tokens |
| `/api/admin/tokens` | GET | Admin Mode | Everyone's API tokens |
| `/api/admin/tokens/{id}` | DELETE | Admin Mode | Revoke anyone's token |
| `/api/admin/service-accounts` | GET | Admin Mode | List service accounts |
| `/api/admin/service-accounts` | POST | Admin Mode | Create a service account |
| `/api/admin/service-accounts/{id}` | DELETE | Admin Mode | Disable a service account and its tokens |
| `/api/admin/service-accounts/{id}/tokens` | POST | Admin Mode | Issue a token for a service account |
| `/api/v1/me` | GET | API token (`profile:read`) | Who the token acts as |
| `/api/v1/openapi.yaml`, `/api/v1/openapi.json` | GET | None | The API's description |

"Auth" is a signed-in session. Routes under `/api/v1` take an API token and never
the session; every other route takes the session and never a token.

## Testing

The repo uses [`just`](https://github.com/casey/just) for common tasks:

```bash
just test              # unit tests (go test -short)
just test-integration  # full integration suite (needs Node; Chrome/Redis optional)
just smoke             # containerized end-to-end smoke test (Docker)
```

Under the hood:

```bash
# Unit tests only (skips integration)
go test ./... -short

# Integration suite (scaffolds a project, builds it, runs serve + worker).
# Browser tests skip without Chrome; the worker test skips without Redis
# (set REDIS_ADDR to point at one).
go test ./integration/... -v

# Fully hermetic run in Docker (Go + Node + headless Chromium + Redis)
just smoke
```

The scaffolded frontend ships with [Vitest](https://vitest.dev) tests; run them in
a generated project with `just test` (or `npm test` in `frontend/`).

### Test Coverage

- **API Tests**: Session management, OIDC flow (verified authenticated), protected endpoints, logout, health endpoint, `make-admin`, `?next=` after login, security headers, client address in the audit log, the API token lifecycle, the served API description, the service account lifecycle
- **Browser Tests**: Real headless-Chrome login flow, asserting an authenticated session
- **Scaffolding Tests**: Project structure, module path handling, frontend deps/imports, full build with no dependency on juango, the copied frame's own tests, frontend Vitest run, mock OIDC end-to-end
- **Background Tasks**: Worker processes an enqueued task (against Redis)
- **Smoke (CI + local)**: The whole path in one container — scaffold → build → serve → worker

## Building for Production

```bash
# Build frontend
cd frontend && npm run build && cd ..

# Build Go binary (embeds frontend)
go build -o myapp ./cmd/myapp

# Run
./myapp serve -c config.yml
```

Or use GoReleaser:

```bash
goreleaser release --snapshot --clean
```

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        Browser                               │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                      Go HTTP Server                          │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐  │
│  │  Middleware │  │    Auth     │  │      Frontend       │  │
│  │  - Logging  │  │  - OIDC     │  │  - Dev: Vite proxy  │  │
│  │  - Metrics  │  │  - Session  │  │  - Prod: Embedded   │  │
│  │  - Recovery │  │  - Admin    │  │                     │  │
│  └─────────────┘  └─────────────┘  └─────────────────────┘  │
│                              │                               │
│                              ▼                               │
│  ┌─────────────────────────────────────────────────────────┐│
│  │                     Your API Handlers                    ││
│  └─────────────────────────────────────────────────────────┘│
└─────────────────────────────────────────────────────────────┘
                              │
              ┌───────────────┼───────────────┐
              ▼               ▼               ▼
        ┌──────────┐   ┌──────────┐   ┌──────────┐
        │  SQLite  │   │  Redis   │   │   OIDC   │
        │   (WAL)  │   │ (tasks)  │   │ Provider │
        └──────────┘   └──────────┘   └──────────┘
```

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

MIT License - see [LICENSE](LICENSE) for details.

---

Built with Claude and caffeine.
