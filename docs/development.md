# Development

## Prerequisites

- Go (see `go.mod` for the exact toolchain version — currently `1.26.4`).
- Access to the private `github.com/ittidigital/*` Go modules (the project
  depends on `github.com/ittidigital/golang-lib-observability`). Either:
  - configure `GOPRIVATE=github.com/ittidigital/*` plus a Git credential
    helper / SSH key with access to those repos, or
  - use a GitHub token: `git config --global --add
    url."https://x-access-token:${GH_ACCESS_TOKEN}@github.com/".insteadOf
    "https://github.com/"` (this is exactly what CI and the Dockerfile do).
- Docker, if you want to build/run the production image locally.

## Running locally

```bash
# From the repo root
go run ./cmd/api/main
```

Configuration is loaded from environment variables, with
[`cmd/api/main/.env`](../cmd/api/main/.env) auto-loaded as a convenience for
local development (see [configuration.md](./configuration.md) for every
variable). At minimum, set:

```bash
SEARCH_API_BASE_URL=<ecwl search API base URL>
SEARCH_API_KEY=<ecwl search API key>
```

By default the server listens on `http://localhost:8080` (per the committed
`.env`) with:

- `GET /health` — liveness probe, returns `{"status":"ok","version":"..."}`.
- `ANY /mcp` — the MCP Streamable HTTP transport (see
  [mcp-protocol.md](./mcp-protocol.md)).

## Testing

```bash
# Run everything
go test ./...

# With coverage
go test ./... -cover

# A single package, verbose
go test ./core/services/search/... -v -cover
```

Notes:

- Tests avoid real network/New Relic calls: New Relic-dependent code paths
  are nil-safe and tests either pass `nil` apps or use
  `newrelic/integrationsupport.NewBasicTestApp()` for New Relic-specific
  assertions (e.g. `pkg/metrics`, `cmd/api/container`).
- `internal/config` tests isolate themselves from the host environment by
  explicitly clearing/restoring every config-related env var — see
  `clearEnv` in `internal/config/config_test.go`.

CI runs tests with [`gotestsum`](https://github.com/gotestyourself/gotestsum)
and produces a coverage profile across the whole module:

```bash
gotestsum --format standard-verbose --jsonfile report.json -- \
  -shuffle=on -cover -coverprofile=coverage.out -coverpkg=./... ./...
```

## Linting

CI runs [`golangci-lint`](https://golangci-lint.run/) v2.12.1 on every pull
request:

```bash
golangci-lint run --timeout 3m
```

## Building

```bash
go build -o ecwl-mcp-gateway ./cmd/api/main
```

The production Docker image ([`Dockerfile`](../Dockerfile)) does more than a
plain build:

1. Builds the module in a `golang:1.26.2-alpine3.22` stage, optionally using
   a `GH_ACCESS_TOKEN` secret to fetch the private `ittidigital` modules.
2. Generates Swagger docs via `swag init` (bundled into the runtime image
   under `./swagger`).
3. Stamps the build version into the health handler via
   `-ldflags -X ...serviceVersion=${VERSION}`.
4. Copies the resulting static binary into a minimal `alpine:3.22` runtime
   image, running as a non-root user, with a container `HEALTHCHECK` against
   `GET /health`.

```bash
docker build -t ecwl-mcp-gateway --secret id=GH_ACCESS_TOKEN,env=GH_ACCESS_TOKEN .
docker run --rm -p 8080:8080 --env-file cmd/api/main/.env ecwl-mcp-gateway
```

## CI/CD pipeline

Defined in [`.github/workflows/ci-cd.yml`](../.github/workflows/ci-cd.yml).

| Job | Trigger | What it does |
|---|---|---|
| `GolangciLintCheck` | pull requests | Runs golangci-lint |
| `UnitTests` | pull requests | Runs the full test suite with coverage, uploads `coverage.out`/`report.json` as artifacts |
| `SonarCloudCheck` | pull requests (same-repo only) | Downloads the coverage artifact, runs SonarCloud analysis and enforces the quality gate |
| `build` | pushes to `main`/`develop`/`fix/**`/`feature/**`/`release/**` | Builds the Docker image and pushes it as a deployable asset via Nullplatform |

## Project layout cheat sheet

See [architecture.md](./architecture.md) for the full breakdown; the short
version:

```
cmd/api/            entrypoint, DI container, HTTP routing
core/                domain types, ports (interfaces), business logic
internal/adapters/   input adapters (MCP, health) and output adapters (search API client)
internal/config/     environment-variable configuration
pkg/                 reusable, framework-adjacent building blocks (MCP SDK
                     wrapper, resilient HTTP client, retry policy,
                     middleware, logger, metrics)
```
