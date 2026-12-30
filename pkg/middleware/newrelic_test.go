package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testLicenseKey      = "0123456789012345678901234567890123456789"
	testNewRelicAppName = "test-app"
	pathHealth          = "/health"
)

func testNewRelicApplication(t *testing.T) *newrelic.Application {
	t.Helper()

	app, err := NewRelicApp(testNewRelicAppName, testLicenseKey, "test")
	require.NoError(t, err)
	if app == nil {
		t.Skip("New Relic app is nil, skipping")
	}

	return app
}

func TestNewRelicApp(t *testing.T) {
	tests := []struct {
		name       string
		appName    string
		licenseKey string
		wantNil    bool
	}{
		{
			name:       "valid app with license key",
			appName:    testNewRelicAppName,
			licenseKey: testLicenseKey,
			wantNil:    false,
		},
		{
			name:       "app without license key (disabled)",
			appName:    testNewRelicAppName,
			licenseKey: "",
			wantNil:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, err := NewRelicApp(tt.appName, tt.licenseKey, "test")
			require.NoError(t, err)

			if tt.wantNil {
				assert.Nil(t, app)
				return
			}

			assert.NotNil(t, app)
		})
	}
}

func TestNewRelicMiddleware(t *testing.T) {
	app := testNewRelicApplication(t)
	mw := NewRelicMiddleware(app)
	assert.NotNil(t, mw)
}

func TestGetNewRelicTransaction(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	txn := GetNewRelicTransaction(c)
	assert.Nil(t, txn)
}

func TestLogWithNewRelic(t *testing.T) {
	app := testNewRelicApplication(t)

	txn := app.StartTransaction("test-transaction")
	defer txn.End()

	testCases := []struct {
		level      string
		message    string
		attributes map[string]interface{}
	}{
		{
			level:   "info",
			message: "Test info message",
			attributes: map[string]interface{}{
				"test": "value",
			},
		},
		{
			level:   "warn",
			message: "Test warning message",
			attributes: map[string]interface{}{
				"warning": "test",
			},
		},
		{
			level:   "error",
			message: "Test error message",
			attributes: map[string]interface{}{
				"error": "test",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.level, func(t *testing.T) {
			LogWithNewRelic(txn, tc.level, tc.message, tc.attributes)
		})
	}

	LogWithNewRelic(nil, "info", "test", nil)
}

func TestNewRelicMiddlewareWithSkipNilApp(t *testing.T) {
	mw := NewRelicMiddlewareWithSkip(nil, []string{pathHealth})
	require.NotNil(t, mw)

	e := echo.New()
	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(200, "OK")
	}

	req := httptest.NewRequest("GET", "/api/v1/users", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := mw(handler)(c)
	require.NoError(t, err)
	assert.True(t, handlerCalled)
}

func TestNewRelicMiddlewareWithSkip(t *testing.T) {
	app := testNewRelicApplication(t)
	skipPaths := []string{pathHealth}

	tests := []struct {
		name          string
		path          string
		wantHandlerOK bool
	}{
		{
			name:          "skipped path health",
			path:          pathHealth,
			wantHandlerOK: true,
		},
		{
			name:          "non-skipped path delegates to inner middleware",
			path:          "/api/v1/order",
			wantHandlerOK: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			mw := NewRelicMiddlewareWithSkip(app, skipPaths)

			handlerCalled := false
			handler := func(c echo.Context) error {
				handlerCalled = true
				return c.String(200, "OK")
			}

			req := httptest.NewRequest("GET", tt.path, nil)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			err := mw(handler)(c)
			require.NoError(t, err)
			assert.True(t, handlerCalled, "handler must run for path %q", tt.path)
		})
	}
}
