package logger

import (
	"io"
	"log/slog"
	"os"

	"github.com/ittidigital/golang-lib-observability/logger/slogger"
	"github.com/newrelic/go-agent/v3/integrations/logcontext-v2/nrslog"
	"github.com/newrelic/go-agent/v3/newrelic"
)

// NewLogger creates a new structured logger with New Relic integration
func NewLogger(nrApp *newrelic.Application, logLevel string) *slog.Logger {
	level := parseLogLevel(logLevel)

	var handler slog.Handler

	if nrApp != nil {
		handler = nrslog.WrapHandler(nrApp, slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: level,
		}))
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: level,
		})
	}

	return slog.New(handler)
}

// NewJSONLogger creates a new JSON structured logger with New Relic integration
func NewJSONLogger(nrApp *newrelic.Application, output io.Writer, logLevel string) *slog.Logger {
	handlerOptions := &slog.HandlerOptions{
		Level: parseLogLevel(logLevel),
	}

	baseHandler := slog.NewJSONHandler(output, handlerOptions)

	var handler slog.Handler
	if nrApp != nil {
		handler = nrslog.WrapHandler(nrApp, baseHandler)
	} else {
		handler = baseHandler
	}

	return slog.New(slogger.ContextHandler{Handler: handler})
}

func parseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
