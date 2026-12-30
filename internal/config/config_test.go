package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// allConfigEnvKeys lists every environment variable Config.Load reads, so
// tests can isolate themselves from whatever is set in the host environment.
var allConfigEnvKeys = []string{
	"SERVER_PORT", "SERVER_HOST", "SSL_ENABLED", "SSL_CERT_FILE", "SSL_KEY_FILE",
	"APP_ENV", "LOG_LEVEL", "APP_NAME", "SKIP_LOGGING_PATHS",
	"SEARCH_API_BASE_URL", "SEARCH_API_KEY", "SEARCH_VARIATION_INDEX", "SEARCH_DEFAULT_TENANT_ID",
	"MCP_SERVER_NAME", "MCP_SERVER_VERSION", "MCP_PATH",
	"NEW_RELIC_APP_NAME", "NEW_RELIC_LICENSE_KEY",
	"CIRCUIT_BREAKER_MAX_REQUESTS", "CIRCUIT_BREAKER_INTERVAL_SECONDS", "CIRCUIT_BREAKER_TIMEOUT_SECONDS",
	"CIRCUIT_BREAKER_FAILURE_RATIO", "CIRCUIT_BREAKER_MIN_REQUESTS",
	"HTTP_CLIENT_TIMEOUT", "HTTP_CLIENT_MAX_IDLE_CONNS", "HTTP_CLIENT_MAX_IDLE_CONNS_PER_HOST",
	"HTTP_CLIENT_IDLE_CONN_TIMEOUT", "HTTP_CLIENT_RETRY_MAX", "HTTP_CLIENT_RETRY_WAIT_MIN", "HTTP_CLIENT_RETRY_WAIT_MAX",
	"CORS_ALLOW_ORIGINS", "CORS_ALLOW_CREDENTIALS", "CORS_MAX_AGE",
}

// clearEnv unsets the given environment variables for the duration of the
// test, restoring whatever value (or absence) they had beforehand.
func clearEnv(t *testing.T, keys []string) {
	t.Helper()
	for _, key := range keys {
		key := key
		orig, wasSet := os.LookupEnv(key)
		require.NoError(t, os.Unsetenv(key))
		t.Cleanup(func() {
			if wasSet {
				_ = os.Setenv(key, orig)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

// ─── Load ───────────────────────────────────────────────────────────────────

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t, allConfigEnvKeys)

	cfg, err := Load()

	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "8080", cfg.Server.Port)
	assert.Equal(t, "0.0.0.0", cfg.Server.Host)
	assert.False(t, cfg.Server.SSL.Enabled)
	assert.Equal(t, "", cfg.Server.SSL.CertFile)
	assert.Equal(t, "", cfg.Server.SSL.KeyFile)

	assert.Equal(t, "local", cfg.App.Env)
	assert.Equal(t, "info", cfg.App.LogLevel)
	assert.Equal(t, "ecwl-marketing", cfg.App.Name)
	assert.Equal(t, "health", cfg.App.SkipLoggingPaths)

	assert.Equal(t, "", cfg.Search.BaseURL)
	assert.Equal(t, "", cfg.Search.APIKey)
	assert.Equal(t, "VARIATION_INDEX_DEV_ITTI-SHOPS", cfg.Search.VariationIndex)
	assert.Equal(t, "ITTI-SHOPS", cfg.Search.DefaultTenantID)

	assert.Equal(t, "ecwl-mcp-gateway", cfg.MCP.ServerName)
	assert.Equal(t, "1.0.0", cfg.MCP.ServerVersion)
	assert.Equal(t, "/mcp", cfg.MCP.Path)

	assert.Equal(t, "ecwl-marketing", cfg.NewRelic.AppName)
	assert.Equal(t, "", cfg.NewRelic.LicenseKey)

	assert.Equal(t, 3, cfg.CircuitBreaker.MaxRequests)
	assert.Equal(t, 60, cfg.CircuitBreaker.Interval)
	assert.Equal(t, 30, cfg.CircuitBreaker.Timeout)
	assert.InDelta(t, 0.6, cfg.CircuitBreaker.FailureRatio, 0.0001)
	assert.Equal(t, 5, cfg.CircuitBreaker.MinRequests)

	assert.Equal(t, 3, cfg.HttpClient.Timeout)
	assert.Equal(t, 100, cfg.HttpClient.MaxIdleConns)
	assert.Equal(t, 100, cfg.HttpClient.MaxIdleConnsPerHost)
	assert.Equal(t, 90, cfg.HttpClient.IdleConnTimeout)
	assert.Equal(t, 5, cfg.HttpClient.RetryMax)
	assert.Equal(t, 100, cfg.HttpClient.RetryWaitMin)
	assert.Equal(t, 2000, cfg.HttpClient.RetryWaitMax)

	assert.Equal(t, "*", cfg.CORS.AllowOrigins)
	assert.False(t, cfg.CORS.AllowCredentials)
	assert.Equal(t, 86400, cfg.CORS.MaxAge)
}

func TestLoad_OverridesFromEnv(t *testing.T) {
	clearEnv(t, allConfigEnvKeys)

	t.Setenv("SERVER_PORT", "9090")
	t.Setenv("SSL_ENABLED", "true")
	t.Setenv("APP_ENV", "production")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("SEARCH_DEFAULT_TENANT_ID", "OTHER-TENANT")
	t.Setenv("MCP_PATH", "/custom-mcp")
	t.Setenv("NEW_RELIC_LICENSE_KEY", "test-license-key")
	t.Setenv("CIRCUIT_BREAKER_FAILURE_RATIO", "0.75")
	t.Setenv("HTTP_CLIENT_RETRY_MAX", "7")
	t.Setenv("CORS_ALLOW_CREDENTIALS", "true")
	t.Setenv("CORS_MAX_AGE", "100")

	cfg, err := Load()

	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "9090", cfg.Server.Port)
	assert.True(t, cfg.Server.SSL.Enabled)
	assert.Equal(t, "production", cfg.App.Env)
	assert.Equal(t, "debug", cfg.App.LogLevel)
	assert.Equal(t, "OTHER-TENANT", cfg.Search.DefaultTenantID)
	assert.Equal(t, "/custom-mcp", cfg.MCP.Path)
	assert.Equal(t, "test-license-key", cfg.NewRelic.LicenseKey)
	assert.InDelta(t, 0.75, cfg.CircuitBreaker.FailureRatio, 0.0001)
	assert.Equal(t, 7, cfg.HttpClient.RetryMax)
	assert.True(t, cfg.CORS.AllowCredentials)
	assert.Equal(t, 100, cfg.CORS.MaxAge)
}

func TestLoad_InvalidEnvValueReturnsError(t *testing.T) {
	clearEnv(t, allConfigEnvKeys)
	t.Setenv("HTTP_CLIENT_TIMEOUT", "not-a-number")

	cfg, err := Load()

	assert.Nil(t, cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse config")
}

// ─── IsLocal / IsDevelopment / IsProduction ────────────────────────────────

func TestConfig_EnvironmentPredicates(t *testing.T) {
	tests := []struct {
		name            string
		env             string
		wantLocal       bool
		wantDevelopment bool
		wantProduction  bool
	}{
		{name: "local lowercase", env: "local", wantLocal: true},
		{name: "local mixed case", env: "Local", wantLocal: true},
		{name: "local uppercase", env: "LOCAL", wantLocal: true},
		{name: "development lowercase", env: "development", wantDevelopment: true},
		{name: "development uppercase", env: "DEVELOPMENT", wantDevelopment: true},
		{name: "production lowercase", env: "production", wantProduction: true},
		{name: "production uppercase", env: "PRODUCTION", wantProduction: true},
		{name: "unknown env", env: "staging"},
		{name: "empty env", env: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{App: AppConfig{Env: tt.env}}

			assert.Equal(t, tt.wantLocal, cfg.IsLocal())
			assert.Equal(t, tt.wantDevelopment, cfg.IsDevelopment())
			assert.Equal(t, tt.wantProduction, cfg.IsProduction())
		})
	}
}

// ─── CORSConfig.CORSAllowOrigins ───────────────────────────────────────────

func TestCORSConfig_CORSAllowOrigins(t *testing.T) {
	tests := []struct {
		name    string
		origins string
		want    []string
	}{
		{name: "wildcard", origins: "*", want: []string{"*"}},
		{name: "single origin", origins: "https://example.com", want: []string{"https://example.com"}},
		{
			name:    "multiple origins",
			origins: "https://a.com,https://b.com",
			want:    []string{"https://a.com", "https://b.com"},
		},
		{
			name:    "multiple origins with surrounding whitespace",
			origins: " https://a.com , https://b.com ",
			want:    []string{"https://a.com", "https://b.com"},
		},
		{name: "empty string yields no origins", origins: "", want: []string{}},
		{name: "only commas yields no origins", origins: " , , ", want: []string{}},
		{
			name:    "trailing comma is ignored",
			origins: "https://a.com,",
			want:    []string{"https://a.com"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &CORSConfig{AllowOrigins: tt.origins}

			got := cfg.CORSAllowOrigins()

			assert.Equal(t, tt.want, got)
		})
	}
}

// ─── SearchConfig.GetSearchDefaultTenantID ─────────────────────────────────

func TestSearchConfig_GetSearchDefaultTenantID(t *testing.T) {
	cfg := &SearchConfig{DefaultTenantID: "ITTI-SHOPS"}

	assert.Equal(t, "ITTI-SHOPS", cfg.GetSearchDefaultTenantID())
}
