package mcptools

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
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
			if n, ok := decimalInt(value.String()); ok {
				obj[key] = n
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

// decimalInt reads a valid JSON number exactly. Move the decimal point by
// counting places; only the 19 digits of an int64 ever need to be written.
func decimalInt(s string) (int64, bool) {
	s, negative := strings.CutPrefix(s, "-")
	whole, fraction, exp := decimalPlaces(s)
	if whole == "" && fraction == "" {
		return 0, true
	}
	if exp < 0 || int64(len(whole)+len(fraction))+exp > 19 {
		return 0, false
	}
	sign := ""
	if negative {
		sign = "-"
	}
	n, err := strconv.ParseInt(sign+whole+fraction+strings.Repeat("0", int(exp)), 10, 64)
	return n, err == nil
}

// wholeNumber says whether a valid JSON number has no fraction, of any size.
func wholeNumber(s string) bool {
	_, _, exp := decimalPlaces(strings.TrimPrefix(s, "-"))
	return s != "" && exp >= 0
}

// decimalPlaces splits a JSON number without its sign into its digits, with no
// zeros at either end, and the power of ten they stand for. Zero has no digits.
func decimalPlaces(s string) (whole, fraction string, exp int64) {
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		// A larger exponent than the request can hold digits can only
		// give zero, a fraction or a number outside the int64 range.
		exp, _ = strconv.ParseInt(s[i+1:], 10, 32)
		s = s[:i]
	}
	whole, fraction, _ = strings.Cut(s, ".")
	fraction = strings.TrimRight(fraction, "0")
	whole = strings.TrimLeft(whole, "0")
	switch {
	case whole == "" && fraction == "":
		return "", "", 0
	case fraction == "":
		digits := strings.TrimRight(whole, "0")
		return digits, "", exp + int64(len(whole)-len(digits))
	case whole == "":
		return "", strings.TrimLeft(fraction, "0"), exp - int64(len(fraction))
	}
	return whole, fraction, exp - int64(len(fraction))
}
