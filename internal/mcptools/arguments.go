package mcptools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type inputSchemas map[string]*jsonschema.Schema

// readableArgumentErrors rewrites the SDK's raw schema errors for tool
// arguments ("validating root: unexpected additional properties") into
// what an agent can act on: which argument is unknown or missing.
func (schemas inputSchemas) readableArgumentErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok {
				normalizeIntegers(schemas[p.Name], p)
			}
		}
		res, err := next(ctx, method, req)
		r, ok := res.(*mcp.CallToolResult)
		if err != nil || !ok || !r.IsError || len(r.Content) != 1 {
			return res, err
		}
		t, ok := r.Content[0].(*mcp.TextContent)
		if !ok || !strings.HasPrefix(t.Text, `validating "arguments"`) {
			return res, err
		}
		if n := plainQuestionIn(req); n > 0 {
			t.Text = errorText(plainQuestion("questions", n))
			return r, nil
		}
		t.Text = schemas.problem(req)
		return r, nil
	}
}

func (schemas inputSchemas) problem(req mcp.Request) string {
	const fallback = "these arguments don't fit this tool; see its input schema in tools/list"
	p, ok := req.GetParams().(*mcp.CallToolParamsRaw)
	if !ok || schemas[p.Name] == nil {
		return fallback
	}
	var args map[string]any
	dec := json.NewDecoder(bytes.NewReader(p.Arguments))
	dec.UseNumber()
	if len(p.Arguments) > 0 && dec.Decode(&args) != nil {
		return fallback
	}
	if detail := fieldProblem(schemas[p.Name], args, ""); detail != "" {
		return detail
	}
	return fallback
}

// The SDK reports the schema, not which item failed. Only walk declared
// fields of rejected calls; never include the offending value in the error.
func fieldProblem(s *jsonschema.Schema, v any, path string) string {
	switch {
	case s.Properties != nil:
		return objectProblem(s, v, path)
	case s.Items != nil:
		return arrayProblem(s, v, path)
	case s.Type == "object":
		if _, ok := v.(map[string]any); !ok {
			return notAnObject(v, path)
		}
	case s.Type == "string":
		if _, ok := v.(string); !ok {
			return path + " must be a string"
		}
	case s.Type == "boolean":
		if _, ok := v.(bool); !ok {
			return path + " must be a boolean"
		}
	case s.Type == "integer":
		n, _ := v.(json.Number)
		if value, ok := new(big.Rat).SetString(n.String()); !ok || !value.IsInt() {
			return path + " must be an integer"
		}
	}
	return ""
}

func notAnObject(v any, path string) string {
	if _, ok := v.(string); ok {
		return path + ` must be an object, not text: write {"key": …} without quotes around it`
	}
	return path + " must be an object"
}

func objectProblem(s *jsonschema.Schema, v any, path string) string {
	obj, ok := v.(map[string]any)
	if !ok {
		return notAnObject(v, path)
	}
	for key, value := range obj {
		name := key
		if path != "" {
			name = path + "." + key
		}
		child := s.Properties[key]
		if child == nil {
			return "unknown argument " + name + "; see this tool's input schema in tools/list"
		}
		if msg := fieldProblem(child, value, name); msg != "" {
			return msg
		}
	}
	for _, key := range s.Required {
		if _, ok := obj[key]; !ok {
			if path == "" {
				return "missing argument " + key
			}
			return path + "." + key + " is required"
		}
	}
	return ""
}

func arrayProblem(s *jsonschema.Schema, v any, path string) string {
	if v == nil && s.Type == "" {
		return ""
	}
	list, ok := v.([]any)
	if !ok {
		return path + " must be an array"
	}
	if s.MinItems != nil && len(list) < *s.MinItems {
		return fmt.Sprintf("%s needs at least %d item", path, *s.MinItems)
	}
	if s.MaxItems != nil && len(list) > *s.MaxItems {
		return fmt.Sprintf("%s takes at most %d items", path, *s.MaxItems)
	}
	for i, item := range list {
		if msg := fieldProblem(s.Items, item, fmt.Sprintf("%s[%d]", path, i)); msg != "" {
			return msg
		}
	}
	return ""
}
