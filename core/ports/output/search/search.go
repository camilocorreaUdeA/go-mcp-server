package search

import (
	"context"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
)

type ProductCatalog interface {
	SearchProducts(ctx context.Context, req *domain.SearchCommand) ([]domain.CatalogProduct, error)
}
