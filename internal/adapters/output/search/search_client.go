package search

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	port "github.com/ittidigital/ecwl-mcp-gateway/core/ports/output/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/httpclient"
)

const (
	searchEndpoint  = "/api/v1/search"
	productIdKey    = "product_id"
	slugKey         = "slug"
	nameKey         = "title"
	imageUrlKey     = "image_url"
	finalPriceKey   = "final_price"
	currencyKey     = "currency"
	hasStockKey     = "has_stock"
	isActiveKey     = "is_active"
	headerApiKey    = "x-api-key"
	headerTenantId  = "x-tenant-id"
	defaultCurrency = "Gs"
)

type SearchApiBaseRequest struct {
	Index   string   `json:"indexName"`
	Query   string   `json:"query"`
	Filters string   `json:"filters"`
	Facets  []string `json:"facets"`
	Hits    int      `json:"hitsPerPage"`
	Page    int      `json:"page"`
}

type SearchApiRequest struct {
	Requests []*SearchApiBaseRequest `json:"requests"`
}

type SearchApiBaseResponse struct {
	Hits        []map[string]any `json:"hits"`
	NbHits      int              `json:"nbHits"`
	Page        int              `json:"page"`
	NbPages     int              `json:"nbPages"`
	HitsPerPage int              `json:"hitsPerPage"`
	Query       string           `json:"query"`
	Params      string           `json:"params,omitempty"`
}

type SearchApiResponse struct {
	Results []*SearchApiBaseResponse `json:"results"`
}

type SearchBatchApiRequest struct {
	Tenant    string   `json:"tenant_id"`
	ObjectIds []string `json:"object_ids"`
}

type SearchBatchApiResponse struct {
	Results []map[string]any `json:"results"`
}

type SearchClient struct {
	httpClient  *httpclient.HttpResilientClient
	apiKey      string
	logger      *slog.Logger
	searchIndex string
}

var _ port.ProductCatalog = (*SearchClient)(nil)

func NewSearchClient(cfg *config.SearchConfig, logger *slog.Logger, httpClient *httpclient.HttpResilientClient) *SearchClient {
	c := &SearchClient{
		apiKey:      cfg.APIKey,
		httpClient:  httpClient,
		logger:      logger,
		searchIndex: cfg.VariationIndex,
	}

	return c
}

func (c *SearchClient) SearchProducts(ctx context.Context, req *domain.SearchCommand) ([]domain.CatalogProduct, error) {
	searchRequest := c.buildSearchRequest(req)
	response, err := c.search(ctx, req.Tenant, searchRequest)
	if err != nil {
		return nil, err
	}

	products := apiResponseToCatalogProducts(response)
	if len(products) == 0 {
		return nil, domain.ErrNoProductsFound
	}

	return products, nil
}

func (c *SearchClient) search(ctx context.Context, tenant string, req *SearchApiRequest) (*SearchApiResponse, error) {
	response, err := c.httpClient.ExecuteRequest(ctx, httpclient.RequestOptions{
		Method:   http.MethodPost,
		Endpoint: searchEndpoint,
		Body:     req,
		ModifyHeaders: func(headers http.Header) {
			headers.Set(headerApiKey, c.apiKey)
			headers.Set(headerTenantId, tenant)
		},
	}, http.StatusOK)
	if err != nil {
		return nil, err
	}
	return httpclient.UnmarshalResponse[SearchApiResponse](ctx, response, c.logger, searchEndpoint, http.MethodPost)
}

func (c *SearchClient) buildSearchRequest(req *domain.SearchCommand) *SearchApiRequest {
	searchRequests := make([]*SearchApiBaseRequest, 0, len(req.Requests))
	for _, request := range req.Requests {
		searchRequests = append(searchRequests, &SearchApiBaseRequest{
			Index:   c.searchIndex,
			Query:   request.Query,
			Filters: "",
			Hits:    request.Options.NumResults,
			Page:    request.Options.Page,
		})
	}
	return &SearchApiRequest{
		Requests: searchRequests,
	}
}

func apiResponseToCatalogProducts(response *SearchApiResponse) []domain.CatalogProduct {
	if response == nil {
		return nil
	}

	var products []domain.CatalogProduct
	for _, result := range response.Results {
		for _, hit := range result.Hits {
			products = append(products, hitToCatalogProduct(hit))
		}
	}
	return products
}

func hitToCatalogProduct(hit map[string]any) domain.CatalogProduct {
	if hit == nil {
		return domain.CatalogProduct{}
	}

	currency := hitString(hit, currencyKey)
	if strings.TrimSpace(currency) == "" {
		currency = defaultCurrency
	}

	return domain.CatalogProduct{
		Id:       hitString(hit, productIdKey),
		Slug:     hitString(hit, slugKey),
		Name:     hitString(hit, nameKey),
		ImageURL: hitString(hit, imageUrlKey),
		Price:    hitFloat64(hit, finalPriceKey),
		Currency: currency,
		HasStock: hitBool(hit, hasStockKey),
		IsActive: hitBool(hit, isActiveKey),
	}
}

func hitString(hit map[string]any, key string) string {
	value, ok := hit[key]
	if !ok {
		return ""
	}
	s, ok := value.(string)
	if !ok {
		return ""
	}
	return s
}

func hitFloat64(hit map[string]any, key string) float64 {
	value, ok := hit[key]
	if !ok {
		return 0
	}

	switch n := value.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		f, err := n.Float64()
		if err != nil {
			return 0
		}
		return f
	default:
		return 0
	}
}

func hitBool(hit map[string]any, key string) bool {
	value, ok := hit[key]
	if !ok {
		return false
	}
	b, ok := value.(bool)
	if !ok {
		return false
	}
	return b
}
