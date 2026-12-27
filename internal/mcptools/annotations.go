// Hints for clients deciding when to ask their person before running a tool.

package mcptools

import "github.com/modelcontextprotocol/go-sdk/mcp"

func definition(name, description string) *mcp.Tool {
	a := &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}
	switch name {
	case "list", "artifacts", "hosts", "templates", "people", "trace":
		a.ReadOnlyHint = true
	case "archive", "withdraw", "note-save", "draw":
		a.DestructiveHint = new(true)
	case "share", uploadTool:
		a.OpenWorldHint = new(true)
	}
	return &mcp.Tool{Name: name, Description: description, Annotations: a}
}
