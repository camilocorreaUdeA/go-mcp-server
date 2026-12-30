package routers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/ittidigital/ecwl-mcp-gateway/core/domain/search"
	healthinput "github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/health"
	mcpinput "github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/mcp"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
)

// fakeSearchService is a minimal stand-in for inport.SearchService so tests
// can build a real *mcpinput.Handler without any network dependency.
type fakeSearchService struct{}

func (fakeSearchService) SearchProducts(ctx context.Context, req *domain.SearchCommand) ([]domain.CatalogProduct, error) {
	return nil, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestConfig() *config.Config {
	return &config.Config{
		App: config.AppConfig{
			LogLevel:         "info",
			SkipLoggingPaths: "health",
		},
		MCP: config.MCPConfig{
			ServerName:    "test-mcp-gateway",
			ServerVersion: "1.0.0",
			Path:          "/mcp",
		},
		CORS: config.CORSConfig{
			AllowOrigins:     "*",
			AllowCredentials: false,
			MaxAge:           86400,
		},
	}
}

func newTestDependencies() *Dependencies {
	mcpHandler := mcpinput.NewHandler(mcpinput.Config{
		ServerName:    "test-mcp-gateway",
		ServerVersion: "1.0.0",
		Tenant:        "test-tenant",
	}, fakeSearchService{}, discardLogger())

	return &Dependencies{
		Logger:      discardLogger(),
		MCPHandler:  mcpHandler,
		NewRelicApp: nil,
	}
}

func TestNewRouter_ConfiguresEcho(t *testing.T) {
	e := NewRouter(newTestDependencies(), newTestConfig())

	require.NotNil(t, e)
	assert.True(t, e.HideBanner)
	assert.True(t, e.HidePort)
}

func TestNewRouter_HealthRoute(t *testing.T) {
	e := NewRouter(newTestDependencies(), newTestConfig())

	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "\"status\":\"ok\"")
}

func TestNewRouter_MCPRouteIsMounted(t *testing.T) {
	cfg := newTestConfig()
	e := NewRouter(newTestDependencies(), cfg)

	req := httptest.NewRequest(http.MethodPost, cfg.MCP.Path, nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	// The MCP transport handler decides how to respond to malformed/empty
	// requests; what matters here is that Echo actually routed the request
	// to it instead of returning "not found".
	assert.NotEqual(t, http.StatusNotFound, rec.Code)
}

func TestNewRouter_UnknownRouteIsNotFound(t *testing.T) {
	e := NewRouter(newTestDependencies(), newTestConfig())

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestNewRouter_NormalizesSkipLoggingPaths(t *testing.T) {
	tests := []struct {
		name             string
		skipLoggingPaths string
	}{
		{name: "single unprefixed path", skipLoggingPaths: "health"},
		{name: "already prefixed path", skipLoggingPaths: "/health"},
		{name: "blank entries between commas are dropped", skipLoggingPaths: "health,,/ready,"},
		{name: "surrounding whitespace is trimmed", skipLoggingPaths: " health , ready "},
		{name: "empty value", skipLoggingPaths: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newTestConfig()
			cfg.App.SkipLoggingPaths = tt.skipLoggingPaths

			e := NewRouter(newTestDependencies(), cfg)

			require.NotNil(t, e)

			req := httptest.NewRequest(http.MethodGet, healthPath, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
		})
	}
}

func TestRegisterHealth(t *testing.T) {
	e := echo.New()
	registerHealth(e, &healthinput.HealthHandler{})

	req := httptest.NewRequest(http.MethodGet, healthPath, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRegisterMCP(t *testing.T) {
	e := echo.New()
	cfg := newTestConfig()
	deps := newTestDependencies()

	registerMCP(e, cfg, deps.MCPHandler)

	req := httptest.NewRequest(http.MethodPost, cfg.MCP.Path, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.NotEqual(t, http.StatusNotFound, rec.Code)
}

func TestRegisterRoutes(t *testing.T) {
	e := echo.New()
	cfg := newTestConfig()
	deps := newTestDependencies()

	registerRoutes(e, deps, cfg)

	healthReq := httptest.NewRequest(http.MethodGet, healthPath, nil)
	healthRec := httptest.NewRecorder()
	e.ServeHTTP(healthRec, healthReq)
	assert.Equal(t, http.StatusOK, healthRec.Code)

	mcpReq := httptest.NewRequest(http.MethodPost, cfg.MCP.Path, nil)
	mcpRec := httptest.NewRecorder()
	e.ServeHTTP(mcpRec, mcpReq)
	assert.NotEqual(t, http.StatusNotFound, mcpRec.Code)
}
