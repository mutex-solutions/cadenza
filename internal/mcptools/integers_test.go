package mcptools

import (
	"encoding/json"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestIntegerRangeBeforeExpansion(t *testing.T) {
	schema := &jsonschema.Schema{Properties: map[string]*jsonschema.Schema{"size": {Type: "integer"}}}
	obj := map[string]any{"size": json.Number("1e30")}
	if n := testing.AllocsPerRun(10, func() { normalizeFields(schema, obj) }); n != 0 {
		t.Errorf("out-of-range integer took %g allocations", n)
	}
	for input, want := range map[json.Number]any{
		"9.223372036854775807e18":  int64(9223372036854775807),
		"-92233720368547758080E-1": int64(-9223372036854775808),
		"9223372036854775808.0":    json.Number("9223372036854775808.0"),
		"0.000120e+5":              int64(12), "12.001": json.Number("12.001"), "-0.0": int64(0),
	} {
		obj["size"] = input
		normalizeFields(schema, obj)
		if got := obj["size"]; got != want {
			t.Errorf("%s became %v (%T), want %v (%T)", input, got, got, want, want)
		}
	}
}

func TestRejectedIntegerIsNotExpanded(t *testing.T) {
	schema := &jsonschema.Schema{Type: "integer"}
	var large any = json.Number("1e1000000")
	if n := testing.AllocsPerRun(10, func() { fieldProblem(schema, large, "size") }); n != 0 {
		t.Errorf("a large whole number took %g allocations", n)
	}
	const not = "size must be an integer"
	for value, want := range map[any]string{
		json.Number("1e30"): "", json.Number("10e-1"): "", json.Number("-0.0"): "", json.Number("0e-5"): "",
		json.Number("120.50e1"): "", json.Number("12"): "",
		json.Number("1.5"): not, json.Number("1e-1"): not, json.Number("-0.01e1"): not, "1": not, nil: not,
	} {
		if got := fieldProblem(schema, value, "size"); got != want {
			t.Errorf("%v: %q, want %q", value, got, want)
		}
	}
}
