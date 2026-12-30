package health

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

// serviceVersion is set at build time via -ldflags or defaults to "dev".
// Satisfies the `version` field in HealthResponse (OpenAPI §HealthResponse).
var serviceVersion = "dev"

// GET /health
// 200 → { status: "ok", version }
type HealthHandler struct {
}

// healthResponse mirrors the HealthResponse OpenAPI schema.
type healthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// Handle responds to GET /health.
func (h *HealthHandler) Handle(c echo.Context) error {
	return c.JSON(http.StatusOK, healthResponse{
		Status:  "ok",
		Version: serviceVersion,
	})
}
