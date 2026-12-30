// Package dto holds the request/response shapes exposed by the MCP input
// adapter's tools. These types are intentionally decoupled from core/domain
// so that the MCP wire format (JSON schema, field naming) can evolve
// independently of the domain model.
package dto

// SearchProductsInput is the input schema for the search_products tool.
// Query is the only required field, e.g. "Celulares Samsung"; tenant,
// pagination and result-count are optional and fall back to gateway-level
// defaults when omitted.
type SearchProductsInput struct {
	Query string `json:"query" jsonschema:"Free-text description of the products to search for, e.g. 'Celulares Samsung'"`
	// TenantID optionally overrides the gateway's configured tenant for this
	// search.
	TenantID string `json:"tenant_id,omitempty" jsonschema:"Optional tenant identifier to scope the search to; defaults to the gateway's configured tenant when omitted"`
	// NumResults optionally overrides the default number of results per page.
	NumResults int `json:"num_results,omitempty" jsonschema:"Optional maximum number of results to return; defaults to 10 when omitted"`
	// Page optionally overrides the default page number (1-indexed).
	Page int `json:"page,omitempty" jsonschema:"Optional page number for pagination, starting at 1; defaults to 1 when omitted"`
}

// Product mirrors domain.CatalogProduct in the shape returned to MCP clients.
type Product struct {
	ID       string  `json:"id"`
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	ImageURL string  `json:"image_url"`
	Price    float64 `json:"price"`
	Currency string  `json:"currency"`
	HasStock bool    `json:"has_stock"`
	IsActive bool    `json:"is_active"`
}

// SearchProductsOutput is the output schema for the search_products tool.
type SearchProductsOutput struct {
	Products []Product `json:"products"`
	Count    int       `json:"count"`
}
