# ecwl-mcp-gateway

A Go service that exposes product search over the
[Model Context Protocol](https://modelcontextprotocol.io) (MCP), built with a
hexagonal architecture. MCP clients call a `search_products` tool with a
free-text query and get back matching products from the ecwl search backend.

```bash
go run ./cmd/api/main
```

📚 Full documentation: [docs/README.md](./docs/README.md) — architecture,
configuration reference, the MCP protocol/tool contract, and the local
dev/testing/CI workflow.