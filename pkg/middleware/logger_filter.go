package middleware

import (
	"log/slog"
	"time"

	"github.com/labstack/echo/v4"
)

// LoggerWithHealthFilter skips heavy logging for /health and, when log level is debug,
// logs health checks with appLogger (or slog.Default if nil).
// Use c.Request().URL.Path because c.Path() is often empty before routing in early middleware.
func LoggerWithHealthFilter(logLevel string, appLogger *slog.Logger) echo.MiddlewareFunc {
	isDebug := logLevel == "debug"
	log := appLogger
	if log == nil {
		log = slog.Default()
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if c.Request().URL.Path == "/health" {
				start := time.Now()
				err := next(c)
				duration := time.Since(start)

				if isDebug {
					log.DebugContext(
						c.Request().Context(),
						"health check request",
						"method", c.Request().Method,
						"path", c.Request().URL.Path,
						"status", c.Response().Status,
						"latency", duration.String(),
						"latency_ms", duration.Milliseconds(),
						"remote_ip", c.RealIP(),
					)
				}

				return err
			}

			return next(c)
		}
	}
}
