package search

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/httpclient"
	"github.com/sony/gobreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestClient(t *testing.T, handler http.HandlerFunc) (*SearchClient, *httptest.Server) {
	server := httptest.NewServer(handler)

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cbSettings := gobreaker.Settings{
		Name:    "test-cb",
		Timeout: 1 * time.Second,
	}
	cb := gobreaker.NewCircuitBreaker(cbSettings)
	httpResilientClient, err := httpclient.NewHttpResilientClient(server.URL, logger, cb, server.Client())
	require.NoError(t, err)

	cfg := &config.SearchConfig{
		APIKey:         "test-api-key",
		VariationIndex: "test-index",
	}

	client := NewSearchClient(cfg, logger, httpResilientClient)
	return client, server
}

func TestSearchProducts_Success(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, searchEndpoint, r.URL.Path)
		assert.Equal(t, "test-api-key", r.Header.Get(headerApiKey))
		assert.Equal(t, "test-tenant", r.Header.Get(headerTenantId))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)

		var req SearchApiRequest
		err = json.Unmarshal(body, &req)
		require.NoError(t, err)

		require.Len(t, req.Requests, 1)
		assert.Equal(t, "test-index", req.Requests[0].Index)
		assert.Equal(t, "laptop", req.Requests[0].Query)
		assert.Equal(t, 10, req.Requests[0].Hits)
		assert.Equal(t, 1, req.Requests[0].Page)

		resp := SearchApiResponse{
			Results: []*SearchApiBaseResponse{
				{
					Hits: []map[string]any{
						{
							productIdKey:  "prod-1",
							slugKey:       "laptop-1",
							nameKey:       "Laptop Pro",
							imageUrlKey:   "http://example.com/img.jpg",
							finalPriceKey: 999.99,
							currencyKey:   "Gs",
							hasStockKey:   true,
							isActiveKey:   true,
						},
					},
					NbHits:      1,
					Page:        1,
					NbPages:     1,
					HitsPerPage: 10,
					Query:       "laptop",
				},
			},
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(resp)
	}

	client, server := setupTestClient(t, handler)
	defer server.Close()

	cmd := &domain.SearchCommand{
		Tenant: "test-tenant",
		Requests: []*domain.SearchCommandRequest{
			{
				Query: "laptop",
				Options: domain.SearchCommandOptions{
					NumResults: 10,
					Page:       1,
				},
			},
		},
	}

	products, err := client.SearchProducts(context.Background(), cmd)
	require.NoError(t, err)
	require.Len(t, products, 1)

	p := products[0]
	assert.Equal(t, "prod-1", p.Id)
	assert.Equal(t, "laptop-1", p.Slug)
	assert.Equal(t, "Laptop Pro", p.Name)
	assert.Equal(t, "http://example.com/img.jpg", p.ImageURL)
	assert.Equal(t, 999.99, p.Price)
	assert.Equal(t, "Gs", p.Currency)
	assert.True(t, p.HasStock)
	assert.True(t, p.IsActive)
}

func TestSearchProducts_NoProductsFound(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		resp := SearchApiResponse{
			Results: []*SearchApiBaseResponse{
				{
					Hits: []map[string]any{},
				},
			},
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(resp)
	}

	client, server := setupTestClient(t, handler)
	defer server.Close()

	cmd := &domain.SearchCommand{
		Tenant: "test-tenant",
		Requests: []*domain.SearchCommandRequest{
			{
				Query: "non-existent",
			},
		},
	}

	products, err := client.SearchProducts(context.Background(), cmd)
	assert.ErrorIs(t, err, domain.ErrNoProductsFound)
	assert.Nil(t, products)
}

func TestSearchProducts_CurrencyFallsBackToDefaultWhenMissing(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		resp := SearchApiResponse{
			Results: []*SearchApiBaseResponse{
				{
					Hits: []map[string]any{
						{
							productIdKey: "prod-1",
							// currencyKey intentionally omitted.
						},
					},
				},
			},
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(resp)
	}

	client, server := setupTestClient(t, handler)
	defer server.Close()

	cmd := &domain.SearchCommand{
		Tenant: "test-tenant",
		Requests: []*domain.SearchCommandRequest{
			{Query: "laptop"},
		},
	}

	products, err := client.SearchProducts(context.Background(), cmd)
	require.NoError(t, err)
	require.Len(t, products, 1)
	assert.Equal(t, defaultCurrency, products[0].Currency)
}

func TestSearchProducts_HttpError(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}

	client, server := setupTestClient(t, handler)
	defer server.Close()

	cmd := &domain.SearchCommand{
		Tenant: "test-tenant",
		Requests: []*domain.SearchCommandRequest{
			{
				Query: "laptop",
			},
		},
	}

	products, err := client.SearchProducts(context.Background(), cmd)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid status code: 500")
	assert.Nil(t, products)
}

func TestHitParsingEdgeCases(t *testing.T) {
	t.Run("nil hit", func(t *testing.T) {
		p := hitToCatalogProduct(nil)
		assert.Equal(t, domain.CatalogProduct{}, p)
	})

	t.Run("missing and invalid types", func(t *testing.T) {
		hit := map[string]any{
			productIdKey:  123,     // int instead of string
			finalPriceKey: "99.99", // string instead of float
			hasStockKey:   1,       // int instead of bool
		}

		p := hitToCatalogProduct(hit)
		assert.Equal(t, "", p.Id)
		assert.Equal(t, float64(0), p.Price)
		assert.False(t, p.HasStock)
		assert.Equal(t, defaultCurrency, p.Currency, "missing currency must fall back to the default")
	})

	t.Run("empty hit map", func(t *testing.T) {
		p := hitToCatalogProduct(map[string]any{})
		assert.Equal(t, float64(0), p.Price)
		assert.False(t, p.HasStock)
		assert.Equal(t, "", p.Id)
		assert.Equal(t, defaultCurrency, p.Currency)
	})

	t.Run("blank currency falls back to default", func(t *testing.T) {
		hit := map[string]any{currencyKey: "   "}
		p := hitToCatalogProduct(hit)
		assert.Equal(t, defaultCurrency, p.Currency)
	})

	t.Run("non-blank currency is preserved", func(t *testing.T) {
		hit := map[string]any{currencyKey: "USD"}
		p := hitToCatalogProduct(hit)
		assert.Equal(t, "USD", p.Currency)
	})

	t.Run("non-string currency falls back to default", func(t *testing.T) {
		hit := map[string]any{currencyKey: 123}
		p := hitToCatalogProduct(hit)
		assert.Equal(t, defaultCurrency, p.Currency)
	})

	t.Run("various numeric types for price", func(t *testing.T) {
		hit1 := map[string]any{finalPriceKey: float32(10.5)}
		p1 := hitToCatalogProduct(hit1)
		assert.Equal(t, float64(float32(10.5)), p1.Price)

		hit2 := map[string]any{finalPriceKey: int(10)}
		p2 := hitToCatalogProduct(hit2)
		assert.Equal(t, float64(10), p2.Price)

		hit3 := map[string]any{finalPriceKey: int32(10)}
		p3 := hitToCatalogProduct(hit3)
		assert.Equal(t, float64(10), p3.Price)

		hit4 := map[string]any{finalPriceKey: int64(10)}
		p4 := hitToCatalogProduct(hit4)
		assert.Equal(t, float64(10), p4.Price)

		hit5 := map[string]any{finalPriceKey: json.Number("10.5")}
		p5 := hitToCatalogProduct(hit5)
		assert.Equal(t, float64(10.5), p5.Price)

		hit6 := map[string]any{finalPriceKey: json.Number("invalid")}
		p6 := hitToCatalogProduct(hit6)
		assert.Equal(t, float64(0), p6.Price)
	})
}

func TestApiResponseToCatalogProducts_NilResponse(t *testing.T) {
	products := apiResponseToCatalogProducts(nil)
	assert.Nil(t, products)
}
