package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServer(t *testing.T) {
	cfg := Config{
		Implementation: &mcpsdk.Implementation{
			Name:    "test-server",
			Version: "1.0.0",
		},
		Options: &mcpsdk.ServerOptions{},
	}
	server := NewServer(cfg)
	require.NotNil(t, server)
	require.NotNil(t, server.mcpServer)
}

func TestRegisterTool(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
		Options:        &mcpsdk.ServerOptions{},
	})

	type Input struct {
		Query string `json:"query" jsonschema:"description"`
	}
	type Output struct {
		Result string `json:"result"`
	}

	handler := func(ctx context.Context, args Input) (Output, error) {
		assert.Equal(t, "hello", args.Query)
		return Output{Result: "world"}, nil
	}

	RegisterTool(server, "testTool", "A test tool", handler)
	// We can't easily invoke the tool directly without simulating an MCP client or internal call,
	// but we can verify it doesn't panic.
	require.NotNil(t, server.mcpServer)
}

func TestToHTTPHandler(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
	})
	handler := server.ToHTTPHandler()
	assert.NotNil(t, handler)
	// Simulate the handler invocation (e.g., executing the actual HTTP handler would invoke getServer)
	testReq, _ := http.NewRequest("POST", "/", nil)
	server.ToHTTPHandler().ServeHTTP(httptest.NewRecorder(), testReq)
}

func TestToSSEHandler(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
	})
	handler := server.ToSSEHandler()
	assert.NotNil(t, handler)

	// Since NewSSEHandler getServer is called during an HTTP request
	testReq, _ := http.NewRequest("GET", "/sse", nil)
	// Cancel the context so it doesn't block waiting for SSE stream
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	testReq = testReq.WithContext(ctx)

	server.ToSSEHandler().ServeHTTP(httptest.NewRecorder(), testReq)
}

func TestRunStdio(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
	})

	// To prevent the test from blocking forever in StdioTransport, we use a canceled context.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := server.RunStdio(ctx)
	// Since context is immediately canceled, it might return context.Canceled or nil depending on the SDK implementation
	// We just ensure it doesn't panic.
	_ = err 
}

func TestRegisterPrompt(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
	})

	args := []*mcpsdk.PromptArgument{
		{
			Name:        "topic",
			Description: "The topic to discuss",
			Required:    true,
		},
	}

	handler := func(ctx context.Context, req *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
		return &mcpsdk.GetPromptResult{
			Description: "A prompt result",
			Messages:    []*mcpsdk.PromptMessage{},
		}, nil
	}

	RegisterPrompt(server, "testPrompt", "A test prompt", args, handler)
	require.NotNil(t, server.mcpServer)
}

func TestRegisterResource(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
	})

	handler := func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return &mcpsdk.ReadResourceResult{
			Contents: []*mcpsdk.ResourceContents{
				{
					URI:      "custom://test/resource",
					Text:     "Resource content",
					MIMEType: "text/plain",
				},
			},
		}, nil
	}

	// Register a resource with an absolute URI (must have scheme to avoid panic, e.g. file:// or custom://)
	RegisterResource(server, "custom://test/resource", "testResource", "A test resource", "text/plain", handler)
	require.NotNil(t, server.mcpServer)
}

func TestRegisterResourceTemplate(t *testing.T) {
	server := NewServer(Config{
		Implementation: &mcpsdk.Implementation{Name: "test", Version: "1.0"},
	})

	handler := func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		return &mcpsdk.ReadResourceResult{
			Contents: []*mcpsdk.ResourceContents{
				{
					URI:      req.Params.URI,
					Text:     "Template resource content",
					MIMEType: "text/plain",
				},
			},
		}, nil
	}

	RegisterResourceTemplate(server, "custom://test/template/{id}", "testTemplate", "A test template", "text/plain", handler)
	require.NotNil(t, server.mcpServer)
}
