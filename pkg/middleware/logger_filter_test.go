package middleware

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return logger, &buf
}

func TestLoggerWithHealthFilter_NonHealthPath_AlwaysDelegates(t *testing.T) {
	tests := []struct {
		name     string
		logLevel string
	}{
		{name: "info level", logLevel: "info"},
		{name: "debug level", logLevel: "debug"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, buf := newTestLogger()
			mw := LoggerWithHealthFilter(tt.logLevel, logger)

			e := echo.New()
			handlerCalled := false
			handler := func(c echo.Context) error {
				handlerCalled = true
				return c.String(200, "OK")
			}

			req := httptest.NewRequest("GET", "/api/v1/products", nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			err := mw(handler)(c)

			require.NoError(t, err)
			assert.True(t, handlerCalled)
			assert.Empty(t, buf.String(), "non-health paths must never be logged by this middleware")
		})
	}
}

func TestLoggerWithHealthFilter_HealthPath_InfoLevel_NoDebugLog(t *testing.T) {
	logger, buf := newTestLogger()
	mw := LoggerWithHealthFilter("info", logger)

	e := echo.New()
	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(200, "OK")
	}

	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.True(t, handlerCalled)
	assert.Empty(t, buf.String(), "health checks must not be logged unless log level is debug")
}

func TestLoggerWithHealthFilter_HealthPath_DebugLevel_LogsRequest(t *testing.T) {
	logger, buf := newTestLogger()
	mw := LoggerWithHealthFilter("debug", logger)

	e := echo.New()
	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(200, "OK")
	}

	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.True(t, handlerCalled)

	logOutput := buf.String()
	assert.Contains(t, logOutput, "health check request")
	assert.Contains(t, logOutput, "method=GET")
	assert.Contains(t, logOutput, "path=/health")
	assert.Contains(t, logOutput, "status=200")
	assert.Contains(t, logOutput, "latency=")
	assert.Contains(t, logOutput, "latency_ms=")
	assert.Contains(t, logOutput, "remote_ip=")
}

func TestLoggerWithHealthFilter_HealthPath_DebugLevel_PropagatesHandlerError(t *testing.T) {
	logger, buf := newTestLogger()
	mw := LoggerWithHealthFilter("debug", logger)

	e := echo.New()
	wantErr := errors.New("boom")
	handler := func(c echo.Context) error {
		return wantErr
	}

	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := mw(handler)(c)

	assert.ErrorIs(t, err, wantErr)
	assert.Contains(t, buf.String(), "health check request")
}

func TestLoggerWithHealthFilter_NilLoggerFallsBackToDefault(t *testing.T) {
	var buf bytes.Buffer
	prevDefault := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(prevDefault)

	mw := LoggerWithHealthFilter("debug", nil)

	e := echo.New()
	handler := func(c echo.Context) error {
		return c.String(200, "OK")
	}

	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "health check request")
}
