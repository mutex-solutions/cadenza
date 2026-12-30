package spec

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// Only the helper gets a result, even when empty. An approval also gives
// the strongest warning, and a change by the owner otherwise just the state.
func TestKeyRepliesHaveOnlyTheirOwnFields(t *testing.T) {
	for name, want := range map[string]string{
		"key-helper-pair":    `{"state":"new"}`,
		"key-helper-approve": `{"state":"allowed"}`,
		"key-helper-block":   `{"state":"blocked"}`,
		"key-helper-remove":  `{"state":"removed"}`,
		"key-ask":            `{"state":"waiting"}`,
		"key-answer":         `{"state":"sent"}`,
		"key-done":           `{"state":"closed"}`,
		"key-refuse":         `{"state":"closed"}`,
		"key-stop":           `{"state":"closed"}`,
		"key-start":          `{"state":"closed","authorized":true,"result":"consumed","attempt":1,"id":"kr_1"}`,
		"key-report":         `{"state":"closed","result":"consumed"}`,
		"key-check":          `{"state":"live","result":""}`,
		"key-end":            `{"state":"closed","result":"expired"}`,
	} {
		e, ok := LookupKey(name)
		if !ok || e.Output == nil {
			t.Fatalf("missing reply for %s", name)
		}
		out := reflect.New(reflect.TypeOf(e.Output)).Interface()
		if err := json.Unmarshal([]byte(want), out); err != nil {
			t.Fatal(err)
		}
		if got, err := json.Marshal(out); err != nil || string(got) != want {
			t.Errorf("%s wrote %s, want %s (%v)", name, got, want, err)
		}
	}
}

// Who may make each call about keys, and what it may reach. Nothing else in
// this package looks at KeyEndpoints, so the table is written out here.
func TestKeyEndpointsKeepTheirGuards(t *testing.T) {
	type call struct {
		method, path string
		auth         Auth
		guard        Guard
	}
	want := map[string]call{
		"key-context":        {"GET", "/api/v1/key-context", AuthMachine, GuardMachineKey},
		"key-helper-pair":    {"POST", "/api/v1/key-helpers", AuthMachine, GuardMachineKey},
		"key-status":         {"GET", "/api/v1/key-status", AuthMachine, GuardMachineKey},
		"key-grants":         {"GET", "/api/v1/key-grants", AuthSession, GuardKeyMachine},
		"key-helper-nomatch": {"POST", "/api/v1/key-helpers/{machine}/nomatch", AuthOwner, GuardOwnerOnly},
		"key-start":          {"POST", "/api/v1/key-requests/{id}/start", AuthKeyHelper, GuardKeyHelper},
		"key-report":         {"POST", "/api/v1/key-requests/{id}/report", AuthKeyHelper, GuardKeyHelper},
		"key-helpers":        {"GET", "/api/v1/key-helpers", AuthOwner, GuardOwnerOnly},
		"key-helper-approve": {"POST", "/api/v1/key-helpers/{machine}/approve", AuthOwner, GuardOwnerOnly},
		"key-helper-block":   {"POST", "/api/v1/key-helpers/{machine}/block", AuthOwner, GuardOwnerOnly},
		"key-helper-remove":  {"DELETE", "/api/v1/key-helpers/{machine}", AuthOwner, GuardOwnerOnly},
		"key-ask":            {"POST", "/api/v1/key-requests", AuthSession, GuardKeyMachine},
		"key-requests":       {"GET", "/api/v1/key-requests", AuthOwner, GuardOwnerOnly},
		"key-request":        {"GET", "/api/v1/key-requests/{id}", AuthOwner, GuardOwnerOnly},
		"key-answer":         {"POST", "/api/v1/key-requests/{id}/answer", AuthOwner, GuardOwnerOnly},
		"key-done":           {"POST", "/api/v1/key-requests/{id}/done", AuthOwner, GuardOwnerOnly},
		"key-refuse":         {"POST", "/api/v1/key-requests/{id}/refuse", AuthOwner, GuardOwnerOnly},
		"key-stop":           {"POST", "/api/v1/key-requests/{id}/stop", AuthOwner, GuardOwnerOnly},
		"key-check":          {"POST", "/api/v1/key-requests/{id}/check", AuthKeyHelper, GuardKeyHelper},
		"key-end":            {"POST", "/api/v1/key-requests/{id}/end", AuthKeyHelper, GuardKeyHelper},
	}
	if len(KeyEndpoints) != len(want) {
		t.Errorf("%d calls, want %d", len(KeyEndpoints), len(want))
	}
	for _, e := range KeyEndpoints {
		if got := (call{e.Method, e.Path, e.Auth, e.Guard}); got != want[e.Name] {
			t.Errorf("%s: %+v, want %+v", e.Name, got, want[e.Name])
		}
		if e.Agent || e.Role != "" {
			t.Errorf("%s is offered to agents or to invited people: %+v", e.Name, e)
		}
		if _, ok := Lookup(e.Name); ok {
			t.Errorf("%s is also an ordinary call", e.Name)
		}
	}
}

// The examples both sides share are exactly what the owner's types read and
// write: no field more, none less, none renamed, and a false flag is written
// where the apps count on it.
func TestOwnerKeyTypesMatchTheSharedExamples(t *testing.T) {
	raw, err := os.ReadFile("../pkg/keywire/testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Owner struct {
			Approve      json.RawMessage   `json:"approve"`
			AllowAgain   json.RawMessage   `json:"allow_again"`
			Answer       json.RawMessage   `json:"answer"`
			Row          json.RawMessage   `json:"row"`
			Registration []json.RawMessage `json:"registration"`
		} `json:"owner"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	same := func(name string, example json.RawMessage, into any) {
		t.Helper()
		d := json.NewDecoder(bytes.NewReader(example))
		d.DisallowUnknownFields()
		if err := d.Decode(into); err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		var got, want bytes.Buffer
		e := json.NewEncoder(&got)
		e.SetEscapeHTML(false) // the examples write < and & as they are; both spellings read the same
		err := e.Encode(into)
		if err == nil {
			err = json.Compact(&want, example)
		}
		if err != nil || got.String() != want.String()+"\n" {
			t.Errorf("%s: wrote %s, want %s (%v)", name, got.String(), want.String(), err)
		}
	}
	same("approve", v.Owner.Approve, &Approve{})
	same("allow again", v.Owner.AllowAgain, &Approve{})
	same("answer", v.Owner.Answer, &Answer{})
	same("row", v.Owner.Row, &KeyRequestRow{})
	if len(v.Owner.Registration) != 3 {
		t.Fatalf("%d registrations", len(v.Owner.Registration))
	}
	for i, want := range []bool{true, false, false} {
		var in DeviceInput
		if err := json.Unmarshal(v.Owner.Registration[i], &in); err != nil || in.Keys != want {
			t.Errorf("registration %s: keys %v, %v", v.Owner.Registration[i], in.Keys, err)
		}
	}
	if got, _ := json.Marshal(KeyRequestRow{}); !bytes.Contains(got, []byte(`"mine":false`)) || !bytes.Contains(got, []byte(`"removed":false`)) {
		t.Errorf("an empty row leaves a flag out: %s", got)
	}
	if got, _ := json.Marshal(KeyHelperRow{}); !bytes.Contains(got, []byte(`"round":0`)) || !bytes.Contains(got, []byte(`"helper_id":""`)) {
		t.Errorf("an empty computer leaves a field out: %s", got)
	}
}
