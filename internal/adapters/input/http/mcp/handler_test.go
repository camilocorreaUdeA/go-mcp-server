package mcp

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/mcp/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockSearchService struct {
	gotCommand *domain.SearchCommand
	products   []domain.CatalogProduct
	err        error
}

func (m *mockSearchService) SearchProducts(ctx context.Context, req *domain.SearchCommand) ([]domain.CatalogProduct, error) {
	m.gotCommand = req
	return m.products, m.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
}

func TestNewHandler(t *testing.T) {
	svc := &mockSearchService{}
	h := NewHandler(Config{ServerName: "test", ServerVersion: "1.0", Tenant: "tenant-1"}, svc, testLogger())

	require.NotNil(t, h)
	require.NotNil(t, h.server)
	require.NotNil(t, h.HTTPHandler())
}

func TestSearchProducts_Success(t *testing.T) {
	svc := &mockSearchService{
		products: []domain.CatalogProduct{
			{Id: "1", Slug: "iphone-15", Name: "iPhone 15", Price: 999.99, Currency: "USD", HasStock: true, IsActive: true},
		},
	}
	h := NewHandler(Config{Tenant: "tenant-1"}, svc, testLogger())

	out, err := h.searchProducts(context.Background(), dto.SearchProductsInput{Query: "Celulares Samsung"})

	require.NoError(t, err)
	assert.Equal(t, 1, out.Count)
	require.Len(t, out.Products, 1)
	assert.Equal(t, "1", out.Products[0].ID)
	assert.Equal(t, "iPhone 15", out.Products[0].Name)

	// Verify the domain command was built correctly from the free-text query.
	require.NotNil(t, svc.gotCommand)
	assert.Equal(t, "tenant-1", svc.gotCommand.Tenant)
	require.Len(t, svc.gotCommand.Requests, 1)
	assert.Equal(t, "Celulares Samsung", svc.gotCommand.Requests[0].Query)
	assert.Equal(t, defaultNumResults, svc.gotCommand.Requests[0].Options.NumResults)
	assert.Equal(t, defaultPage, svc.gotCommand.Requests[0].Options.Page)
}

func TestSearchProducts_OptionalParamsOverrideDefaults(t *testing.T) {
	svc := &mockSearchService{
		products: []domain.CatalogProduct{{Id: "1"}},
	}
	h := NewHandler(Config{Tenant: "default-tenant"}, svc, testLogger())

	_, err := h.searchProducts(context.Background(), dto.SearchProductsInput{
		Query:      "laptops",
		TenantID:   "override-tenant",
		NumResults: 25,
		Page:       3,
	})

	require.NoError(t, err)
	require.NotNil(t, svc.gotCommand)
	assert.Equal(t, "override-tenant", svc.gotCommand.Tenant)
	require.Len(t, svc.gotCommand.Requests, 1)
	assert.Equal(t, 25, svc.gotCommand.Requests[0].Options.NumResults)
	assert.Equal(t, 3, svc.gotCommand.Requests[0].Options.Page)
}

func TestSearchProducts_BlankTenantFallsBackToConfigTenant(t *testing.T) {
	svc := &mockSearchService{products: []domain.CatalogProduct{{Id: "1"}}}
	h := NewHandler(Config{Tenant: "default-tenant"}, svc, testLogger())

	_, err := h.searchProducts(context.Background(), dto.SearchProductsInput{
		Query:    "laptops",
		TenantID: "   ",
	})

	require.NoError(t, err)
	require.NotNil(t, svc.gotCommand)
	assert.Equal(t, "default-tenant", svc.gotCommand.Tenant)
}

func TestSearchProducts_NegativeOptionalParamsFallBackToDefaults(t *testing.T) {
	svc := &mockSearchService{products: []domain.CatalogProduct{{Id: "1"}}}
	h := NewHandler(Config{Tenant: "default-tenant"}, svc, testLogger())

	_, err := h.searchProducts(context.Background(), dto.SearchProductsInput{
		Query:      "laptops",
		NumResults: -5,
		Page:       -1,
	})

	require.NoError(t, err)
	require.NotNil(t, svc.gotCommand)
	assert.Equal(t, defaultNumResults, svc.gotCommand.Requests[0].Options.NumResults)
	assert.Equal(t, defaultPage, svc.gotCommand.Requests[0].Options.Page)
}

func TestSearchProducts_EmptyQuery(t *testing.T) {
	svc := &mockSearchService{}
	h := NewHandler(Config{}, svc, testLogger())

	out, err := h.searchProducts(context.Background(), dto.SearchProductsInput{Query: "   "})

	assert.Error(t, err)
	assert.Equal(t, dto.SearchProductsOutput{}, out)
	assert.Nil(t, svc.gotCommand, "the search service must not be called for an empty query")
}

func TestSearchProducts_ServiceError(t *testing.T) {
	expectedErr := errors.New("upstream unavailable")
	svc := &mockSearchService{err: expectedErr}
	h := NewHandler(Config{}, svc, testLogger())

	out, err := h.searchProducts(context.Background(), dto.SearchProductsInput{Query: "laptops"})

	assert.ErrorIs(t, err, expectedErr)
	assert.Equal(t, dto.SearchProductsOutput{}, out)
}

func TestSearchProducts_NoResults(t *testing.T) {
	svc := &mockSearchService{err: domain.ErrNoProductsFound}
	h := NewHandler(Config{}, svc, testLogger())

	out, err := h.searchProducts(context.Background(), dto.SearchProductsInput{Query: "nonexistent"})

	assert.ErrorIs(t, err, domain.ErrNoProductsFound)
	assert.Equal(t, dto.SearchProductsOutput{}, out)
}
