# ecwl-mcp-gateway documentation

`ecwl-mcp-gateway` is a Go service that exposes product search over the
[Model Context Protocol](https://modelcontextprotocol.io) (MCP). It lets any
MCP-compatible client (Claude Desktop, Cursor, the MCP Inspector, a custom
agent, etc.) call a `search_products` tool with a free-text query — e.g.
*"Celulares Samsung"* — and get back a structured list of matching
products from the ecwl search backend.

The service is built with a hexagonal (ports & adapters) architecture in Go,
runs the MCP server over the Streamable HTTP transport, and wraps every
outbound call to the search API with retries and a circuit breaker.

## Where to start

| Doc | What it covers |
|---|---|
| [architecture.md](./architecture.md) | Package layout, hexagonal architecture, request flow, resilience layers |
| [configuration.md](./configuration.md) | Every environment variable, its default, and what it controls |
| [mcp-protocol.md](./mcp-protocol.md) | The `search_products` MCP tool: schema, request/response format, how to test it |
| [development.md](./development.md) | Running locally, testing, linting, Docker build, CI/CD pipeline |

## 30-second overview

```
MCP Client (Claude, Cursor, MCP Inspector, ...)
        │  Streamable HTTP (POST/GET/DELETE /mcp)
        ▼
cmd/api  →  internal/adapters/input/mcp (search_products tool)
        │
        ▼
core/services/search (business logic, tenant/pagination defaults)
        │
        ▼
internal/adapters/output/search  →  resilient HTTP client (retries + circuit breaker)
        │
        ▼
ecwl Search API
```

Quick start:

```bash
# Edit cmd/api/main/.env with your SEARCH_API_BASE_URL / SEARCH_API_KEY (see configuration.md)
go run ./cmd/api/main
# MCP server now listening on http://localhost:8080/mcp (see configuration.md)
```

See [development.md](./development.md) for the full local setup, and
[mcp-protocol.md](./mcp-protocol.md) for how to exercise the server with the
MCP Inspector CLI.
