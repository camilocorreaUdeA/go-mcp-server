package metrics

import (
	"net/http"
	"strings"

	"github.com/newrelic/go-agent/v3/newrelic"
)

// OutboundHTTP wraps a New Relic ExternalSegment (host, URL, status, DT headers on the request).
type OutboundHTTP struct {
	seg *newrelic.ExternalSegment
}

// BeginOutboundHTTP starts external HTTP instrumentation when a transaction is present on req.Context()
// (see newrelic.StartExternalSegment). It adds distributed tracing headers to req.
// procedure is optional; when non-empty it is stored as ExternalSegment.Procedure for low-cardinality rollup.
func BeginOutboundHTTP(req *http.Request, procedure string) *OutboundHTTP {
	if req == nil {
		return &OutboundHTTP{}
	}
	seg := newrelic.StartExternalSegment(nil, req)
	if procedure != "" {
		seg.Procedure = procedure
	}
	return &OutboundHTTP{seg: seg}
}

// SetResponse records the HTTP response for status and external metrics. Safe to call with nil resp.
func (o *OutboundHTTP) SetResponse(resp *http.Response) {
	if o == nil || o.seg == nil || resp == nil {
		return
	}
	o.seg.Response = resp
}

// NoteTransportError marks the segment when the client fails before an HTTP response (no status line).
func (o *OutboundHTTP) NoteTransportError() {
	if o == nil || o.seg == nil {
		return
	}
	o.seg.SetStatusCode(0)
}

// End finishes the segment. Call once, typically deferred right after BeginOutboundHTTP.
func (o *OutboundHTTP) End() {
	if o == nil || o.seg == nil {
		return
	}
	o.seg.End()
}

// ExternalOperation builds a stable procedure label from an operation description (not a URL with dynamic ids).
func ExternalOperation(externalName string, endpointDesc string) string {
	n := strings.ToLower(strings.TrimSpace(endpointDesc))
	n = strings.ReplaceAll(n, " ", "_")
	return "External/" + externalName + "/" + n
}
