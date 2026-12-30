# Configuration

All configuration is loaded from environment variables by
[`internal/config/config.go`](../internal/config/config.go) using
[`caarlos0/env`](https://github.com/caarlos0/env). `config.Load()`:

1. Optionally loads a `.env` file from the current working directory via
   [`joho/godotenv`](https://github.com/joho/godotenv) — if the file doesn't
   exist, this is silently ignored (useful in containers where env vars are
   injected directly and no `.env` file is present).
2. Parses environment variables into the `Config` struct, applying the
   `envDefault` for anything not set.
3. Returns a wrapped error if any value can't be parsed into its target type
   (e.g. a non-numeric `HTTP_CLIENT_TIMEOUT`).

> **Explicit-empty vs. unset**: `envDefault` only kicks in when the variable
> is completely absent from the environment. If a `.env` file (or the shell)
> sets a variable to an empty string — e.g. `SKIP_LOGGING_PATHS=` — that
> empty value is used as-is, it does **not** fall back to the default. The
> committed `cmd/api/main/.env` relies on this: see the callout under
> [Application](#application) below.

A ready-to-edit local file lives at [`cmd/api/main/.env`](../cmd/api/main/.env).
Copy/adapt it for your environment; at minimum you'll want to set
`SEARCH_API_BASE_URL` and `SEARCH_API_KEY`.

## Server

| Env var | Default | Description |
|---|---|---|
| `SERVER_PORT` | `8080` | TCP port the Echo HTTP server listens on |
| `SERVER_HOST` | `0.0.0.0` | Interface the server binds to |
| `SSL_ENABLED` | `false` | When `true`, the server starts with TLS (`echo.StartTLS`) instead of plain HTTP |
| `SSL_CERT_FILE` | *(empty)* | Path to the TLS certificate file (required if `SSL_ENABLED=true`) |
| `SSL_KEY_FILE` | *(empty)* | Path to the TLS private key file (required if `SSL_ENABLED=true`) |

## Application

| Env var | Default | Description |
|---|---|---|
| `APP_ENV` | `local` | One of `local`, `development`, `production`. Drives `Config.IsLocal()/IsDevelopment()/IsProduction()` (case-insensitive) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`. Also controls whether `/health` requests are logged (only at `debug`) |
| `APP_NAME` | `ecwl-marketing`\* | Application name reported to logs and New Relic |
| `SKIP_LOGGING_PATHS` | `health` | Comma-separated list of request paths excluded from New Relic instrumentation (`pkg/middleware.NewRelicMiddlewareWithSkip`). Entries are trimmed and normalized to start with `/` by `routers.NewRouter` |

\* The struct tag default is inherited from a previous project name; the
committed `cmd/api/main/.env` overrides it to `ecwl-mcp-gateway`. Always set
`APP_NAME` explicitly per deployment.

> The committed `cmd/api/main/.env` sets `SKIP_LOGGING_PATHS=` (explicit
> empty), which — per the explicit-empty-vs-unset note above — means **no**
> paths are skipped locally, not that it falls back to `health`. This is
> harmless for local dev since `NEW_RELIC_LICENSE_KEY` is also empty there
> (New Relic is fully disabled either way), but set `SKIP_LOGGING_PATHS`
> explicitly in any environment where New Relic is enabled.

## Search (ecwl Search API)

| Env var | Default | Description |
|---|---|---|
| `SEARCH_API_BASE_URL` | *(empty)* | Base URL of the ecwl Search API (**required** — the gateway has nothing to call without it) |
| `SEARCH_API_KEY` | *(empty)* | Sent as the `x-api-key` header on every search request |
| `SEARCH_VARIATION_INDEX` | `VARIATION_INDEX_DEV_ITTI-SHOPS` | Search index name sent as `indexName` in the API request body |
| `SEARCH_DEFAULT_TENANT_ID` | `ITTI-SHOPS` | Tenant sent as the `x-tenant-id` header when the MCP client doesn't supply `tenant_id` in the tool call. Used both as the MCP handler's fallback and as the core service's defensive fallback |

## MCP server

| Env var | Default | Description |
|---|---|---|
| `MCP_SERVER_NAME` | `ecwl-mcp-gateway` | Reported to MCP clients as the server's `Implementation.Name` |
| `MCP_SERVER_VERSION` | `1.0.0` | Reported to MCP clients as the server's `Implementation.Version` |
| `MCP_PATH` | `/mcp` | HTTP path the Streamable HTTP transport is mounted on (`GET`/`POST`/`DELETE` all served from the same path, per the MCP spec) |

See [mcp-protocol.md](./mcp-protocol.md) for what the MCP server actually
exposes.

## New Relic

| Env var | Default | Description |
|---|---|---|
| `NEW_RELIC_APP_NAME` | `ecwl-marketing`\* | Application name shown in New Relic APM |
| `NEW_RELIC_LICENSE_KEY` | *(empty)* | New Relic license key. **Leave empty to fully disable New Relic** — `container.Build` skips agent initialization entirely, and all `pkg/metrics`/`pkg/middleware` New Relic calls are nil-safe |

\* Same caveat as `APP_NAME` above — set this explicitly.

## Circuit breaker (`sony/gobreaker`)

Guards outbound calls to the Search API. See
[architecture.md § Resilience](./architecture.md#resilience-http-client--circuit-breaker--new-relic)
for how it fits together.

| Env var | Default | Description |
|---|---|---|
| `CIRCUIT_BREAKER_MAX_REQUESTS` | `3` | Max requests allowed through while half-open |
| `CIRCUIT_BREAKER_INTERVAL_SECONDS` | `60` | Rolling window (seconds) over which failure counts are tallied while closed |
| `CIRCUIT_BREAKER_TIMEOUT_SECONDS` | `30` | How long the breaker stays open before moving to half-open |
| `CIRCUIT_BREAKER_FAILURE_RATIO` | `0.6` | Failure ratio (0–1) that trips the breaker open once `MinRequests` is reached |
| `CIRCUIT_BREAKER_MIN_REQUESTS` | `5` | Minimum requests in the window before the failure ratio is evaluated (avoids tripping on a handful of early failures) |

## HTTP client (outbound calls)

Applies to the retryable client wrapped by the circuit breaker
(`cmd/api/container.newHTTPClient` / `newRetryableHTTPClient`).

| Env var | Default | Description |
|---|---|---|
| `HTTP_CLIENT_TIMEOUT` | `3` (seconds) | Per-request timeout |
| `HTTP_CLIENT_MAX_IDLE_CONNS` | `100` | Max idle connections across all hosts |
| `HTTP_CLIENT_MAX_IDLE_CONNS_PER_HOST` | `100` | Max idle connections per host |
| `HTTP_CLIENT_IDLE_CONN_TIMEOUT` | `90` (seconds) | How long an idle connection is kept in the pool |
| `HTTP_CLIENT_RETRY_MAX` | `5` | Max retry attempts (`pkg/httpretry.CheckRetry` decides *whether* to retry; this caps *how many times*) |
| `HTTP_CLIENT_RETRY_WAIT_MIN` | `100` (ms) | Minimum backoff between retries |
| `HTTP_CLIENT_RETRY_WAIT_MAX` | `2000` (ms) | Maximum backoff between retries |

## CORS

| Env var | Default | Description |
|---|---|---|
| `CORS_ALLOW_ORIGINS` | `*` | Comma-separated allow-list of origins (whitespace around entries is trimmed; empty entries are dropped). `*` allows all origins |
| `CORS_ALLOW_CREDENTIALS` | `false` | Sets `Access-Control-Allow-Credentials: true` when `true` |
| `CORS_MAX_AGE` | `86400` (seconds) | `Access-Control-Max-Age` sent on preflight responses |

## Helper methods

`internal/config.Config` exposes a few convenience methods used elsewhere in
the codebase instead of comparing strings directly:

- `IsLocal()`, `IsDevelopment()`, `IsProduction()` — case-insensitive checks
  against `APP_ENV`.
- `CORSConfig.CORSAllowOrigins() []string` — splits/trims/filters
  `CORS_ALLOW_ORIGINS` into the slice `pkg/middleware.NewCORSMiddleware`
  expects.
- `SearchConfig.GetSearchDefaultTenantID() string` — accessor used by both
  the container (to configure the MCP handler's fallback tenant) and the
  core search service (defensive fallback).
