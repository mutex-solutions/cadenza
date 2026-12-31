// A tool and the pictures it returns must use the same caller, chosen
// when the call runs rather than when the tool is registered.

package mcptools

import (
	"context"
	"log/slog"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

type tools struct {
	server *mcp.Server
	caller func(context.Context) Backend
	inputs inputSchemas
}

func add[In any](s tools, name, description string, fn func(context.Context, Backend, In) (any, error)) {
	addTool(s, definition(name, description), func(ctx context.Context, b Backend, in In) *mcp.CallToolResult {
		return Result(fn(ctx, b, in))
	})
}

func addTool[In any](s tools, tool *mcp.Tool, fn func(context.Context, Backend, In) *mcp.CallToolResult) {
	// A file read from a post may describe a drawing or filled block, but the upload and
	// post tools only accept plain files (media.FileRef.Validate).
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	switch tool.Name {
	case "post":
		delete(schema.Properties["file_refs"].Items.Properties, "drawing")
		delete(schema.Properties["file_refs"].Items.Properties, "block")
	case uploadTool:
		delete(schema.Properties["files"].Items.Properties, "drawing")
		delete(schema.Properties["files"].Items.Properties, "block")
	case "trace":
		// Omission means newest; an explicit null is not an integer.
		before := schema.Properties["before"]
		before.Type, before.Types = "integer", nil
	case "withdraw":
		ids := schema.Properties["ids"]
		ids.Type, ids.Types = "array", nil
		ids.MinItems, ids.MaxItems = new(1), new(200)
	}
	tool.InputSchema = schema
	s.inputs[tool.Name] = schema
	operation := "usecase." + tool.Name
	mcp.AddTool(s.server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (result *mcp.CallToolResult, _ any, _ error) {
		defer recoverTool(ctx, tool.Name, &result)
		ctx, end := tracework.Start(ctx, operation)
		defer end()
		b := s.caller(ctx)
		if b == nil {
			return Result(nil, kernel.Unauthorized("a Cadenza session is required")), nil, nil
		}
		return fn(ctx, b, in), nil, nil
	})
}

// The SDK runs tools in its own goroutines. Only the registered name is safe
// to log: even the panic value may contain the caller's data.
func recoverTool(ctx context.Context, name string, result **mcp.CallToolResult) {
	if recover() != nil {
		slog.ErrorContext(ctx, "MCP tool panicked", "tool", name)
		*result = Result(nil, kernel.Internal(nil, "the tool failed").WithFix("check what changed before trying again"))
	}
}
