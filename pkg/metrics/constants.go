package metrics

const (
	MetricCircuitBreakerStateChange = "Custom/CircuitBreaker/StateChange"
	MetricCircuitBreakerOpen        = "Custom/CircuitBreaker/OpenTransitions"
	MetricCircuitBreakerHalfOpen    = "Custom/CircuitBreaker/HalfOpenTransitions"
	MetricCircuitBreakerClosed      = "Custom/CircuitBreaker/ClosedTransitions"
	EventCircuitBreakerStateChange  = "CircuitBreakerStateChange"

	AttrErrorType   = "errorType"
	AttrErrorStatus = "errorStatus"
	AttrCBName      = "cbName"
	AttrCBFromState = "fromState"
	AttrCBToState   = "toState"
	AttrEnvironment = "environment"
)
