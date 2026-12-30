# MCP protocol

The gateway exposes a single MCP tool, `search_products`, over the
[Streamable HTTP transport](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports#streamable-http),
mounted at `MCP_PATH` (default `/mcp`, see [configuration.md](./configuration.md)).
The same path serves `GET` (open/resume the event stream), `POST` (send
JSON-RPC messages) and `DELETE` (terminate the session), per the MCP spec.

Implementation: `internal/adapters/input/mcp/handler.go` registers the tool
against a `pkg/mcp.Server`, a thin wrapper over the official
[`modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk).

## Tool: `search_products`

> Search the product catalog using a free-text query (e.g. "Cell phones
> brand Iphone") and return matching products.

### Input schema

Defined in [`internal/adapters/input/mcp/dto/search.go`](../internal/adapters/input/mcp/dto/search.go)
as `SearchProductsInput`; the JSON schema advertised to clients is inferred
automatically from the struct tags.

| Field | Type | Required | Default (if omitted) | Description |
|---|---|---|---|---|
| `query` | string | **yes** | — | Free-text description of the products to search for, e.g. `"Celulares Samsung"`. Whitespace-only values are rejected with an error |
| `tenant_id` | string | no | the gateway's `SEARCH_DEFAULT_TENANT_ID` | Overrides the tenant this search is scoped to |
| `num_results` | integer | no | `10` | Max results per page. Zero/negative values fall back to the default |
| `page` | integer | no | `1` | 1-indexed page number. Zero/negative values fall back to the default |

Example `tools/call` request body:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "search_products",
    "arguments": {
      "query": "Cell phones brand Iphone",
      "num_results": 5
    }
  }
}
```

### Output schema

`SearchProductsOutput`:

| Field | Type | Description |
|---|---|---|
| `products` | array of `Product` | Matching products (empty array if none found) |
| `count` | integer | `len(products)` |

`Product`:

| Field | Type |
|---|---|
| `id` | string |
| `slug` | string |
| `name` | string |
| `image_url` | string |
| `price` | number |
| `currency` | string |
| `has_stock` | boolean |
| `is_active` | boolean |

### Response format an MCP client actually receives

A tool call result has two parallel representations, both populated by the
SDK from the same `SearchProductsOutput` value returned by the handler:

- **`content`** — a text block (JSON-stringified output) intended for an LLM
  reasoner to read directly.
- **`structuredContent`** — the same data as typed JSON, intended for
  programmatic consumption by the client application.
- **`isError`** — `true` if the handler returned an error (see below);
  clients should treat the call as failed rather than parse `content` as a
  successful result.

Example successful `tools/call` response:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "content": [
      {
        "type": "text",
        "text": "{\"products\":[{\"id\":\"123\",\"slug\":\"iphone-15\",\"name\":\"iPhone 15\",\"image_url\":\"https://.../iphone15.png\",\"price\":999.99,\"currency\":\"USD\",\"has_stock\":true,\"is_active\":true}],\"count\":1}"
      }
    ],
    "structuredContent": {
      "products": [
        {
          "id": "123",
          "slug": "iphone-15",
          "name": "iPhone 15",
          "image_url": "https://.../iphone15.png",
          "price": 999.99,
          "currency": "USD",
          "has_stock": true,
          "is_active": true
        }
      ],
      "count": 1
    },
    "isError": false
  }
}
```

### Errors

The handler returns an error in two cases, both surfaced as
`isError: true` results (not JSON-RPC protocol errors):

- `query` is empty or whitespace-only → `"query must not be empty"`.
- The core search service / output adapter fails (e.g. the Search API is
  down, the circuit breaker is open, or zero products matched — see
  `domain.ErrNoProductsFound` in
  [`core/domain/search/errors.go`](../core/domain/search/errors.go)).

## Trying it out with the MCP Inspector

The [MCP Inspector](https://github.com/modelcontextprotocol/inspector) CLI
is the fastest way to exercise the server without writing a client.

```bash
# Start the gateway (defaults to http://localhost:8080/mcp, see cmd/api/main/.env)
go run ./cmd/api/main

# In another terminal: list the tools the server advertises
npx @modelcontextprotocol/inspector --cli http://localhost:8080/mcp \
  --method tools/list

# Call search_products
npx @modelcontextprotocol/inspector --cli http://localhost:8080/mcp \
  --method tools/call \
  --tool-name search_products \
  --tool-arg query="Cell phones brand Iphone" \
  --tool-arg num_results=5
```

You can also launch the Inspector's interactive web UI (no `--cli` flag) to
click through tool discovery and calls, and inspect the raw JSON-RPC
messages exchanged over the Streamable HTTP transport.

## Extending the server

See [architecture.md § Extending the MCP server](./architecture.md#extending-the-mcp-server)
for how to add new tools, prompts, or resources.
