package metrics

import (
	"strings"

	"github.com/newrelic/go-agent/v3/newrelic"
)

// RecordCircuitBreakerStateChange sends New Relic metrics/events for state transitions.
// It is intentionally nil-safe so callers can invoke it in all environments.
func RecordCircuitBreakerStateChange(app *newrelic.Application, cbName, fromState, toState, environment string) {
	if app == nil {
		return
	}

	app.RecordCustomMetric(MetricCircuitBreakerStateChange, 1)
	app.RecordCustomMetric(metricByCircuitBreakerState(toState), 1)

	app.RecordCustomEvent(EventCircuitBreakerStateChange, map[string]interface{}{
		AttrCBName:      cbName,
		AttrCBFromState: fromState,
		AttrCBToState:   toState,
		AttrEnvironment: environment,
	})
}

func metricByCircuitBreakerState(toState string) string {
	switch strings.ToLower(toState) {
	case "open":
		return MetricCircuitBreakerOpen
	case "half-open":
		return MetricCircuitBreakerHalfOpen
	default:
		return MetricCircuitBreakerClosed
	}
}
