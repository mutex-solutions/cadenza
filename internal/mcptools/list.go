package mcptools

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The SDK supplies a fresh result for every request, including its cursor,
// cache policy and protocol-specific metadata. Only the immutable tools array
// is shared, scoped to one server (the local one has no upload tool).
type encodedList struct {
	*mcp.ListToolsResult
	Tools json.RawMessage `json:"tools"`
}

func encodeToolsOnce(next mcp.MethodHandler) mcp.MethodHandler {
	var once sync.Once
	var tools json.RawMessage
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		result, err := next(ctx, method, req)
		page, ok := result.(*mcp.ListToolsResult)
		if !ok || err != nil || page == nil || page.NextCursor != "" {
			return result, err
		}
		if list, ok := req.(*mcp.ListToolsRequest); !ok || (list.Params != nil && list.Params.Cursor != "") {
			return result, nil
		}
		once.Do(func() {
			data, err := json.Marshal(page.Tools)
			if err == nil {
				tools = kernel.PlainJSON(data)
			}
		})
		if tools == nil {
			return result, nil
		}
		return &encodedList{page, tools}, nil
	}
}
