# ── Stage 1: Build ────────────────────────────────────────────────────────────
# syntax=docker/dockerfile:1
# Build stage
FROM golang:1.26.2-alpine3.22 AS builder

# Install git and ca-certificates for fetching modules over HTTPS during the build
RUN apk add --no-cache git ca-certificates  

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Set GOPRIVATE to allow private repositories
ENV GOPRIVATE=github.com/ittidigital/*

RUN --mount=type=secret,id=GH_ACCESS_TOKEN,required=false \
    set -eu; \
    token=""; \
    if [ -f /run/secrets/GH_ACCESS_TOKEN ]; then \
    token="$(cat /run/secrets/GH_ACCESS_TOKEN)"; \
    fi; \
    if [ -n "$token" ]; then \
    git config --global --add url."https://x-access-token:${token}@github.com/".insteadOf "https://github.com/"; \
    fi; \
    dl_ok=0; \
    go mod download || dl_ok=$?; \
    if [ -n "$token" ]; then \
    git config --global --unset-all url."https://x-access-token:${token}@github.com/".insteadOf || true; \
    fi; \
    exit "$dl_ok"


# Install swag for generating Swagger documentation (pinned version to match go.mod)
RUN go install github.com/swaggo/swag/cmd/swag@f676981e12b892b4a2c5f50cd3dbc96d469ca358

# Copy source code
COPY . .

# Generate Swagger documentation
RUN swag init -g cmd/api/main/main.go --output swagger --parseDependency --parseInternal

# Build the application
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -X 'github.com/ittidigital/ecwl-mcp-gateway/internal/adapters/input/http/health.serviceVersion=${VERSION}'" \
    -o ecwl-mcp-gateway cmd/api/main/main.go

# ── Stage 2: Runtime ─────────────────────────────────────────────────────────
FROM alpine:3.22

# Install ca-certificates for HTTPS requests and timezone data
RUN apk --no-cache add ca-certificates curl tzdata \
    && curl -o /usr/local/share/ca-certificates/global-bundle.crt https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem \
    && update-ca-certificates

# Create non-root user
RUN addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

# Set working directory
WORKDIR /app

# Copy binary from builder stage
COPY --from=builder /app/ecwl-mcp-gateway .

# Copy swagger documentation
COPY --from=builder /app/swagger ./swagger

# Copy swagger.json and swagger.yaml to doc.json and doc.yaml
RUN cp ./swagger/swagger.json ./swagger/doc.json && \
    cp ./swagger/swagger.yaml ./swagger/doc.yaml

# Change ownership to non-root user
RUN chown -R appuser:appgroup /app

# Switch to non-root user
USER appuser

# Expose port
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
    CMD curl -f http://localhost:8080/health || exit 1

# Run the application
CMD ["./ecwl-mcp-gateway"]
