# Architecture

`ecwl-mcp-gateway` follows a hexagonal (ports & adapters) architecture: the
`core` package owns the business logic and is completely unaware of MCP,
HTTP, or any specific search backend. Everything else — the MCP server, the
HTTP client that talks to the search API, configuration loading — lives in
"adapters" that plug into the core through explicit interfaces (ports).

```
                         ┌─────────────────────────────────────────┐
                         │            input adapters                │
                         │                                           │
  MCP client ───────────▶│  internal/adapters/input/mcp             │
  (Streamable HTTP)      │  (search_products tool)                  │
                         │                                           │
  Load balancer ────────▶│  internal/adapters/input/health          │
  (GET /health)          │                                           │
                         └───────────────────┬───────────────────────┘
                                              │ implements
                                              ▼ core/ports/input/search.SearchService
                         ┌───────────────────────────────────────────┐
                         │                  core                     │
                         │                                           │
                         │  core/services/search  (business logic)   │
                         │  core/domain/search    (domain types)     │
                         │  core/ports/{input,output}/search         │
                         │                                           │
                         └───────────────────┬───────────────────────┘
                                              │ depends on
                                              ▼ core/ports/output/search.ProductCatalog
                         ┌───────────────────────────────────────────┐
                         │            output adapters                │
                         │                                           │
                         │  internal/adapters/output/search          │
                         │  (SearchClient → ecwl Search API)         │
                         │                                           │
                         └───────────────────────────────────────────┘
```

Dependencies always point inward: adapters depend on core interfaces, never
the other way around. This means the search backend, the transport protocol
(MCP today), or the web framework (Echo) can all be swapped without touching
`core`.

## Package layout

| Package | Role |
|---|---|
| `cmd/api/main` | Process entrypoint: loads config, builds the container, starts/stops the HTTP server |
| `cmd/api/container` | Composition root — wires every adapter and service together (see [Dependency injection](#dependency-injection-cmdapicontainer)) |
| `cmd/api/routers` | Registers HTTP routes (`/health`, the MCP transport) on the Echo router and applies middleware |
| `core/domain/search` | Plain domain types (`SearchCommand`, `CatalogProduct`) and sentinel errors — no framework dependencies |
| `core/ports/input/search` | The `SearchService` interface input adapters depend on |
| `core/ports/output/search` | The `ProductCatalog` interface output adapters implement |
| `core/services/search` | The actual business logic: builds/validates the search command, resolves the default tenant, delegates to `ProductCatalog`, logs outcomes |
| `internal/adapters/input/http/mcp` | MCP input adapter: registers the `search_products` tool, maps the MCP wire format to/from the domain | 
| `internal/adapters/input/http/mcp/dto` | Wire-level request/response shapes for MCP tools (kept separate from `core/domain` so the MCP schema can evolve independently) |
| `internal/adapters/input/http/health` | `GET /health` liveness endpoint |
| `internal/adapters/output/search` | Output adapter that calls the ecwl Search API and maps API responses into domain `CatalogProduct`s |
| `internal/config` | Loads and validates all configuration from environment variables (see [configuration.md](./configuration.md)) |
| `pkg/mcp` | Thin, reusable wrapper around the official [`modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk) — generic tool/prompt/resource registration plus HTTP, SSE and stdio transport helpers |
| `pkg/httpclient` | `HttpResilientClient`: wraps an `*http.Client` with a circuit breaker and New Relic instrumentation for every outbound call |
| `pkg/httpretry` | The `CheckRetry` policy used by the retryable HTTP client (idempotent-aware status/transport-error retries) |
| `pkg/middleware` | Echo middleware: CORS, health-aware request logging, New Relic instrumentation |
| `pkg/logger` | Structured `slog` logger construction, optionally forwarding logs to New Relic |
| `pkg/metrics` | New Relic custom metrics/events helpers (circuit breaker state changes, outbound HTTP segments) |

## Request flow: `search_products`

1. An MCP client sends a `tools/call` request for `search_products` to the
   Streamable HTTP endpoint (`POST {MCP_PATH}`, default `/mcp`).
2. Echo routes the request to `mcpinput.Handler.HTTPHandler()`
   (`cmd/api/routers/routers.go`), which delegates to the MCP Go SDK's
   Streamable HTTP handler wrapped by `pkg/mcp`.
3. The SDK unmarshals the tool arguments into `dto.SearchProductsInput`,
   validates the JSON schema (inferred from the struct's `jsonschema` tags),
   and invokes `Handler.searchProducts`
   (`internal/adapters/input/http/mcp/handler.go`).
4. `searchProducts` trims/validates the query, applies gateway-level
   defaults for `tenant_id` (from `MCP.Tenant`, sourced from
   `SEARCH_DEFAULT_TENANT_ID`), `num_results` (10) and `page` (1) when the
   client omits them, and builds a `domain.SearchCommand`.
5. It calls `core/services/search.SearchService.SearchProducts`, which logs
   the request, re-applies the default tenant as a defensive fallback if
   still empty, and delegates to the `ProductCatalog` output port.
6. `internal/adapters/output/search.SearchClient` (the `ProductCatalog`
   implementation) builds the ecwl Search API request, executes it through
   the resilient HTTP client (see below), and maps each hit into a
   `domain.CatalogProduct`. If the API returns zero hits, it returns
   `domain.ErrNoProductsFound`.
7. The handler maps the resulting products into `dto.Product`/
   `dto.SearchProductsOutput` and returns them; `pkg/mcp.RegisterTool`'s
   generic wrapper marshals that into the MCP `CallToolResult` (see
   [mcp-protocol.md](./mcp-protocol.md) for the exact wire format).

## Resilience: HTTP client → circuit breaker → New Relic

Every outbound call to the search API goes through three layers, all wired
in `cmd/api/container/container.go`:

1. **Retryable transport** (`hashicorp/go-retryablehttp`, configured in
   `newRetryableHTTPClient`): retries on 5xx/408 responses and on transient
   transport errors, using the policy in `pkg/httpretry.CheckRetry`
   (idempotent-aware — POST/PATCH are not retried on transport errors to
   avoid duplicate side effects). Backed by connection pooling settings from
   `HttpClientConfig`.
2. **Circuit breaker** (`sony/gobreaker`, configured in `newCircuitBreaker`):
   trips open once the failure ratio over a rolling window of requests
   exceeds `CIRCUIT_BREAKER_FAILURE_RATIO`, short-circuiting further calls
   until `CIRCUIT_BREAKER_TIMEOUT_SECONDS` elapses. State transitions are
   logged and reported to New Relic via `pkg/metrics.RecordCircuitBreakerStateChange`.
3. **`pkg/httpclient.HttpResilientClient`**: the façade the output adapter
   actually calls (`ExecuteRequest`). It builds the request, applies the
   circuit breaker around the call, times the outbound segment for New
   Relic, and unmarshals JSON responses.

## Dependency injection (`cmd/api/container`)

`container.Build` is the composition root. In order, it:

1. Initializes New Relic (skipped entirely if `NEW_RELIC_LICENSE_KEY` is
   empty) and a structured JSON logger.
2. Builds the resilient HTTP client, the circuit breaker, and the
   `SearchClient` output adapter.
3. Builds `core/services/search.SearchService` around that output adapter.
4. Builds the MCP input adapter (`mcpinput.NewHandler`), registering the
   `search_products` tool.
5. Builds the Echo router (`routers.NewRouter`) and mounts `/health` and the
   MCP transport handler.

`cmd/api/main/main.go` only loads config, calls `container.Build`, starts
the Echo server, and handles graceful shutdown on `SIGINT`/`SIGTERM`.

## Extending the MCP server

`pkg/mcp.Server` is a generic, reusable wrapper over the official SDK, not
tied to search. To add a new tool to this gateway:

1. Define its input/output DTOs under `internal/adapters/input/mcp/dto`.
2. Implement the handler function (`func(ctx, In) (Out, error)`) on
   `mcpinput.Handler` (or a new adapter package, if it belongs to a
   different bounded context).
3. Register it in `NewHandler` with `pkgmcp.RegisterTool(h.server, name,
   description, handler)` — the wrapper takes care of JSON schema inference,
   marshaling/unmarshaling, and error propagation.

`pkg/mcp` also exposes `RegisterPrompt`, `RegisterResource`,
`RegisterResourceTemplate`, and `ToSSEHandler`/`RunStdio` for transports
other than Streamable HTTP, in case future tools need them.
