package mcptools

import (
	"encoding/json"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestWithdrawSchemaBounds(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		list, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, tool := range list.Tools {
			if tool.Name != "withdraw" {
				continue
			}
			found = true
			checkWithdrawIDs(t, tool.InputSchema)
		}
		if !found {
			t.Fatal("withdraw not registered")
		}
		for _, args := range []string{`{"ids":null}`, `{"ids":[]}`} {
			if !call(t, cs, "withdraw", json.RawMessage(args)).IsError {
				t.Errorf("accepted %s", args)
			}
		}
	}
}

func checkWithdrawIDs(t *testing.T, input any) {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	ids := schema.Properties["ids"]
	if ids == nil || ids.Type != "array" || ids.MinItems == nil || *ids.MinItems != 1 || ids.MaxItems == nil || *ids.MaxItems != 200 {
		t.Errorf("ids: %s", data)
	}
}
