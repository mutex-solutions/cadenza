package mcptools

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Count actual schema encodes, excluding AddTool's validation.
type countedSchema struct{ calls atomic.Int32 }

func (s *countedSchema) MarshalJSON() ([]byte, error) {
	s.calls.Add(1)
	return []byte(`{"type":"object"}`), nil
}

func TestListEncodesStaticSchemasOnce(t *testing.T) {
	ctx := t.Context()
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	Register(s, &fakeBackend{}, true)
	schema := new(countedSchema)
	s.AddTool(&mcp.Tool{Name: "probe", InputSchema: schema}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) { return nil, nil })
	a, b := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "unknown", Version: "1"}, nil).Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	schema.calls.Store(0)
	first, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs.ListTools(ctx, &mcp.ListToolsParams{Cursor: "invalid!"}); err == nil {
		t.Fatal("invalid cursor served from cache")
	}
	second, err := cs.ListTools(ctx, nil)
	if err != nil || !reflect.DeepEqual(first, second) || len(first.Tools) != len(ToolNames(true))+1 {
		t.Fatalf("different list: %v", err)
	}
	if got := schema.calls.Load(); got != 1 {
		t.Errorf("tools/list encoded a static schema %d times; want 1", got)
	}
}
