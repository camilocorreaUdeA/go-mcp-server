package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newCORSTestContext(method, origin string) (echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(method, "/", nil)
	if origin != "" {
		req.Header.Set(echo.HeaderOrigin, origin)
	}
	rec := httptest.NewRecorder()
	e := echo.New()
	return e.NewContext(req, rec), rec
}

func TestNewCORSMiddleware_SimpleRequest_AllowedOrigin(t *testing.T) {
	mw := NewCORSMiddleware([]string{"https://example.com"}, false, 3600)

	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodGet, "https://example.com")

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.True(t, handlerCalled)
	assert.Equal(t, "https://example.com", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
}

func TestNewCORSMiddleware_SimpleRequest_DisallowedOrigin(t *testing.T) {
	mw := NewCORSMiddleware([]string{"https://example.com"}, false, 3600)

	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodGet, "https://not-allowed.com")

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.True(t, handlerCalled, "the handler still runs; CORS enforcement happens in the browser")
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
}

func TestNewCORSMiddleware_SimpleRequest_NoOriginHeader(t *testing.T) {
	mw := NewCORSMiddleware([]string{"https://example.com"}, false, 3600)

	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodGet, "")

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.True(t, handlerCalled, "non-browser requests without an Origin header should pass through")
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
}

func TestNewCORSMiddleware_SimpleRequest_WithCredentials(t *testing.T) {
	mw := NewCORSMiddleware([]string{"https://example.com"}, true, 3600)

	handler := func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodGet, "https://example.com")

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.Equal(t, "true", rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
}

func TestNewCORSMiddleware_WildcardOrigin(t *testing.T) {
	mw := NewCORSMiddleware([]string{"*"}, false, 3600)

	handler := func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodGet, "https://anything.example")

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.Equal(t, "*", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
}

func TestNewCORSMiddleware_PreflightRequest_AllowedOrigin(t *testing.T) {
	mw := NewCORSMiddleware([]string{"https://example.com"}, true, 3600)

	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodOptions, "https://example.com")
	c.Request().Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodPost)

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.False(t, handlerCalled, "echo's CORS middleware short-circuits preflight requests before next()")
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, "https://example.com", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	assert.Equal(t, "true", rec.Header().Get(echo.HeaderAccessControlAllowCredentials))
	assert.Equal(t, "3600", rec.Header().Get(echo.HeaderAccessControlMaxAge))

	allowMethods := rec.Header().Get(echo.HeaderAccessControlAllowMethods)
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		assert.Contains(t, allowMethods, m)
	}

	allowHeaders := rec.Header().Get(echo.HeaderAccessControlAllowHeaders)
	for _, h := range []string{echo.HeaderOrigin, echo.HeaderContentType, echo.HeaderAccept} {
		assert.Contains(t, allowHeaders, h)
	}
}

func TestNewCORSMiddleware_PreflightRequest_DisallowedOrigin(t *testing.T) {
	mw := NewCORSMiddleware([]string{"https://example.com"}, false, 3600)

	handlerCalled := false
	handler := func(c echo.Context) error {
		handlerCalled = true
		return c.String(http.StatusOK, "OK")
	}

	c, rec := newCORSTestContext(http.MethodOptions, "https://not-allowed.com")
	c.Request().Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodPost)

	err := mw(handler)(c)

	require.NoError(t, err)
	assert.False(t, handlerCalled)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
}
