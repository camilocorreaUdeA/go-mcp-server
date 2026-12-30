package middleware

import (
	"slices"

	httpMiddleware "github.com/ittidigital/golang-lib-observability/http/middlerwares/echoMiddlerwares"
	"github.com/labstack/echo/v4"
	"github.com/newrelic/go-agent/v3/integrations/nrecho-v4"
	"github.com/newrelic/go-agent/v3/newrelic"
)

// NewRelicMiddleware creates a New Relic middleware for Echo framework
func NewRelicMiddleware(app *newrelic.Application) echo.MiddlewareFunc {
	return nrecho.Middleware(app)
}

// NewRelicMiddlewareWithSkip creates a New Relic middleware that skips specific paths
// This prevents health checks and monitoring endpoints from appearing in New Relic
func NewRelicMiddlewareWithSkip(app *newrelic.Application, skipPaths []string) echo.MiddlewareFunc {
	if app == nil {
		return func(next echo.HandlerFunc) echo.HandlerFunc {
			return next
		}
	}

	nrMiddleware := httpMiddleware.ApplicationEchoMiddleware(app)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			path := c.Request().URL.Path

			// Check if current path should be skipped from New Relic
			if slices.Contains(skipPaths, path) {
				// Skip New Relic instrumentation for this request
				return next(c)
			}

			return nrMiddleware(next)(c)
		}
	}
}

// NewRelicApp creates a new New Relic application instance
func NewRelicApp(appName, licenseKey, environment string) (*newrelic.Application, error) {
	if licenseKey == "" {
		return nil, nil
	}

	return newrelic.NewApplication(
		newrelic.ConfigAppName(appName),
		newrelic.ConfigLicense(licenseKey),
		newrelic.ConfigDistributedTracerEnabled(true),
		newrelic.ConfigAppLogForwardingEnabled(true),
		newrelic.ConfigLabels(map[string]string{
			"environment": environment,
		}),
	)
}

// GetNewRelicTransaction retrieves the New Relic transaction from Echo context
func GetNewRelicTransaction(c echo.Context) *newrelic.Transaction {
	return nrecho.FromContext(c)
}

// LogWithNewRelic logs a message with attributes to New Relic transaction
func LogWithNewRelic(txn *newrelic.Transaction, level string, message string, attributes map[string]interface{}) {
	if txn == nil {
		return
	}

	switch level {
	case "error":
		txn.NoticeError(newrelic.Error{
			Message: message,
			Class:   "CustomError",
		})
	case "warn":
		txn.AddAttribute("warning", message)
	default:
		txn.AddAttribute("info", message)
	}

	for key, value := range attributes {
		txn.AddAttribute(key, value)
	}
}
