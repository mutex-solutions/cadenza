// Each transport serves a fixed list for the lifetime of its server.

package mcptools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer keeps the SDK's logging capability but does not offer changes
// to the tool list. Clients that ask anyway get a method error.
func NewServer(version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "cadenza", Version: version}, &mcp.ServerOptions{
		Instructions: Instructions,
		Capabilities: &mcp.ServerCapabilities{
			Logging: &mcp.LoggingCapabilities{}, //nolint:staticcheck // preserve the SDK default for older clients
			Tools:   &mcp.ToolCapabilities{ListChanged: false},
		},
	})
	s.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "subscriptions/listen" {
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "Cadenza does not support subscriptions"}
			}
			return next(ctx, method, req)
		}
	})
	return s
}
