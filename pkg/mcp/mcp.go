package mcp

import (
	"context"
	"net/http"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Server abstrae la complejidad de la instancia del SDK de MCP.
type Server struct {
	mcpServer *mcpsdk.Server
}

// Config contiene las opciones de inicialización del servidor.
type Config struct {
	Implementation *mcpsdk.Implementation
	Options        *mcpsdk.ServerOptions
}

// NewServer crea una nueva abstracción del servidor MCP.
func NewServer(cfg Config) *Server {
	sdkServer := mcpsdk.NewServer(cfg.Implementation, cfg.Options)
	return &Server{
		mcpServer: sdkServer,
	}
}

// HandlerFunc define la firma genérica para los ejecutores de herramientas.
type HandlerFunc[In, Out any] func(ctx context.Context, args In) (Out, error)

// RegisterTool es un Helper Genérico que abstrae el tipado y la creación de herramientas.
func RegisterTool[In, Out any](s *Server, name, description string, handler HandlerFunc[In, Out]) {
	tool := &mcpsdk.Tool{
		Name:        name,
		Description: description,
	}

	mcpsdk.AddTool(s.mcpServer, tool, func(ctx context.Context, req *mcpsdk.CallToolRequest, args In) (*mcpsdk.CallToolResult, Out, error) {
		// Aquí puedes agregar Middleware global para todas las herramientas:
		// - Inyección de Tracing / OpenTelemetry
		// - Logging estandarizado
		// - Recovery de panics
		out, err := handler(ctx, args)
		return nil, out, err
	})
}

// ToHTTPHandler exporta el servidor como un http.Handler para Streamable HTTP.
func (s *Server) ToHTTPHandler() http.Handler {
	return mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		return s.mcpServer
	}, nil)
}

// ToSSEHandler exporta el servidor como un http.Handler para Server-Sent Events (SSE).
// SSE es ampliamente utilizado por clientes como Claude Desktop o Cursor para conectarse a servidores MCP remotos.
func (s *Server) ToSSEHandler() http.Handler {
	return mcpsdk.NewSSEHandler(func(r *http.Request) *mcpsdk.Server {
		return s.mcpServer
	}, nil)
}

// RunStdio ejecuta el servidor localmente a través de STDIO. Esta función bloquea la ejecución
// hasta que el cliente finalice la conexión o se cancele el contexto.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.mcpServer.Run(ctx, &mcpsdk.StdioTransport{})
}

// RegisterPrompt registra un Prompt en el servidor MCP.
func RegisterPrompt(s *Server, name, description string, args []*mcpsdk.PromptArgument, handler mcpsdk.PromptHandler) {
	prompt := &mcpsdk.Prompt{
		Name:        name,
		Description: description,
		Arguments:   args,
	}
	s.mcpServer.AddPrompt(prompt, handler)
}

// RegisterResource registra un Recurso (Resource) en el servidor MCP.
func RegisterResource(s *Server, uri, name, description, mimeType string, handler mcpsdk.ResourceHandler) {
	resource := &mcpsdk.Resource{
		URI:         uri,
		Name:        name,
		Description: description,
		MIMEType:    mimeType,
	}
	s.mcpServer.AddResource(resource, handler)
}

// RegisterResourceTemplate registra una plantilla de Recurso (ResourceTemplate) en el servidor MCP.
func RegisterResourceTemplate(s *Server, uriTemplate, name, description, mimeType string, handler mcpsdk.ResourceHandler) {
	template := &mcpsdk.ResourceTemplate{
		URITemplate: uriTemplate,
		Name:        name,
		Description: description,
		MIMEType:    mimeType,
	}
	s.mcpServer.AddResourceTemplate(template, handler)
}
