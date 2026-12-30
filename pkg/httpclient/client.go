package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	metrics "github.com/ittidigital/ecwl-mcp-gateway/pkg/metrics"
	"github.com/sony/gobreaker"
)

const (
	contentTypeHeader   = "Content-Type"
	applicationJSON     = "application/json"
	acceptHeader        = "Accept"
	authorizationHeader = "Authorization"
	bearerPrefix        = "Bearer "
)

var (
	invalidURLMsg          = "invalid URL: %w"
	failedCreateRequestMsg = "failed to create request: %w"
	failedCloseResponseMsg = "failed to close response: %w"
	failedReadResponseMsg  = "failed to read response: %w"
	failedMakeRequestMsg   = "failed to make request: %w"
)

type HttpResilientClient struct {
	baseURL        string
	client         *http.Client
	circuitBreaker *gobreaker.CircuitBreaker
	logger         *slog.Logger
}

type responseBytes struct {
	Body   []byte
	Status int
}

type RequestOptions struct {
	Method        string
	Endpoint      string
	QueryParams   map[string]string
	Body          any
	SessionToken  string
	NeedsAuth     bool
	EndpointDesc  string
	ModifyHeaders func(http.Header)
}

func NewHttpResilientClient(baseURL string, logger *slog.Logger,
	circuitBreaker *gobreaker.CircuitBreaker, httpClient *http.Client) (*HttpResilientClient, error) {

	return &HttpResilientClient{
		baseURL:        baseURL,
		logger:         logger,
		client:         httpClient,
		circuitBreaker: circuitBreaker,
	}, nil
}

func (c *HttpResilientClient) ExecuteRequest(ctx context.Context, opts RequestOptions, validStatuses ...int) ([]byte, error) {
	url, err := c.buildURL(opts.Endpoint, opts.QueryParams)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to build URL", "error", err)
		return nil, fmt.Errorf("failed to build URL: %w", err)
	}

	var requestBody []byte
	if opts.Body != nil {
		requestBody, err = json.Marshal(opts.Body)
		if err != nil {
			c.logger.ErrorContext(ctx, "failed to marshal request", "error", err)
			return nil, fmt.Errorf("failed to marshal request: %w", err)
		}
	}

	sessionToken := opts.SessionToken
	if opts.NeedsAuth && sessionToken == "" {
		c.logger.ErrorContext(ctx, "session token is required", "error", errors.New("session token is required"))
		return nil, errors.New("session token is required")

	}

	httpReq, err := c.createRequest(ctx, opts.Method, url, requestBody, sessionToken)
	if err != nil {
		c.logger.ErrorContext(ctx, "failed to create request", "error", err)
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if opts.ModifyHeaders != nil {
		opts.ModifyHeaders(httpReq.Header)
	}

	response, status, err := c.doRequest(httpReq, metrics.ExternalOperation("httpclient", opts.EndpointDesc), validStatuses...)
	if err != nil {
		c.logger.ErrorContext(ctx, fmt.Sprintf("api call to %s endpoint failed", opts.EndpointDesc),
			"url", url,
			"status", status,
			"error", err,
		)
		return nil, err
	}

	return response, nil
}

func (c *HttpResilientClient) buildURL(endpoint string, queryParams map[string]string) (string, error) {
	fullURL := c.baseURL + endpoint
	if _, err := url.Parse(fullURL); err != nil {
		return "", fmt.Errorf(invalidURLMsg, err)
	}

	if len(queryParams) > 0 {
		params := url.Values{}
		for key, value := range queryParams {
			params.Add(key, value)
		}
		fullURL = fmt.Sprintf("%s?%s", fullURL, params.Encode())
	}
	return fullURL, nil
}

func (c *HttpResilientClient) createRequest(ctx context.Context, method, url string, body []byte, sessionToken string) (*http.Request, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewBuffer(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf(failedCreateRequestMsg, err)
	}

	c.setStandardHeaders(req, sessionToken)
	return req, nil
}

func (c *HttpResilientClient) setStandardHeaders(req *http.Request, sessionToken string) {
	req.Header.Set(contentTypeHeader, applicationJSON)
	req.Header.Set(acceptHeader, applicationJSON)
	if sessionToken != "" {
		req.Header.Set(authorizationHeader, bearerPrefix+sessionToken)
	}
}

func UnmarshalResponse[T any](ctx context.Context, body []byte, logger *slog.Logger, endpoint, method string) (*T, error) {
	var response T
	if err := json.Unmarshal(body, &response); err != nil {
		logMsg := fmt.Sprintf("failed to decode response body after calling %s %s: %v", method, endpoint, err)
		logger.WarnContext(ctx, logMsg)
		return nil, fmt.Errorf("%s", logMsg)
	}
	return &response, nil
}

func (c *HttpResilientClient) doRequest(httpReq *http.Request, nrProcedure string, validStatuses ...int) ([]byte, int, error) {
	ext := metrics.BeginOutboundHTTP(httpReq, nrProcedure)
	defer ext.End()

	result, err := c.circuitBreaker.Execute(func() (any, error) {
		response, err := c.makeHTTPRequest(ext, httpReq, validStatuses...)
		if err != nil {
			return nil, err
		}
		return response, nil
	})
	if err != nil {
		return nil, 0, err
	}
	rb, ok := result.(*responseBytes)
	if !ok || rb == nil {
		return nil, 0, fmt.Errorf("unexpected response type")
	}
	return rb.Body, rb.Status, nil
}

func (c *HttpResilientClient) makeHTTPRequest(ext *metrics.OutboundHTTP, httpReq *http.Request, validStatuses ...int) (*responseBytes, error) {
	response, err := c.client.Do(httpReq)
	if err != nil {
		ext.NoteTransportError()
		c.logger.ErrorContext(httpReq.Context(), "HTTP transport error",
			"method", httpReq.Method,
			"path", httpReq.URL.Path,
			"error", err,
		)
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf(failedMakeRequestMsg, err)
		}
		return nil, fmt.Errorf(failedMakeRequestMsg, err)
	}
	ext.SetResponse(response)
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			c.logger.Error(failedCloseResponseMsg, "error", closeErr)
		}
	}()

	apiResponse, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf(failedReadResponseMsg, err)
	}

	if len(validStatuses) > 0 {
		ok := slices.Contains(validStatuses, response.StatusCode)
		if !ok {
			return nil, fmt.Errorf("invalid status code: %d", response.StatusCode)
		}
	}

	return &responseBytes{Body: apiResponse, Status: response.StatusCode}, nil
}
