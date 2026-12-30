// Package container is the composition root: it builds every output
// adapter, core service and input adapter, wiring them together according to
// the project's hexagonal architecture (dependencies always point inward,
// towards core).
package container

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
	"github.com/labstack/echo/v4"
	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/sony/gobreaker"

	"github.com/ittidigital/ecwl-mcp-gateway/cmd/api/routers"
	searchservice "github.com/ittidigital/ecwl-mcp-gateway/core/services/search"
	mcpinput "github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/mcp"
	searchoutput "github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/output/search"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
	httpclient "github.com/ittidigital/ecwl-mcp-gateway/pkg/httpclient"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/httpretry"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/logger"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/metrics"
	newrelicConfig "github.com/ittidigital/golang-lib-observability/newrelic/config"
)

const (
	apiName = "ecwl-mcp-gateway"
)

type httpClientConfig struct {
	TimeoutSec         int
	RetryMax           int
	RetryWaitMinMs     int
	RetryWaitMaxMs     int
	MaxIdleConns       int
	MaxIdlePerHost     int
	IdleConnTimeoutSec int
	CheckRetry         retryablehttp.CheckRetry
}

// Container holds every wired dependency the application needs to run.
type Container struct {
	Config      *config.Config
	Logger      *slog.Logger
	Router      *echo.Echo
	NewRelicApp *newrelic.Application
}

// Build wires the application: output adapters (Search API client) are
// injected into core services (SearchService), which are in turn injected
// into input adapters (the MCP handler).
func Build(ctx context.Context, cfg *config.Config) (*Container, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config must not be nil")
	}
	slog.Info("Building dependencies", "app_name", cfg.App.Name)

	// ── Observability ───────────────────────────────────────────────────
	nrApp := initNewRelicApp(&cfg.NewRelic)
	if nrApp != nil {
		slog.InfoContext(ctx, "New Relic app initialized", "app_name", cfg.App.Name)
	}

	appLogger := initLogger(nrApp, cfg)
	slog.SetDefault(appLogger)

	searchHttpClient, err := initResilientHttpClient(cfg, cfg.Search.BaseURL, appLogger, nrApp)
	if err != nil {
		slog.ErrorContext(ctx, "Search resilient HTTP client initialization failed", "error", err)
		return nil, fmt.Errorf("container: search resilient http client: %w", err)
	}
	slog.InfoContext(ctx, "Search resilient HTTP client initialized")

	searchClient := initSearchClient(&cfg.Search, appLogger, searchHttpClient)
	if searchClient == nil {
		slog.ErrorContext(ctx, "Search client initialization failed")
		return nil, fmt.Errorf("container: search client not initialized")
	}
	slog.InfoContext(ctx, "Search client initialized")

	searchService := searchservice.NewSearchService(&cfg.Search, appLogger, searchClient)
	if searchService == nil {
		slog.ErrorContext(ctx, "Search service initialization failed")
		return nil, fmt.Errorf("container: search service not initialized")
	}
	slog.InfoContext(ctx, "Search service initialized")

	mcpHandler := mcpinput.NewHandler(mcpinput.Config{
		ServerName:    cfg.MCP.ServerName,
		ServerVersion: cfg.MCP.ServerVersion,
		Tenant:        cfg.Search.GetSearchDefaultTenantID(),
	}, searchService, appLogger)

	routerDeps := &routers.Dependencies{
		Logger:      appLogger,
		MCPHandler:  mcpHandler,
		NewRelicApp: nrApp,
	}

	router := routers.NewRouter(routerDeps, cfg)

	return &Container{
		Config:      cfg,
		Logger:      appLogger,
		Router:      router,
		NewRelicApp: nrApp,
	}, nil
}

func initNewRelicApp(cfg *config.NewRelicConfig) *newrelic.Application {
	if cfg.LicenseKey == "" {
		slog.Info("New Relic disabled - no license key provided")
		return nil
	}

	app := newrelicConfig.ConfigNewRelic(cfg.AppName, cfg.LicenseKey)
	if app == nil {
		slog.Warn("New Relic app initialization failed", "no New Relic application returned",
			"running without New Relic")
		return nil
	}

	return app
}

func initLogger(newRelicApp *newrelic.Application, cfg *config.Config) *slog.Logger {
	return logger.NewJSONLogger(newRelicApp, os.Stdout, cfg.App.LogLevel)
}

func initSearchClient(cfg *config.SearchConfig, logger *slog.Logger, httpClient *httpclient.HttpResilientClient) *searchoutput.SearchClient {
	return searchoutput.NewSearchClient(cfg, logger, httpClient)
}

func initResilientHttpClient(cfg *config.Config, baseURL string, logger *slog.Logger, newRelicApp *newrelic.Application) (*httpclient.HttpResilientClient, error) {
	return httpclient.NewHttpResilientClient(baseURL, logger, newCircuitBreaker(cfg, logger, apiName, newRelicApp), newHTTPClient(&cfg.HttpClient, logger))
}

func newCircuitBreaker(
	cfg *config.Config,
	logger *slog.Logger,
	apiName string,
	newRelicApp *newrelic.Application,
) *gobreaker.CircuitBreaker {
	return gobreaker.NewCircuitBreaker(gobreaker.Settings{
		Name:        apiName,
		MaxRequests: uint32(cfg.CircuitBreaker.MaxRequests),
		Interval:    time.Duration(cfg.CircuitBreaker.Interval) * time.Second,
		Timeout:     time.Duration(cfg.CircuitBreaker.Timeout) * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if counts.Requests < uint32(cfg.CircuitBreaker.MinRequests) {
				return false
			}
			failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
			return failureRatio >= cfg.CircuitBreaker.FailureRatio
		},

		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			logger.Warn("circuit breaker state change", "name", name, "from", from.String(), "to", to.String())
			metrics.RecordCircuitBreakerStateChange(newRelicApp, name, from.String(), to.String(), cfg.App.Env)
		},
	})
}

func newHTTPClient(cfg *config.HttpClientConfig, logger *slog.Logger) *http.Client {
	return newRetryableHTTPClient(logger, httpClientConfig{
		TimeoutSec:         cfg.Timeout,
		RetryMax:           cfg.RetryMax,
		RetryWaitMinMs:     cfg.RetryWaitMin,
		RetryWaitMaxMs:     cfg.RetryWaitMax,
		MaxIdleConns:       cfg.MaxIdleConns,
		MaxIdlePerHost:     cfg.MaxIdleConnsPerHost,
		IdleConnTimeoutSec: cfg.IdleConnTimeout,
		CheckRetry:         httpretry.CheckRetry,
	})
}

func newRetryableHTTPClient(logger *slog.Logger, cfg httpClientConfig) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = cfg.MaxIdleConns
	transport.MaxIdleConnsPerHost = cfg.MaxIdlePerHost
	transport.IdleConnTimeout = time.Duration(cfg.IdleConnTimeoutSec) * time.Second
	transport.DisableCompression = false

	retryClient := retryablehttp.NewClient()
	retryClient.HTTPClient = &http.Client{
		Timeout:   time.Duration(cfg.TimeoutSec) * time.Second,
		Transport: transport,
	}
	retryClient.RetryMax = cfg.RetryMax
	retryClient.RetryWaitMin = time.Duration(cfg.RetryWaitMinMs) * time.Millisecond
	retryClient.RetryWaitMax = time.Duration(cfg.RetryWaitMaxMs) * time.Millisecond
	if cfg.CheckRetry != nil {
		retryClient.CheckRetry = cfg.CheckRetry
	}

	if logger != nil {
		retryClient.Logger = logger
	}
	retryClient.HTTPClient = &http.Client{
		Timeout:   time.Duration(cfg.TimeoutSec) * time.Second,
		Transport: transport,
	}

	return retryClient.StandardClient()
}
