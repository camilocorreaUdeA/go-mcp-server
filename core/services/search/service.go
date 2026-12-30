package search

import (
	"context"
	"log/slog"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	inport "github.com/ittidigital/ecwl-mcp-gateway/core/ports/input/search"
	outport "github.com/ittidigital/ecwl-mcp-gateway/core/ports/output/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
)

type SearchService struct {
	logger  *slog.Logger
	catalog outport.ProductCatalog
	config  *config.SearchConfig
}

var _ inport.SearchService = (*SearchService)(nil)

func NewSearchService(config *config.SearchConfig, logger *slog.Logger, catalog outport.ProductCatalog) *SearchService {
	return &SearchService{
		logger:  logger.With("service", "search"),
		catalog: catalog,
		config:  config,
	}
}

func (s *SearchService) SearchProducts(ctx context.Context, req *domain.SearchCommand) ([]domain.CatalogProduct, error) {
	s.logger.Info("Searching for products", "command", req)
	if req.Tenant == "" {
		defaultTenant := s.config.GetSearchDefaultTenantID()
		s.logger.Warn("No tenant provided, using default tenant", "default_tenant", defaultTenant)
		req.Tenant = defaultTenant
	}

	products, err := s.catalog.SearchProducts(ctx, req)
	if err != nil {
		s.logger.Error("Error searching for products", "error", err)
		return nil, err
	}

	s.logger.Info("Found products successfully", "count", len(products))
	return products, nil
}
