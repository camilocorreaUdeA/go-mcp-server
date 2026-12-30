package httpclient

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sony/gobreaker"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestCB() *gobreaker.CircuitBreaker {
	return gobreaker.NewCircuitBreaker(gobreaker.Settings{Name: "test"})
}

// ─── buildURL ───────────────────────────────────────────────────────────────

func TestBuildURL_NoParams(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{baseURL: "https://api.example.com"}
	got, err := c.buildURL("/products", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "https://api.example.com/products" {
		t.Errorf("url = %q", got)
	}
}

func TestBuildURL_WithParams(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{baseURL: "https://api.example.com"}
	got, err := c.buildURL("/search", map[string]string{"q": "shoes", "page": "1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(got, "https://api.example.com/search?") {
		t.Errorf("url prefix = %q", got)
	}
	if !strings.Contains(got, "q=shoes") {
		t.Errorf("missing q param: %q", got)
	}
	if !strings.Contains(got, "page=1") {
		t.Errorf("missing page param: %q", got)
	}
}

func TestBuildURL_EmptyParams(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{baseURL: "https://api.example.com"}
	got, err := c.buildURL("/path", map[string]string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(got, "?") {
		t.Errorf("empty params should not add '?': %q", got)
	}
}

func TestBuildURL_SpecialCharsEncoded(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{baseURL: "https://api.example.com"}
	got, err := c.buildURL("/search", map[string]string{"q": "red shoes & boots"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(got, "red+shoes") || !strings.Contains(got, "%26") || !strings.Contains(got, "boots") {
		t.Errorf("special chars not encoded properly: %q", got)
	}
}

// ─── createRequest ──────────────────────────────────────────────────────────

func TestCreateRequest_WithBody(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{logger: discardLogger()}
	body := []byte(`{"key":"value"}`)
	req, err := c.createRequest(context.Background(), http.MethodPost, "https://api.example.com/test", body, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != http.MethodPost {
		t.Errorf("Method = %q", req.Method)
	}
	if req.Header.Get(contentTypeHeader) != applicationJSON {
		t.Errorf("Content-Type = %q", req.Header.Get(contentTypeHeader))
	}
	if req.Header.Get(acceptHeader) != applicationJSON {
		t.Errorf("Accept = %q", req.Header.Get(acceptHeader))
	}
	if req.Header.Get(authorizationHeader) != "" {
		t.Error("Authorization should be empty without session token")
	}
	data, _ := io.ReadAll(req.Body)
	if string(data) != `{"key":"value"}` {
		t.Errorf("body = %q", string(data))
	}
}

func TestCreateRequest_NilBody(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{logger: discardLogger()}
	req, err := c.createRequest(context.Background(), http.MethodGet, "https://api.example.com/test", nil, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Body != nil && req.Body != http.NoBody {
		t.Error("body should be nil for nil input")
	}
}

func TestCreateRequest_WithSessionToken(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{logger: discardLogger()}
	req, err := c.createRequest(context.Background(), http.MethodGet, "https://api.example.com/test", nil, "tok-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "Bearer tok-123"
	if req.Header.Get(authorizationHeader) != want {
		t.Errorf("Authorization = %q, want %q", req.Header.Get(authorizationHeader), want)
	}
}

// ─── setStandardHeaders ─────────────────────────────────────────────────────

func TestSetStandardHeaders_NoToken(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	c.setStandardHeaders(req, "")

	if req.Header.Get(contentTypeHeader) != applicationJSON {
		t.Errorf("Content-Type = %q", req.Header.Get(contentTypeHeader))
	}
	if req.Header.Get(acceptHeader) != applicationJSON {
		t.Errorf("Accept = %q", req.Header.Get(acceptHeader))
	}
	if req.Header.Get(authorizationHeader) != "" {
		t.Error("Authorization should be empty")
	}
}

func TestSetStandardHeaders_WithToken(t *testing.T) {
	t.Parallel()
	c := &HttpResilientClient{}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	c.setStandardHeaders(req, "my-token")

	if req.Header.Get(authorizationHeader) != "Bearer my-token" {
		t.Errorf("Authorization = %q", req.Header.Get(authorizationHeader))
	}
}

// ─── UnmarshalResponse ──────────────────────────────────────────────────────

type testPayload struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestUnmarshalResponse_Success(t *testing.T) {
	t.Parallel()
	body := []byte(`{"name":"widget","count":42}`)
	got, err := UnmarshalResponse[testPayload](context.Background(), body, discardLogger(), "/test", "GET")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "widget" {
		t.Errorf("Name = %q", got.Name)
	}
	if got.Count != 42 {
		t.Errorf("Count = %d", got.Count)
	}
}

func TestUnmarshalResponse_InvalidJSON(t *testing.T) {
	t.Parallel()
	_, err := UnmarshalResponse[testPayload](context.Background(), []byte(`{invalid`), discardLogger(), "/test", "GET")
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestUnmarshalResponse_EmptyBody(t *testing.T) {
	t.Parallel()
	_, err := UnmarshalResponse[testPayload](context.Background(), []byte(``), discardLogger(), "/test", "GET")
	if err == nil {
		t.Fatal("expected error for empty body")
	}
}

func TestUnmarshalResponse_ExtraFields(t *testing.T) {
	t.Parallel()
	body := []byte(`{"name":"widget","count":1,"extra":"ignored"}`)
	got, err := UnmarshalResponse[testPayload](context.Background(), body, discardLogger(), "/test", "GET")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "widget" {
		t.Errorf("Name = %q", got.Name)
	}
}

// ─── NewHttpResilientClient ─────────────────────────────────────────────────

func TestNewHttpResilientClient(t *testing.T) {
	t.Parallel()
	cb := newTestCB()
	httpClient := &http.Client{}
	logger := discardLogger()

	client, err := NewHttpResilientClient("https://api.example.com", logger, cb, httpClient)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.baseURL != "https://api.example.com" {
		t.Errorf("baseURL = %q", client.baseURL)
	}
	if client.circuitBreaker != cb {
		t.Error("circuitBreaker not set")
	}
	if client.client != httpClient {
		t.Error("client not set")
	}
	if client.logger != logger {
		t.Error("logger not set")
	}
}

// ─── ExecuteRequest (integration with httptest) ─────────────────────────────

func TestExecuteRequest_Success(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.Header.Get(contentTypeHeader) != applicationJSON {
			t.Errorf("Content-Type = %q", r.Header.Get(contentTypeHeader))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"result":"ok"}`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	body, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:   http.MethodPost,
		Endpoint: "/test",
		Body:     map[string]string{"key": "value"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != `{"result":"ok"}` {
		t.Errorf("body = %q", string(body))
	}
}

func TestExecuteRequest_NeedsAuth_NoToken(t *testing.T) {
	t.Parallel()
	client, _ := NewHttpResilientClient("https://api.example.com", discardLogger(), newTestCB(), &http.Client{})
	_, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:    http.MethodGet,
		Endpoint:  "/secure",
		NeedsAuth: true,
	})
	if err == nil {
		t.Fatal("expected error for missing session token")
	}
	if !strings.Contains(err.Error(), "session token is required") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestExecuteRequest_NeedsAuth_WithToken(t *testing.T) {
	t.Parallel()
	var capturedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get(authorizationHeader)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	_, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:       http.MethodGet,
		Endpoint:     "/secure",
		NeedsAuth:    true,
		SessionToken: "tok-abc",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedAuth != "Bearer tok-abc" {
		t.Errorf("Authorization = %q", capturedAuth)
	}
}

func TestExecuteRequest_ModifyHeaders(t *testing.T) {
	t.Parallel()
	var capturedKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedKey = r.Header.Get("X-API-Key")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	_, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:   http.MethodGet,
		Endpoint: "/test",
		ModifyHeaders: func(h http.Header) {
			h.Set("X-API-Key", "my-key")
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedKey != "my-key" {
		t.Errorf("X-API-Key = %q", capturedKey)
	}
}

func TestExecuteRequest_QueryParams(t *testing.T) {
	t.Parallel()
	var capturedQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	_, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:      http.MethodGet,
		Endpoint:    "/search",
		QueryParams: map[string]string{"q": "shoes"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(capturedQuery, "q=shoes") {
		t.Errorf("query = %q", capturedQuery)
	}
}

func TestExecuteRequest_RequestBodySent(t *testing.T) {
	t.Parallel()
	var capturedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		capturedBody = string(data)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	payload := map[string]int{"count": 5}
	_, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:   http.MethodPost,
		Endpoint: "/create",
		Body:     payload,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var decoded map[string]int
	if err := json.Unmarshal([]byte(capturedBody), &decoded); err != nil {
		t.Fatalf("unmarshal captured body: %v", err)
	}
	if decoded["count"] != 5 {
		t.Errorf("body count = %d", decoded["count"])
	}
}

// ─── makeHTTPRequest: status validation ─────────────────────────────────────

func TestExecuteRequest_ValidStatuses_Accepted(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"new"}`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	body, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:   http.MethodPost,
		Endpoint: "/create",
	}, http.StatusCreated, http.StatusOK)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(body) != `{"id":"new"}` {
		t.Errorf("body = %q", string(body))
	}
}

func TestExecuteRequest_ValidStatuses_Rejected(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`error`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	_, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:   http.MethodGet,
		Endpoint: "/fail",
	}, http.StatusOK)
	if err == nil {
		t.Fatal("expected error for invalid status code")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error = %q, should contain status code", err.Error())
	}
}

func TestExecuteRequest_NoValidStatuses_AnyAccepted(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`not found`))
	}))
	defer server.Close()

	client, _ := NewHttpResilientClient(server.URL, discardLogger(), newTestCB(), server.Client())
	body, err := client.ExecuteRequest(context.Background(), RequestOptions{
		Method:   http.MethodGet,
		Endpoint: "/missing",
	})
	if err != nil {
		t.Fatalf("expected no error when no valid statuses specified, got: %v", err)
	}
	if string(body) != "not found" {
		t.Errorf("body = %q", string(body))
	}
}

// ─── Constants ──────────────────────────────────────────────────────────────

func TestConstants(t *testing.T) {
	t.Parallel()
	if contentTypeHeader != "Content-Type" {
		t.Errorf("contentTypeHeader = %q", contentTypeHeader)
	}
	if applicationJSON != "application/json" {
		t.Errorf("applicationJSON = %q", applicationJSON)
	}
	if acceptHeader != "Accept" {
		t.Errorf("acceptHeader = %q", acceptHeader)
	}
	if authorizationHeader != "Authorization" {
		t.Errorf("authorizationHeader = %q", authorizationHeader)
	}
	if bearerPrefix != "Bearer " {
		t.Errorf("bearerPrefix = %q", bearerPrefix)
	}
}

// ─── RequestOptions struct ──────────────────────────────────────────────────

func TestRequestOptions_Defaults(t *testing.T) {
	t.Parallel()
	opts := RequestOptions{}
	if opts.Method != "" {
		t.Errorf("Method = %q", opts.Method)
	}
	if opts.NeedsAuth {
		t.Error("NeedsAuth default should be false")
	}
	if opts.ModifyHeaders != nil {
		t.Error("ModifyHeaders default should be nil")
	}
}
