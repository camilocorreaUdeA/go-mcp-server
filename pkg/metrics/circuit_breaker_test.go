package metrics

import (
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
)

func TestRecordCircuitBreakerStateChange(t *testing.T) {
	app := integrationsupport.NewBasicTestApp()

	// Test transitioning to Open
	RecordCircuitBreakerStateChange(app.Application, "myCB", "closed", "open", "production")

	app.ExpectMetrics(t, []integrationsupport.WantMetric{
		{Name: "Custom/" + MetricCircuitBreakerStateChange, Scope: "", Forced: nil, Data: []float64{1}},
		{Name: "Custom/" + MetricCircuitBreakerOpen, Scope: "", Forced: nil, Data: []float64{1}},
	})

	app.ExpectCustomEvents(t, []integrationsupport.WantEvent{
		{
			Intrinsics: map[string]interface{}{
				"type":      EventCircuitBreakerStateChange,
				"timestamp": integrationsupport.MatchAnything,
			},
			UserAttributes: map[string]interface{}{
				AttrCBName:      "myCB",
				AttrCBFromState: "closed",
				AttrCBToState:   "open",
				AttrEnvironment: "production",
			},
		},
	})
}

func TestRecordCircuitBreakerStateChange_HalfOpen(t *testing.T) {
	app := integrationsupport.NewBasicTestApp()

	RecordCircuitBreakerStateChange(app.Application, "myCB", "open", "half-open", "production")

	app.ExpectMetrics(t, []integrationsupport.WantMetric{
		{Name: "Custom/" + MetricCircuitBreakerStateChange, Scope: "", Forced: nil, Data: []float64{1}},
		{Name: "Custom/" + MetricCircuitBreakerHalfOpen, Scope: "", Forced: nil, Data: []float64{1}},
	})
}

func TestRecordCircuitBreakerStateChange_Closed(t *testing.T) {
	app := integrationsupport.NewBasicTestApp()

	RecordCircuitBreakerStateChange(app.Application, "myCB", "half-open", "closed", "production")

	app.ExpectMetrics(t, []integrationsupport.WantMetric{
		{Name: "Custom/" + MetricCircuitBreakerStateChange, Scope: "", Forced: nil, Data: []float64{1}},
		{Name: "Custom/" + MetricCircuitBreakerClosed, Scope: "", Forced: nil, Data: []float64{1}},
	})
}

func TestRecordCircuitBreakerStateChange_NilApp(t *testing.T) {
	// Should not panic
	RecordCircuitBreakerStateChange(nil, "myCB", "closed", "open", "production")
}
