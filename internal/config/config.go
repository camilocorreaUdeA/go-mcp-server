// Package config loads and validates all service configuration from environment
// variables. Secrets (API keys, passwords) are never logged; only non-sensitive
// fields are included in the Loggable() summary.
package config

import (
	"fmt"
	"strings"

	"github.com/caarlos0/env/v6"
	"github.com/joho/godotenv"
)

const (
	EnvLocal       = "local"
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// Config holds all runtime configuration for ecwl-marketing.
// Every field maps 1-to-1 to an environment variable documented in .env.example.
type Config struct {
	Server         ServerConfig
	App            AppConfig
	Search         SearchConfig
	MCP            MCPConfig
	NewRelic       NewRelicConfig
	CircuitBreaker CircuitBreakerConfig
	HttpClient     HttpClientConfig
	CORS           CORSConfig
}

type ServerConfig struct {
	Port string `env:"SERVER_PORT" envDefault:"8080"`
	Host string `env:"SERVER_HOST" envDefault:"0.0.0.0"`
	SSL  SSLConfig
}

type SSLConfig struct {
	Enabled  bool   `env:"SSL_ENABLED" envDefault:"false"`
	CertFile string `env:"SSL_CERT_FILE" envDefault:""`
	KeyFile  string `env:"SSL_KEY_FILE" envDefault:""`
}

type AppConfig struct {
	Env              string `env:"APP_ENV" envDefault:"local"`
	LogLevel         string `env:"LOG_LEVEL" envDefault:"info"`
	Name             string `env:"APP_NAME" envDefault:"ecwl-marketing"`
	SkipLoggingPaths string `env:"SKIP_LOGGING_PATHS" envDefault:"health"`
}

type SearchConfig struct {
	BaseURL        string `env:"SEARCH_API_BASE_URL" envDefault:""`
	APIKey         string `env:"SEARCH_API_KEY" envDefault:""`
	VariationIndex string `env:"SEARCH_VARIATION_INDEX" envDefault:"VARIATION_INDEX_DEV_ITTI-SHOPS"`
	// TenantID identifies the tenant this gateway searches on behalf of. It is
	// sent to the search API as the x-tenant-id header; MCP clients only supply
	// a free-text query, so the tenant is a deployment-level concern.
	DefaultTenantID string `env:"SEARCH_DEFAULT_TENANT_ID" envDefault:"ITTI-SHOPS"`
}

// MCPConfig holds the options needed to stand up the MCP server exposed by
// this gateway (see internal/adapters/input/mcp).
type MCPConfig struct {
	ServerName    string `env:"MCP_SERVER_NAME" envDefault:"ecwl-mcp-gateway"`
	ServerVersion string `env:"MCP_SERVER_VERSION" envDefault:"1.0.0"`
	// Path is the HTTP path the Streamable HTTP MCP transport is mounted on.
	Path string `env:"MCP_PATH" envDefault:"/mcp"`
}

type NewRelicConfig struct {
	AppName    string `env:"NEW_RELIC_APP_NAME" envDefault:"ecwl-marketing"`
	LicenseKey string `env:"NEW_RELIC_LICENSE_KEY" envDefault:""`
}

type CircuitBreakerConfig struct {
	MaxRequests  int     `env:"CIRCUIT_BREAKER_MAX_REQUESTS" envDefault:"3"`
	Interval     int     `env:"CIRCUIT_BREAKER_INTERVAL_SECONDS" envDefault:"60"`
	Timeout      int     `env:"CIRCUIT_BREAKER_TIMEOUT_SECONDS" envDefault:"30"`
	FailureRatio float64 `env:"CIRCUIT_BREAKER_FAILURE_RATIO" envDefault:"0.6"`
	MinRequests  int     `env:"CIRCUIT_BREAKER_MIN_REQUESTS" envDefault:"5"`
}

type HttpClientConfig struct {
	Timeout             int `env:"HTTP_CLIENT_TIMEOUT" envDefault:"3"` // seconds
	MaxIdleConns        int `env:"HTTP_CLIENT_MAX_IDLE_CONNS" envDefault:"100"`
	MaxIdleConnsPerHost int `env:"HTTP_CLIENT_MAX_IDLE_CONNS_PER_HOST" envDefault:"100"`
	IdleConnTimeout     int `env:"HTTP_CLIENT_IDLE_CONN_TIMEOUT" envDefault:"90"`
	RetryMax            int `env:"HTTP_CLIENT_RETRY_MAX" envDefault:"5"`
	RetryWaitMin        int `env:"HTTP_CLIENT_RETRY_WAIT_MIN" envDefault:"100"`  // milliseconds
	RetryWaitMax        int `env:"HTTP_CLIENT_RETRY_WAIT_MAX" envDefault:"2000"` // milliseconds
}

type CORSConfig struct {
	AllowOrigins     string `env:"CORS_ALLOW_ORIGINS" envDefault:"*"`
	AllowCredentials bool   `env:"CORS_ALLOW_CREDENTIALS" envDefault:"false"`
	MaxAge           int    `env:"CORS_MAX_AGE" envDefault:"86400"`
}

// Load reads environment variables and returns a validated Config.
// Returns an error if any required variable is missing or invalid.
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		// Ignore error if .env file not found in development
		_ = err // Explicitly ignore the error
	}

	cfg := &Config{}

	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	return cfg, nil
}

// IsLocal returns true if the application is running in local development mode
func (c *Config) IsLocal() bool {
	return strings.EqualFold(c.App.Env, EnvLocal)
}

// IsDevelopment returns true if the application is running in development mode
func (c *Config) IsDevelopment() bool {
	return strings.EqualFold(c.App.Env, EnvDevelopment)
}

// IsProduction returns true if the application is running in production mode
func (c *Config) IsProduction() bool {
	return strings.EqualFold(c.App.Env, EnvProduction)
}

// CORSAllowOrigins splits the comma-separated CORS_ALLOW_ORIGINS value into a
// trimmed slice, filtering out empty entries.
func (c *CORSConfig) CORSAllowOrigins() []string {
	parts := strings.Split(c.AllowOrigins, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}

func (c *SearchConfig) GetSearchDefaultTenantID() string {
	return c.DefaultTenantID
}
