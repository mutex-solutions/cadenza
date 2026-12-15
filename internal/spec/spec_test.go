package spec

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestEndpointsAreWellFormed(t *testing.T) {
	names := map[string]bool{}
	routes := map[string]bool{}
	methods := map[string]bool{http.MethodGet: true, http.MethodPost: true, http.MethodDelete: true}
	auths := map[Auth]bool{AuthNone: true, AuthMachine: true, AuthSession: true, AuthOwner: true, AuthAny: true, AuthHostKey: true}
	for _, e := range Endpoints {
		if e.Name == "" || strings.ToLower(e.Name) != e.Name || strings.ContainsAny(e.Name, " _") {
			t.Errorf("bad name %q (use lowercase-with-dashes)", e.Name)
		}
		if names[e.Name] {
			t.Errorf("duplicate name %q", e.Name)
		}
		names[e.Name] = true
		if !methods[e.Method] {
			t.Errorf("%s: bad method %q", e.Name, e.Method)
		}
		if !strings.HasPrefix(e.Path, "/v1/") {
			t.Errorf("%s: path %q must start with /v1/", e.Name, e.Path)
		}
		route := e.Method + " " + e.Path
		if routes[route] {
			t.Errorf("duplicate route %q", route)
		}
		routes[route] = true
		if !auths[e.Auth] {
			t.Errorf("%s: bad auth %q", e.Name, e.Auth)
		}
		if e.Summary == "" || len(e.Summary) > 200 {
			t.Errorf("%s: summary must be 1..200 chars", e.Name)
		}
		if e.Method == http.MethodGet && e.Input != nil {
			t.Errorf("%s: GET endpoints take no body", e.Name)
		}
		if e.Agent && e.Auth != AuthSession && e.Auth != AuthAny {
			t.Errorf("%s: agent endpoints need session auth", e.Name)
		}
	}
}

// Every endpoint declares how it decides what the caller may reach, and the
// guard fits who may call it: public calls are only the listed ones, owner
// calls are owner-only, and everything an agent's key can reach goes through
// one of the agent guards (R23).
func TestEveryEndpointHasAFittingGuard(t *testing.T) {
	public := map[string]bool{}
	for _, n := range PublicEndpoints {
		public[n] = true
	}
	agentGuards := map[Guard]bool{GuardArtifact: true, GuardListed: true, GuardFile: true, GuardOwnSession: true,
		GuardCatalog: true, GuardUpload: true, GuardSources: true}
	for _, e := range Endpoints {
		switch e.Auth {
		case AuthNone:
			if e.Guard != GuardPublic || !public[e.Name] {
				t.Errorf("%s needs no credentials: it must be guard %q and listed in PublicEndpoints", e.Name, GuardPublic)
			}
		case AuthOwner:
			if e.Guard != GuardOwnerOnly {
				t.Errorf("%s is the owner's: guard %q, got %q", e.Name, GuardOwnerOnly, e.Guard)
			}
		case AuthHostKey:
			if e.Guard != GuardHostKey {
				t.Errorf("%s takes a host key: guard %q, got %q", e.Name, GuardHostKey, e.Guard)
			}
		case AuthMachine:
			if e.Guard != GuardMachineKey {
				t.Errorf("%s takes a machine key: guard %q, got %q", e.Name, GuardMachineKey, e.Guard)
			}
		case AuthSession, AuthAny:
			if !agentGuards[e.Guard] {
				t.Errorf("%s: an agent can call it, so it needs an agent guard, got %q", e.Name, e.Guard)
			}
		}
	}
	for _, n := range PublicEndpoints {
		if e, ok := Lookup(n); !ok || e.Auth != AuthNone {
			t.Errorf("PublicEndpoints lists %s, which is not a call without credentials", n)
		}
	}
}

// AgentReachable lists the endpoints an agent's key can call; transport
// tests check each guard behaves (internal/server/httpapi).
func TestAgentReachableIsEverySessionCall(t *testing.T) {
	n := 0
	for _, e := range Endpoints {
		if e.Auth == AuthSession || e.Auth == AuthAny {
			n++
		}
	}
	if got := len(AgentReachable()); got != n || n == 0 {
		t.Fatalf("AgentReachable has %d endpoints, want %d", got, n)
	}
}

// Every field of every wire type must have a json tag, so the TypeScript and
// MCP schemas generated from these types match what goes over the wire.
func TestAllFieldsHaveJSONTags(t *testing.T) {
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type, string)
	walk = func(rt reflect.Type, path string) {
		for rt.Kind() == reflect.Pointer || rt.Kind() == reflect.Slice || rt.Kind() == reflect.Map {
			rt = rt.Elem()
		}
		if rt.Kind() != reflect.Struct || seen[rt] || rt.PkgPath() == "encoding/json" {
			return
		}
		seen[rt] = true
		for i := range rt.NumField() {
			f := rt.Field(i)
			if f.Anonymous {
				walk(f.Type, path+"."+f.Name)
				continue
			}
			if tag := f.Tag.Get("json"); tag == "" {
				t.Errorf("%s.%s has no json tag", path, f.Name)
			}
			walk(f.Type, path+"."+f.Name)
		}
	}
	for _, e := range Endpoints {
		for _, v := range []any{e.Input, e.Output} {
			if v != nil {
				walk(reflect.TypeOf(v), e.Name)
			}
		}
	}
}

func TestWireTypesRoundTrip(t *testing.T) {
	for _, e := range Endpoints {
		for _, v := range []any{e.Input, e.Output} {
			if v == nil {
				continue
			}
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("%s: marshal %T: %v", e.Name, v, err)
			}
			p := reflect.New(reflect.TypeOf(v)).Interface()
			if err := json.Unmarshal(b, p); err != nil {
				t.Fatalf("%s: unmarshal %T: %v", e.Name, v, err)
			}
		}
	}
}

func TestLookup(t *testing.T) {
	if e, ok := Lookup("post"); !ok || e.Path != "/v1/posts" {
		t.Fatal("Lookup(post) failed")
	}
	if _, ok := Lookup("nope"); ok {
		t.Fatal("Lookup(nope) should fail")
	}
}
