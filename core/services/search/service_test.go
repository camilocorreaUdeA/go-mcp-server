package search

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
	"github.com/stretchr/testify/assert"
)

const testDefaultTenant = "ITTI-SHOPS"

type mockProductCatalog struct {
	products []domain.CatalogProduct
	err      error

	// gotRequest captures the request the service actually forwarded to the
	// catalog, so tests can assert on any mutation performed by the service
	// (e.g. default tenant fallback) before delegating.
	gotRequest *domain.SearchCommand
}

func (m *mockProductCatalog) SearchProducts(ctx context.Context, req *domain.SearchCommand) ([]domain.CatalogProduct, error) {
	m.gotRequest = req
	return m.products, m.err
}

func newTestSearchConfig() *config.SearchConfig {
	return &config.SearchConfig{
		DefaultTenantID: testDefaultTenant,
	}
}

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func TestSearchProducts_Success(t *testing.T) {
	logger, buf := newTestLogger()

	mockCatalog := &mockProductCatalog{
		products: []domain.CatalogProduct{
			{Id: "1", Name: "Laptop"},
		},
		err: nil,
	}

	service := NewSearchService(newTestSearchConfig(), logger, mockCatalog)

	req := &domain.SearchCommand{
		Tenant: "test-tenant",
	}

	products, err := service.SearchProducts(context.Background(), req)

	assert.NoError(t, err)
	assert.Len(t, products, 1)
	assert.Equal(t, "1", products[0].Id)
	assert.Equal(t, "Laptop", products[0].Name)

	logOutput := buf.String()
	assert.Contains(t, logOutput, "Searching for products")
	assert.Contains(t, logOutput, "Found products successfully")
}

func TestSearchProducts_Error(t *testing.T) {
	logger, buf := newTestLogger()

	expectedErr := errors.New("search failed")
	mockCatalog := &mockProductCatalog{
		products: nil,
		err:      expectedErr,
	}

	service := NewSearchService(newTestSearchConfig(), logger, mockCatalog)

	req := &domain.SearchCommand{
		Tenant: "test-tenant",
	}

	products, err := service.SearchProducts(context.Background(), req)

	assert.ErrorIs(t, err, expectedErr)
	assert.Nil(t, products)

	logOutput := buf.String()
	assert.Contains(t, logOutput, "Searching for products")
	assert.Contains(t, logOutput, "Error searching for products")
}

func TestSearchProducts_UsesProvidedTenant(t *testing.T) {
	logger, buf := newTestLogger()

	mockCatalog := &mockProductCatalog{
		products: []domain.CatalogProduct{{Id: "1", Name: "Laptop"}},
	}

	service := NewSearchService(newTestSearchConfig(), logger, mockCatalog)

	req := &domain.SearchCommand{
		Tenant: "explicit-tenant",
	}

	_, err := service.SearchProducts(context.Background(), req)

	assert.NoError(t, err)
	if assert.NotNil(t, mockCatalog.gotRequest) {
		assert.Equal(t, "explicit-tenant", mockCatalog.gotRequest.Tenant)
	}

	logOutput := buf.String()
	assert.NotContains(t, logOutput, "No tenant provided")
}

func TestSearchProducts_FallsBackToDefaultTenantWhenEmpty(t *testing.T) {
	logger, buf := newTestLogger()

	mockCatalog := &mockProductCatalog{
		products: []domain.CatalogProduct{{Id: "1", Name: "Laptop"}},
	}

	service := NewSearchService(newTestSearchConfig(), logger, mockCatalog)

	req := &domain.SearchCommand{
		Tenant: "",
	}

	_, err := service.SearchProducts(context.Background(), req)

	assert.NoError(t, err)
	if assert.NotNil(t, mockCatalog.gotRequest) {
		assert.Equal(t, testDefaultTenant, mockCatalog.gotRequest.Tenant)
	}
	assert.Equal(t, testDefaultTenant, req.Tenant)

	logOutput := buf.String()
	assert.Contains(t, logOutput, "No tenant provided, using default tenant")
	assert.Contains(t, logOutput, testDefaultTenant)
}
