# GoIgniter

GoIgniter is a standalone web framework that adopts the architecture, ease of use, and MVC patterns of CodeIgniter 4, but is built entirely in Go (prioritizing the standard library `net/http` and `html/template`).

Unified HTML guide for GoIgniter, database, and Shield is available at
[docs/index.html](./docs/index.html).

## Folder Structure

```
GoIgniter/
├── app/
│   ├── Config/
│   │   └── Routes.go
│   ├── Controllers/
│   │   └── HomeController.go
│   ├── Models/
│   │   └── UserModel.go
│   └── Views/
│       └── welcome.html
├── system/
│   ├── app.go
│   ├── controller.go
│   ├── database.go
│   ├── env.go
│   ├── extras.go
│   ├── filter.go
│   └── router.go
├── public/
│   └── app.css
├── main.go
├── go.mod
└── .env
```

## Installation

```bash
git clone https://github.com/coijiryuna/GoIgniter
cd GoIgniter
go mod tidy
```

## Running the Application

```bash
go run main.go
```

Access in browser: `http://localhost:8080/`

### Live Reload (Development)

Install [air](https://github.com/air-verse/air) for automatic rebuild and restart on file changes:

```bash
go install github.com/air-verse/air@latest
air
```

Configuration is in `.air.toml`. Templates and static files are watched; Go files trigger rebuild.

## CLI: Creating a New Controller

```bash
go run main.go make:controller ControllerName
```

New controller file will be created automatically in `app/Controllers/ControllerName.go`.

Other CLI commands:

```bash
go run main.go make:entity Product
go run main.go make:model Product
go run main.go make:migration create_products
go run main.go make:seeder UserSeeder
go run main.go make:filter AuditFilter
go run main.go make:command SyncCommand
go run main.go routes
go run main.go config:validate
go run main.go migrate
go run main.go migrate:rollback
go run main.go db:seed
go run main.go db:seed UserSeeder
```

SQL seeders are stored in `database/seeders/`. `db:seed` runs all `.sql` files in order; optional seeder name limits execution to one file. Seeders are not tracked as having been run, so they can be executed repeatedly: make seed operations idempotent (e.g., with unique keys and upserts).

`routes` displays method, path, and name of all registered routes. `config:validate` loads and validates all environment configuration without starting the server. Filter and command generators reject invalid names or existing files.

## Localization/i18n

`system.NewTranslator(fallback)` creates a thread-safe key-based translator. Register messages with `Add(locale, messages)`, then read with `T(locale, key, args...)`. Locales like `id-ID` are normalized to `id`; missing keys use fallback, then return the key.

Migration runner supports generic SQL files and per-driver variants. `MigrationName.postgres.sql` is selected for PostgreSQL if available; otherwise, runner uses `MigrationName.sql`. PostgreSQL rollback can use `MigrationName.down.postgres.sql`, with fallback to `MigrationName.down.sql`. Migrations `001` and `002` provide PostgreSQL-specific SQL; avatar migration `003` uses the same SQL for MySQL and PostgreSQL. On PostgreSQL, `updated_at` does not get MySQL's automatic behavior; application endpoints that modify users set the timestamp explicitly.

Application error handler recovers panics in HTTP handlers, logs stack trace with request ID to logger, and uses generic response in production. Set `CI_ENVIRONMENT=development` to include diagnostics on local error pages/API; do not use development mode in production. 404/405 errors use the same renderer, with HTML for browsers and JSON for clients requesting JSON.

In development mode, debug toolbar is injected into successful HTML responses up to 2 MiB. Toolbar displays route, filter, request ID, duration, process heap, and database query timing without SQL parameters. To record queries, use request-scoped handle via `DefaultDBContext(request.Context())` or `db.WithContext(request.Context())`. Toolbar is not active outside debug mode and not injected into streaming responses.

## Configuration (.env)

When the application runs from the project root, the loader in `app/Config` loads active configuration from `.env`. `.env.example` serves only as a reference and is not read by the application. Environment variables already set in the process/OS take priority over values in `.env` file.

### Application Configuration Structure

Application settings are grouped in `app/Config`:

```
app/Config/
├── Config.go     # .env loading, environment override, and config composition
├── Server.go
├── Database.go
├── Session.go
├── Security.go
├── Cache.go
└── Routes.go
```

`main.go` loads configuration once at startup, then passes typed options to `system` API. The `system` package provides generic behavior and options, not a place to store application-specific values. To add new settings that still use available capabilities:

1. Add field and parser in the relevant `app/Config` file.
2. Include the result in `Config` and `LoadFromEnvironment()` in `app/Config/Config.go`.
3. Add validation/default tests and document the key in `.env.example`.

Modify `system` only once if the new feature genuinely requires new framework API/capability; application values and subsequent `.env` mapping remain managed in `app/Config`.

Example using cache from application configuration:

```go
cfg, err := config.Load()
if err != nil {
    return err
}
appCache, err := cfg.Cache.New()
if err != nil {
    return err
}
defer appCache.Close()
```

When using `DefaultDB`, attach the pool mapped from configuration before controllers access it:

```go
if cfg.Database.Configured {
    if err := system.ConfigureDefaultDatabase(cfg.Database.Options); err != nil {
        return err
    }
}
```

Database configuration reads keys 
```key
database.default.DBDriver, 
database.default.hostname, 
database.default.database, 
database.default.username, 
database.default.password, 
database.default.port
```
from `.env`. These keys take priority; `DB_DRIVER` and `DB_SOURCE` are only used when CI4-style database configuration is incomplete. The application does not use hardcoded default database credentials.

`app.baseURL` determines the listen address if the URL includes a port. Use `APP_ADDR` to explicitly override the listen address, e.g. `:8080`. Set `CI_ENVIRONMENT=production` to cache parsed template results; development mode (default) re-reads templates on every request. Database pool, session lifetime, rate limit, and server timeout can be configured via `.env` keys 
```key
database.default.max_open_conns, 
database.default.max_idle_conns, 
database.default.conn_max_lifetime_seconds, 
session.expiration, session.cookie_secure, 
security.rate_limit_login, 
security.rate_limit_register, 
security.rate_limit_window_seconds, 
security.rate_limit_avatar, 
server.*_timeout_seconds. 
server.shutdown_timeout_seconds 
```
limits time to complete active requests when the process receives SIGINT or SIGTERM. Each request produces a structured JSON log to stdout including server-generated request ID, method, path without query string, status, byte count, and duration. Request ID is also available in response header `X-Request-ID`. Optional Redis session uses
```
 session.driver=Redis, 
 session.redis_addr, 
 session.redis_password, 
 session.redis_db, 
 session.redis_prefix
 ```
 
 With `session.driver = Memory` in active `.env`, memory backend is still used. To share rate limit and login cooldown across instances, set `security.shared_state=Redis`; Memory backend remains default. Security store uses the same Redis connection configuration (`session.redis_addr`, `session.redis_password`, `session.redis_db`) with optional prefix `security.redis_prefix`. If the selected Redis is unavailable, startup or related request fails explicitly; protection is not silently downgraded to memory. Cache uses `cache.driver=Memory` by default; choose `Redis` for shared cache with keys `cache.redis_addr`, `cache.redis_password`, `cache.redis_db`, and `cache.redis_prefix` (address/password/database fall back to `session.redis_*` configuration). For applications, create cache with `cfg.Cache.New()` so backend selection comes from typed configuration. `system.NewCacheFromEnv()` is retained only for compatibility with older callers. Cache values are serialized as JSON, TTL must be positive, and operations report backend/serialization errors.

Profile avatar is available at `/profile`; JPEG/PNG uploads up to 5 MiB are stored outside `public/` (default `writable/uploads/avatars`), limited to 4096x4096 dimensions, and served through an authenticated route. Run `go run main.go migrate` to add the `avatar_filename` column before using this feature; storage directory can be changed via `security.avatar_upload_dir`.

GET/HEAD endpoints `/healthz` report process liveness and `/readyz` runs registered readiness checks on `App`. Main entrypoint automatically checks database if database driver configuration is available; failure returns HTTP 503 with generic body. Checks are limited by `server.readiness_check_timeout_seconds` (default 2 seconds). Simple Prometheus metrics at `/metrics` are not active by default; enable with `server.metrics_enabled=true`. Metrics only use method/status labels (no path or user data). Restrict metrics endpoint access via firewall or reverse proxy in production.

## Routing

Register routes in `app/Config/Routes.go`:

```go
func Routes(router *system.Router) {
    home := &controllers.HomeController{}
    router.Get("/", func(base *system.BaseController) {
        home.BaseController = *base
        home.Index()
    })
    router.Post("/users", func(base *system.BaseController) {
        _ = base.JSON(201, map[string]string{"message": "User created"})
    }, "auth")
}
```

## Controller

```go
type HomeController struct {
    system.BaseController
}

func (h *HomeController) Index() {
    data := struct {
        Title   string
        Message string
    }{Title: "Welcome", Message: "GoIgniter is running."}
    _ = h.RenderView("welcome.html", data)
}
```

## Database & Query Builder

```go
db, _ := system.Open("mysql", "user:pass@tcp(127.0.0.1:3306)/dbname")
rows, _ := db.Table("users").Where("id", 1).Get()
db.Table("users").Insert(map[string]any{"name": "Budi", "email": "budi@example.com"})
```

Currently registered drivers: MySQL (`github.com/go-sql-driver/mysql`) and PostgreSQL (`github.com/lib/pq`). Query Builder and migration runner select placeholders and migration SQL based on driver.

## Filters / Middleware

`app/Config/Filters.go` serves like CI4 Filters configuration: `Aliases` registers filter names that can be used by routes, while `GlobalBefore` and `GlobalAfter` determine filters applied to all routes in their respective phases. Built-in filters include `auth`, `csrf`, `security-headers`, and rate limit. Add alias in `DefaultFilters` to register new application filters. Routes still reference aliases, e.g. `router.Post("/users", handler, "auth")`.

CORS is registered as a global filter if `security.cors_origins` is set. Use explicit origins, especially when credentials are enabled. CSP can be changed via `security.content_security_policy`. Avatar policy (size, dimensions, pixel count, and allowed JPEG/PNG MIME) is configured via `security.avatar_*`; multipart body limit must be larger than avatar size limit. Register `security.trusted_proxies` as a CIDR list only for proxies you control.

CSRF validates state-changing requests like POST, PUT, PATCH, and DELETE. Server-side session supports expiry and session ID rotation on login.

## Additional Features

- **Entity Classes**: `system.BaseEntity` — Fill, Hydrate, Get, Set, ToMap, and change tracking
- **Model Classes**: `system.BaseModel` — Find, FindAll, Save, Update, and Delete
- **Migration CLI**: `migrate`, `migrate:rollback`, and `make:migration`
- **CSRF**: token filter for POST/PUT/PATCH/DELETE requests
- **Session**: server-side session with expiry and session ID rotation on login
- **Session backend**: Memory default, Redis optional via `.env`
- **Rate limiting**: request limits for login, registration, and avatar upload per IP
- **Account cooldown**: temporary block on failed login attempts; Memory default, Redis can be shared across instances
- **Security headers**: CSP, frame protection, nosniff, HSTS on HTTPS
- **DB pool**: centralized configurable connection pool via `.env`
- **Template rendering**: cache parsed template results only in production
- **HTTP operations**: JSON log per request, server-side request ID, status/latency/bytes, and graceful shutdown on SIGINT/SIGTERM
- **Health and metrics**: `/healthz`, `/readyz`, readiness checks, and opt-in Prometheus endpoint
- **Routing**: PATCH/HEAD/OPTIONS, named routes, URL generation, automatic OPTIONS, and 405 with `Allow` header
- **Query Builder**: transactions, INNER/LEFT JOIN, pagination max 1000 rows, placeholders and quoting per MySQL/PostgreSQL
- **Entity CRUD**: model can hydrate entity and update only changed fields via `Fill`/`Set`
- **Template composition**: layout, view, and named partials with traversal/symlink validation
- **Storage abstraction**: `UploadStorage` interface and private local backend with random filename
- **Testing**: in-process HTTP test client, opt-in database integration tests, and router/template/pool benchmarks
- **Migration safety**: migration and rollback use transactions (note MySQL DDL limitations)
- **Validation**: `system.NewValidator().ValidateRequest(...)` for URL-encoded form, multipart, and JSON (1 MiB body limit); `Result()` provides consistent messages in `form` and `fields` format. Supports Required, Email, MinLen/MaxLen, MinBytes/MaxBytes, In, Numeric, URL, and Matches.
- **Upload helper**: `system.SaveUploadedFile()` — MIME allowlist, size cap, random name, storage outside `public/`
- **Cache**: `cfg.Cache.New()` — typed app configuration with Memory/Redis backend; cache uses JSON, TTL, and explicit errors
- **Security**: `system.NewSecurity(tokenName, headerName, expires)` — CSRF token & security headers

## Shield (Auth, Role & Permission)

Unified HTML guide for GoIgniter, database, and Shield is available at [docs/index.html](./docs/index.html).

Shield features include password/session login, email verification and password reset, groups and permissions, personal access tokens, TOTP MFA, and Google and OIDC login. Run `go run main.go migrate` before enabling features. All Auth/Shield schema—groups, permissions, identity, tokens, and MFA—is in one migration, `migrations/002_create_auth_tables.sql`. This migration does not delete rows or change password hashes in `users` and places existing accounts in the `user` group. Migration has not been run on the active database.

```go
auth := shield.NewService(appConfig.Auth, db)
if err := auth.AddUserToGroup(userID, "admin"); err != nil {
    return err
}
if err := auth.GrantPermissionToUser(userID, "users.edit"); err != nil {
    return err
}

allowed, err := auth.HasPermission(userID, "users.edit")
if err != nil {
    return err
}
groups, err := auth.UserGroups(userID)
if err != nil {
    return err
}
```

Authentication routes are available at `/login`, `/register`, `/logout`, and `/api/me`. `POST /users` requires `users.create` permission. Service also provides `CreateGroup`, `CreatePermission`, `GrantPermissionToGroup`, `RevokePermissionFromGroup`, `GrantPermissionToUser`, `RevokePermissionFromUser`, `AddUserToGroup`, and `RemoveUserFromGroup` for access management by already-authorized application code. Superadmin API for listing/creating groups and permissions as well as grant/revoke is at `/auth/groups`, `/auth/permissions`, `/auth/users/:id/groups`, and `/auth/users/:id/permissions`; group permission changes use `/auth/groups/permissions`. All management routes require a session or access token belonging to a member of the `superadmin` group with `users.edit` permission (access token scope must also include that permission). Password reset and email verification send links via SMTP. Enable `auth.email_verification_required` to require verification; configure `auth.smtp_host`, `auth.smtp_port`, `auth.smtp_from`, and SMTP credentials if the server requires them. Email and OAuth URLs use `app.baseURL`.

Access tokens are created via `POST /auth/tokens` (fields `name`, `scopes`) and only the newly created token value is returned once. Revoke with `POST /auth/tokens/revoke` (field `token`). Send token as `Authorization: Bearer <token>`; `auth` filter accepts session or bearer token, while `session-auth` only accepts browser session.

Users can open `/account/security` for enrollment, authenticator confirmation, viewing one-time recovery codes, or disabling MFA. For MFA, create an AES-256 key with `openssl rand -base64 32`, store it in `auth.mfa_encryption_key`, then set `auth.mfa_enabled=true`. Key must remain available while accounts have active MFA. Enrollment is available via `POST /auth/mfa/enroll` and `POST /auth/mfa/confirm`; store returned recovery codes securely. TOTP verification prevents reuse of codes in the same time-step. Google and generic OIDC are active only if client ID/secret and issuer are configured.

MIT
GoIgniter — documentation project