package routers

import (
	"log/slog"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/newrelic/go-agent/v3/newrelic"

	healthinput "github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/health"
	mcpinput "github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/mcp"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
	"github.com/ittidigital/ecwl-mcp-gateway/pkg/middleware"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
)

const (
	healthPath = "/health"
)

type Dependencies struct {
	Logger      *slog.Logger
	MCPHandler  *mcpinput.Handler
	NewRelicApp *newrelic.Application
}

func NewRouter(deps *Dependencies, cfg *config.Config) *echo.Echo {
	e := echo.New()

	e.HideBanner = true
	e.HidePort = true

	e.Use(middleware.LoggerWithHealthFilter(cfg.App.LogLevel, deps.Logger))
	e.Use(echoMiddleware.Recover())
	e.Use(echoMiddleware.RequestID())

	rawSkip := strings.Split(cfg.App.SkipLoggingPaths, ",")
	skipLogPaths := make([]string, 0, len(rawSkip))
	for _, p := range rawSkip {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		skipLogPaths = append(skipLogPaths, p)
	}

	e.Use(middleware.NewRelicMiddlewareWithSkip(deps.NewRelicApp, skipLogPaths))
	e.Use(middleware.NewCORSMiddleware(cfg.CORS.CORSAllowOrigins(), cfg.CORS.AllowCredentials, cfg.CORS.MaxAge))

	registerRoutes(e, deps, cfg)

	return e
}

func registerRoutes(e *echo.Echo, deps *Dependencies, cfg *config.Config) {
	healthHandler := &healthinput.HealthHandler{}
	registerHealth(e, healthHandler)
	registerMCP(e, cfg, deps.MCPHandler)
}

func registerHealth(e *echo.Echo, healthHandler *healthinput.HealthHandler) {
	e.GET(healthPath, healthHandler.Handle)
}

// registerMCP mounts the MCP Streamable HTTP transport. The same path serves
// GET (open/resume a session stream), POST (send messages) and DELETE
// (terminate a session), as defined by the MCP Streamable HTTP spec.
func registerMCP(e *echo.Echo, cfg *config.Config, mcpHandler *mcpinput.Handler) {
	handler := echo.WrapHandler(mcpHandler.HTTPHandler())
	e.Any(cfg.MCP.Path, handler)
}
