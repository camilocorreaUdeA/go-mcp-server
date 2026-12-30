package metrics

import (
	"net/http"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
)

func TestExternalOperation(t *testing.T) {
	tests := []struct {
		name         string
		externalName string
		endpointDesc string
		expected     string
	}{
		{
			name:         "basic",
			externalName: "myAPI",
			endpointDesc: "GET /users",
			expected:     "External/myAPI/get_/users",
		},
		{
			name:         "spaces",
			externalName: "otherAPI",
			endpointDesc: "  POST /data  ",
			expected:     "External/otherAPI/post_/data",
		},
		{
			name:         "empty",
			externalName: "empty",
			endpointDesc: "",
			expected:     "External/empty/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExternalOperation(tt.externalName, tt.endpointDesc)
			if got != tt.expected {
				t.Errorf("ExternalOperation() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestSegmentNilSafe(t *testing.T) {
	// Should not panic
	out := BeginOutboundHTTP(nil, "proc")
	if out.seg != nil {
		t.Error("expected nil segment for nil request")
	}

	out.SetResponse(nil)
	out.NoteTransportError()
	out.End()

	var nilOut *OutboundHTTP
	nilOut.SetResponse(nil)
	nilOut.NoteTransportError()
	nilOut.End()
}

func TestSegmentLifecycle(t *testing.T) {
	app := integrationsupport.NewBasicTestApp()
	txn := app.StartTransaction("testTxn")

	req, _ := http.NewRequest("GET", "http://example.com/test", nil)
	req = newrelic.RequestWithTransactionContext(req, txn)

	procedure := "External/example/get"
	out := BeginOutboundHTTP(req, procedure)

	if out == nil || out.seg == nil {
		t.Fatal("expected valid segment")
	}
	if out.seg.Procedure != procedure {
		t.Errorf("expected procedure %q, got %q", procedure, out.seg.Procedure)
	}

	resp := &http.Response{StatusCode: 200}
	out.SetResponse(resp)
	if out.seg.Response != resp {
		t.Error("expected response to be set")
	}

	out.End()
	txn.End()

	app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{
		{Name: "External/all", Scope: "", Forced: nil, Data: nil},
		{Name: "External/allOther", Scope: "", Forced: nil, Data: nil},
		{Name: "External/example.com/all", Scope: "", Forced: nil, Data: nil},
		// Procedure metric
		{Name: "External/example.com/http/" + procedure, Scope: "OtherTransaction/Go/testTxn", Forced: nil, Data: nil},
	})
}

func TestSegmentTransportError(t *testing.T) {
	app := integrationsupport.NewBasicTestApp()
	txn := app.StartTransaction("testTxn")

	req, _ := http.NewRequest("GET", "http://example.com/test", nil)
	req = newrelic.RequestWithTransactionContext(req, txn)

	out := BeginOutboundHTTP(req, "")
	out.NoteTransportError()
	out.End()
	txn.End()

	// Just checking it runs without panicking and doesn't break newrelic transaction
	app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{
		{Name: "External/example.com/all", Scope: "", Forced: nil, Data: nil},
		{Name: "External/example.com/http/GET", Scope: "OtherTransaction/Go/testTxn", Forced: nil, Data: nil},
	})
}
