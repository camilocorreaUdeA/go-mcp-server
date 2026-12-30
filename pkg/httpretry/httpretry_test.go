package httpretry

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckRetry(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name          string
		ctx           context.Context
		resp          *http.Response
		err           error
		expectedRetry bool
		expectedError bool
	}{
		{
			name:          "Context canceled",
			ctx:           canceledCtx,
			resp:          nil,
			err:           nil,
			expectedRetry: false,
			expectedError: true,
		},
		{
			name:          "Transient connection reset (method unknown, structured error)",
			ctx:           context.Background(),
			resp:          nil,
			err:           errConnResetURL(),
			expectedRetry: true,
		},
		{
			name:          "Opaque string error not retried when method unknown",
			ctx:           context.Background(),
			resp:          nil,
			err:           errors.New("connection reset by peer"),
			expectedRetry: false,
		},
		{
			name:          "Context deadline on error value",
			ctx:           context.Background(),
			resp:          nil,
			err:           fmt.Errorf("wrapped: %w", context.DeadlineExceeded),
			expectedRetry: false,
			expectedError: true,
		},
		{
			name:          "TLS unknown authority (url.Error) not retried",
			ctx:           context.Background(),
			resp:          nil,
			err:           &url.Error{Op: "Get", URL: "https://x", Err: x509.UnknownAuthorityError{}},
			expectedRetry: false,
		},
		{
			name: "POST with transient connection reset retries",
			ctx:  context.Background(),
			resp: &http.Response{
				Request: httptest.NewRequest(http.MethodPost, exampleURL, nil),
			},
			err:           errConnResetURL(),
			expectedRetry: true,
		},
		{
			name: "POST with opaque transport error does not retry",
			ctx:  context.Background(),
			resp: &http.Response{
				Request: httptest.NewRequest(http.MethodPost, exampleURL, nil),
			},
			err:           errors.New("something failed"),
			expectedRetry: false,
		},
		{
			name: "GET with opaque error still retries (idempotent ambiguous)",
			ctx:  context.Background(),
			resp: &http.Response{
				Request: httptest.NewRequest(http.MethodGet, exampleURL, nil),
			},
			err:           errors.New("something failed"),
			expectedRetry: true,
		},
		{
			name: "Status 500 with nil Request is not retried",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Request:    nil,
			},
			err:           nil,
			expectedRetry: false,
		},
		{
			name:          "Nil response with nil error (Safety check)",
			ctx:           context.Background(),
			resp:          nil,
			err:           nil,
			expectedRetry: false,
		},
		{
			name: "Status 500 Internal Server Error (Idempotent GET)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Request:    &http.Request{Method: http.MethodGet},
			},
			err:           nil,
			expectedRetry: true,
		},
		{
			name: "Status 500 Internal Server Error (Post - should NOT retry)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Request:    &http.Request{Method: http.MethodPost},
			},
			err:           nil,
			expectedRetry: false,
		},
		{
			name: "Status 500 Internal Server Error (Patch - should NOT retry)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Request:    &http.Request{Method: http.MethodPatch},
			},
			err:           nil,
			expectedRetry: false,
		},
		{
			name: "Status 500 Internal Server Error (Put - Idempotent)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Request:    &http.Request{Method: http.MethodPut},
			},
			err:           nil,
			expectedRetry: true,
		},
		{
			name: "Status 502 Bad Gateway (GET)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusBadGateway,
				Request:    &http.Request{Method: http.MethodGet},
			},
			err:           nil,
			expectedRetry: true,
		},
		{
			name: "Status 408 Request Timeout (GET)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusRequestTimeout,
				Request:    &http.Request{Method: http.MethodGet},
			},
			err:           nil,
			expectedRetry: true,
		},
		{
			name: "Status 429 Too Many Requests (Should NOT retry per custom policy)",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Request:    &http.Request{Method: http.MethodGet},
			},
			err:           nil,
			expectedRetry: false,
		},
		{
			name: "Status 400 Bad Request",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusBadRequest,
				Request:    &http.Request{Method: http.MethodGet},
			},
			err:           nil,
			expectedRetry: false,
		},
		{
			name: "Status 200 OK",
			ctx:  context.Background(),
			resp: &http.Response{
				StatusCode: http.StatusOK,
				Request:    &http.Request{Method: http.MethodGet},
			},
			err:           nil,
			expectedRetry: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retry, err := CheckRetry(tt.ctx, tt.resp, tt.err)
			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expectedRetry, retry)
		})
	}
}

const exampleURL = "http://example.com"

func errConnResetURL() error {
	return &url.Error{
		Op:  "GET",
		URL: exampleURL,
		Err: &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET},
	}
}
