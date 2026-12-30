package container

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/sony/gobreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/metrics"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newTestConfig returns a fully populated config with New Relic disabled
// (empty license key) so Build never spins up real agent/network activity.
func newTestConfig() *config.Config {
	return &config.Config{
		App: config.AppConfig{
			Name:             "test-app",
			Env:              "local",
			LogLevel:         "info",
			SkipLoggingPaths: "health",
		},
		Search: config.SearchConfig{
			BaseURL:         "http://localhost:9999",
			APIKey:          "test-key",
			VariationIndex:  "TEST_INDEX",
			DefaultTenantID: "TEST-TENANT",
		},
		MCP: config.MCPConfig{
			ServerName:    "test-mcp-gateway",
			ServerVersion: "1.0.0",
			Path:          "/mcp",
		},
		NewRelic: config.NewRelicConfig{
			AppName:    "test-app",
			LicenseKey: "",
		},
		CircuitBreaker: config.CircuitBreakerConfig{
			MaxRequests:  1,
			Interval:     60,
			Timeout:      30,
			FailureRatio: 0.5,
			MinRequests:  1,
		},
		HttpClient: config.HttpClientConfig{
			Timeout:             3,
			MaxIdleConns:        10,
			MaxIdleConnsPerHost: 10,
			IdleConnTimeout:     30,
			RetryMax:            2,
			RetryWaitMin:        10,
			RetryWaitMax:        20,
		},
		CORS: config.CORSConfig{
			AllowOrigins:     "*",
			AllowCredentials: false,
			MaxAge:           86400,
		},
	}
}

// ─── Build ──────────────────────────────────────────────────────────────────

func TestBuild_NilConfig(t *testing.T) {
	c, err := Build(context.Background(), nil)

	assert.Nil(t, c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "config must not be nil")
}

func TestBuild_Success(t *testing.T) {
	cfg := newTestConfig()

	c, err := Build(context.Background(), cfg)

	require.NoError(t, err)
	require.NotNil(t, c)
	assert.Same(t, cfg, c.Config)
	assert.NotNil(t, c.Logger)
	assert.NotNil(t, c.Router)
	assert.Nil(t, c.NewRelicApp)
}

// ─── initNewRelicApp ────────────────────────────────────────────────────────

func TestInitNewRelicApp_NoLicenseKey(t *testing.T) {
	app := initNewRelicApp(&config.NewRelicConfig{AppName: "test", LicenseKey: ""})
	assert.Nil(t, app)
}

// ─── initLogger ─────────────────────────────────────────────────────────────

func TestInitLogger(t *testing.T) {
	cfg := &config.Config{App: config.AppConfig{LogLevel: "debug"}}

	got := initLogger(nil, cfg)

	assert.NotNil(t, got)
}

// ─── initSearchClient / initResilientHttpClient ────────────────────────────

func TestInitResilientHttpClient(t *testing.T) {
	cfg := newTestConfig()

	client, err := initResilientHttpClient(cfg, cfg.Search.BaseURL, discardLogger(), nil)

	require.NoError(t, err)
	assert.NotNil(t, client)
}

func TestInitSearchClient(t *testing.T) {
	cfg := newTestConfig()
	httpClient, err := initResilientHttpClient(cfg, cfg.Search.BaseURL, discardLogger(), nil)
	require.NoError(t, err)

	client := initSearchClient(&cfg.Search, discardLogger(), httpClient)

	assert.NotNil(t, client)
}

// ─── newHTTPClient / newRetryableHTTPClient ────────────────────────────────

func TestNewHTTPClient(t *testing.T) {
	cfg := &config.HttpClientConfig{
		Timeout:             5,
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     30,
		RetryMax:            3,
		RetryWaitMin:        100,
		RetryWaitMax:        500,
	}

	client := newHTTPClient(cfg, discardLogger())

	assert.NotNil(t, client)
	assert.NotNil(t, client.Transport)
}

func TestNewRetryableHTTPClient_NilLogger(t *testing.T) {
	client := newRetryableHTTPClient(nil, httpClientConfig{
		TimeoutSec:         1,
		RetryMax:           1,
		RetryWaitMinMs:     10,
		RetryWaitMaxMs:     20,
		MaxIdleConns:       5,
		MaxIdlePerHost:     5,
		IdleConnTimeoutSec: 10,
	})

	assert.NotNil(t, client)
}

func TestNewRetryableHTTPClient_WithCheckRetry(t *testing.T) {
	called := false
	client := newRetryableHTTPClient(discardLogger(), httpClientConfig{
		TimeoutSec:         1,
		RetryMax:           1,
		RetryWaitMinMs:     10,
		RetryWaitMaxMs:     20,
		MaxIdleConns:       5,
		MaxIdlePerHost:     5,
		IdleConnTimeoutSec: 10,
		CheckRetry: func(ctx context.Context, resp *http.Response, err error) (bool, error) {
			called = true
			return false, nil
		},
	})

	assert.NotNil(t, client)
	assert.False(t, called) // CheckRetry is only invoked when a request is made
}

// ─── newCircuitBreaker ──────────────────────────────────────────────────────

func TestNewCircuitBreaker_OpensOnFailureAndRecordsMetrics(t *testing.T) {
	nrTestApp := integrationsupport.NewBasicTestApp()
	cfg := newTestConfig()

	cb := newCircuitBreaker(cfg, discardLogger(), "test-cb", nrTestApp.Application)
	require.NotNil(t, cb)
	assert.Equal(t, gobreaker.StateClosed, cb.State())

	_, _ = cb.Execute(func() (any, error) {
		return nil, errors.New("boom")
	})

	assert.Equal(t, gobreaker.StateOpen, cb.State())

	nrTestApp.ExpectMetrics(t, []integrationsupport.WantMetric{
		{Name: "Custom/" + metrics.MetricCircuitBreakerStateChange, Scope: "", Forced: nil, Data: []float64{1}},
		{Name: "Custom/" + metrics.MetricCircuitBreakerOpen, Scope: "", Forced: nil, Data: []float64{1}},
	})
}

func TestNewCircuitBreaker_StaysClosedWhenBelowMinRequests(t *testing.T) {
	cfg := newTestConfig()
	cfg.CircuitBreaker.MinRequests = 5 // more failures than we'll actually send

	cb := newCircuitBreaker(cfg, discardLogger(), "test-cb", nil)

	_, _ = cb.Execute(func() (any, error) {
		return nil, errors.New("boom")
	})

	assert.Equal(t, gobreaker.StateClosed, cb.State())
}

func TestNewCircuitBreaker_StaysClosedOnSuccess(t *testing.T) {
	cfg := newTestConfig()

	cb := newCircuitBreaker(cfg, discardLogger(), "test-cb", nil)

	_, err := cb.Execute(func() (any, error) {
		return "ok", nil
	})

	require.NoError(t, err)
	assert.Equal(t, gobreaker.StateClosed, cb.State())
}
