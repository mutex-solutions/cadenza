package mcptools

import (
	"bytes"
	"encoding/json"
	"math/big"
	"regexp"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var decimal = regexp.MustCompile(`[0-9][.eE]`)

// The SDK validates 1.0 as an integer, then tries to decode it into a
// Go int. Change the spelling only in integer slots, never in template data.
func normalizeIntegers(schema *jsonschema.Schema, p *mcp.CallToolParamsRaw) {
	if schema == nil || !decimal.Match(p.Arguments) {
		return
	}
	dec := json.NewDecoder(bytes.NewReader(p.Arguments))
	dec.UseNumber()
	var obj map[string]any
	if dec.Decode(&obj) != nil {
		return
	}
	if normalizeFields(schema, obj) {
		if data, err := json.Marshal(obj); err == nil {
			p.Arguments = data
		}
	}
}

func normalizeFields(schema *jsonschema.Schema, obj map[string]any) bool {
	changed := false
	for key, field := range schema.Properties {
		switch value := obj[key].(type) {
		case json.Number:
			if field.Type != "integer" || !strings.ContainsAny(value.String(), ".eE") {
				continue
			}
			// A float conversion could round a fractional or large value.
			if n, ok := new(big.Rat).SetString(value.String()); ok && n.IsInt() && n.Num().IsInt64() {
				obj[key] = n.Num().Int64()
				changed = true
			}
		case []any:
			if field.Items == nil || len(field.Items.Properties) == 0 {
				continue
			}
			for _, item := range value {
				if child, ok := item.(map[string]any); ok && normalizeFields(field.Items, child) {
					changed = true
				}
			}
		}
	}
	return changed
}
