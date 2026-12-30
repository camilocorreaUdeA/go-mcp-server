// Package mcp is the MCP (Model Context Protocol) input adapter. It exposes
// core services as MCP tools, translating between the wire-level dto types
// and the core domain, and never contains business logic itself.
package mcp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	inport "github.com/ittidigital/ecwl-mcp-gateway/core/ports/input/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/mcp/dto"
	pkgmcp "github.com/ittidigital/ecwl-mcp-gateway/pkg/mcp"
)

const (
	searchProductsToolName        = "search_products"
	searchProductsToolDescription = "Search the product catalog using a free-text query (e.g. \"Celulares Samsung\") and return matching products."

	// defaultNumResults and defaultPage are used when the MCP client omits
	// num_results/page in the tool call.
	defaultNumResults = 10
	defaultPage       = 1
)

// Config holds the options needed to build the MCP input adapter.
type Config struct {
	ServerName    string
	ServerVersion string
	// Tenant is the default tenant used to scope searches when the MCP
	// client does not supply tenant_id in the tool call (see
	// config.SearchConfig.DefaultTenantID).
	Tenant string
}

// Handler exposes core search functionality over MCP. It owns an *pkgmcp.Server
// instance and registers the tools this gateway supports against it.
type Handler struct {
	server        *pkgmcp.Server
	searchService inport.SearchService
	tenant        string
	logger        *slog.Logger
}

// NewHandler builds the MCP server, registers every tool this gateway
// exposes, and returns the adapter ready to be mounted by an input transport
// (HTTP, SSE or stdio; see cmd/api/routers).
func NewHandler(cfg Config, searchService inport.SearchService, logger *slog.Logger) *Handler {
	server := pkgmcp.NewServer(pkgmcp.Config{
		Implementation: &mcpsdk.Implementation{
			Name:    cfg.ServerName,
			Version: cfg.ServerVersion,
		},
	})

	h := &Handler{
		server:        server,
		searchService: searchService,
		tenant:        cfg.Tenant,
		logger:        logger.With("adapter", "mcp"),
	}

	pkgmcp.RegisterTool(h.server, searchProductsToolName, searchProductsToolDescription, h.searchProducts)

	return h
}

// HTTPHandler exposes the MCP server over the Streamable HTTP transport so it
// can be mounted on the application's HTTP router.
func (h *Handler) HTTPHandler() http.Handler {
	return h.server.ToHTTPHandler()
}

// searchProducts is the search_products tool handler: it maps the MCP input
// to a domain.SearchCommand, delegates to the core SearchService, and maps
// the result back to the MCP output DTO. tenant_id, num_results and page are
// optional in the tool call and fall back to gateway-level defaults.
func (h *Handler) searchProducts(ctx context.Context, in dto.SearchProductsInput) (dto.SearchProductsOutput, error) {
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return dto.SearchProductsOutput{}, errors.New("query must not be empty")
	}

	tenant := strings.TrimSpace(in.TenantID)
	if tenant == "" {
		tenant = h.tenant
	}

	numResults := defaultNumResults
	if in.NumResults > 0 {
		numResults = in.NumResults
	}

	page := defaultPage
	if in.Page > 0 {
		page = in.Page
	}

	cmd := &domain.SearchCommand{
		Tenant: tenant,
		Requests: []*domain.SearchCommandRequest{
			{
				Query: query,
				Options: domain.SearchCommandOptions{
					NumResults: numResults,
					Page:       page,
				},
			},
		},
	}

	products, err := h.searchService.SearchProducts(ctx, cmd)
	if err != nil {
		h.logger.ErrorContext(ctx, "search_products tool failed",
			"query", query, "tenant", tenant, "num_results", numResults, "page", page, "error", err)
		return dto.SearchProductsOutput{}, err
	}

	return dto.SearchProductsOutput{
		Products: toProductDTOs(products),
		Count:    len(products),
	}, nil
}

func toProductDTOs(products []domain.CatalogProduct) []dto.Product {
	out := make([]dto.Product, 0, len(products))
	for _, p := range products {
		out = append(out, dto.Product{
			ID:       p.Id,
			Slug:     p.Slug,
			Name:     p.Name,
			ImageURL: p.ImageURL,
			Price:    p.Price,
			Currency: p.Currency,
			HasStock: p.HasStock,
			IsActive: p.IsActive,
		})
	}
	return out
}
