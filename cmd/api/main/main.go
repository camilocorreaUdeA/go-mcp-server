// Command api is the ecwl-mcp-gateway entrypoint. It loads configuration,
// wires the application via container.Build, and serves the MCP Streamable
// HTTP transport (plus a health check) over HTTP.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/ittidigital/ecwl-mcp-gateway/cmd/api/container"
	"github.com/ittidigital/ecwl-mcp-gateway/internal/config"
)

const shutdownTimeout = 10 * time.Second

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger := newLogger(cfg)

	app, err := container.Build(context.Background(), cfg)
	if err != nil {
		logger.Error("failed to build application container", "error", err)
		os.Exit(1)
	}

	addr := fmt.Sprintf("%s:%s", cfg.Server.Host, cfg.Server.Port)
	go startServer(app.Router, cfg, addr, logger)

	logger.Info("server started", "address", addr, "mcp_path", cfg.MCP.Path)
	waitForShutdown(app.Router, logger)
}

func startServer(e *echo.Echo, cfg *config.Config, addr string, logger *slog.Logger) {
	var err error
	if cfg.Server.SSL.Enabled {
		err = e.StartTLS(addr, cfg.Server.SSL.CertFile, cfg.Server.SSL.KeyFile)
	} else {
		err = e.Start(addr)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped unexpectedly", "error", err)
		os.Exit(1)
	}
}

// waitForShutdown blocks until SIGINT/SIGTERM, then gracefully drains
// in-flight requests (including any open MCP Streamable HTTP sessions).
func waitForShutdown(e *echo.Echo, logger *slog.Logger) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	logger.Info("shutdown signal received, draining connections")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := e.Shutdown(shutdownCtx); err != nil {
		logger.Error("error during server shutdown", "error", err)
	}
}

func newLogger(cfg *config.Config) *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: parseLogLevel(cfg.App.LogLevel),
	})
	logger := slog.New(handler).With("app", cfg.App.Name, "env", cfg.App.Env)
	slog.SetDefault(logger)
	return logger
}

func parseLogLevel(level string) slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		return slog.LevelInfo
	}
	return l
}
