package spec

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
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
		if !strings.HasPrefix(e.Path, "/api/v1/") {
			t.Errorf("%s: path %q must start with /api/v1/", e.Name, e.Path)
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
// one of the agent guards.
func TestEveryEndpointHasAFittingGuard(t *testing.T) {
	public := map[string]bool{}
	for _, n := range PublicEndpoints {
		public[n] = true
	}
	for _, e := range Endpoints {
		if problem := guardProblem(e, public[e.Name]); problem != "" {
			t.Errorf("%s: %s", e.Name, problem)
		}
	}
	for _, n := range PublicEndpoints {
		if e, ok := Lookup(n); !ok || e.Auth != AuthNone {
			t.Errorf("PublicEndpoints lists %s, which is not a call without credentials", n)
		}
	}
}

// guardProblem says why an endpoint's guard doesn't fit who may call it,
// or "" when it fits. listed says whether PublicEndpoints names it.
func guardProblem(e Endpoint, listed bool) string {
	if problem := roleProblem(e); problem != "" {
		return problem
	}
	switch e.Auth {
	case AuthNone:
		if e.Guard != GuardPublic || !listed {
			return fmt.Sprintf("it needs no credentials: it must be guard %q and listed in PublicEndpoints", GuardPublic)
		}
	case AuthOwner:
		if e.Guard != GuardOwnerOnly && e.Guard != GuardAdmin && e.Guard != GuardShared {
			return fmt.Sprintf("it is a person's: guard %q, %q or %q, got %q", GuardOwnerOnly, GuardAdmin, GuardShared, e.Guard)
		}
	case AuthHostKey:
		if e.Guard != GuardHostKey {
			return fmt.Sprintf("it takes a host key: guard %q, got %q", GuardHostKey, e.Guard)
		}
	case AuthMachine:
		if e.Guard != GuardMachineKey {
			return fmt.Sprintf("it takes a machine key: guard %q, got %q", GuardMachineKey, e.Guard)
		}
	case AuthSession, AuthAny:
		if !agentGuard(e) {
			return fmt.Sprintf("an agent can call it, so it needs an agent guard, got %q", e.Guard)
		}
	}
	return ""
}

func agentGuard(e Endpoint) bool {
	agentGuards := map[Guard]bool{GuardArtifact: true, GuardListed: true, GuardFile: true, GuardOwnSession: true,
		GuardCatalog: true, GuardUpload: true, GuardSources: true}
	if e.Guard != GuardShared {
		return agentGuards[e.Guard]
	}
	switch e.Name {
	case "shared-comment", "shared-note-save":
		return e.Auth == AuthSession && e.Role == RoleEdit
	case "member-file":
		return e.Auth == AuthAny
	}
	return false
}

// ownMarks are the calls that change only the caller's own marks or place on an
// artifact, so whoever may view it may make them.
var ownMarks = []string{"star", "unstar", "thread-read", "member-agents-set", "shared-leave", "shared-artifact-report"}

// partInBody are the calls open to invited people that name a version of the
// artifact in what they send, not in the path.
var partInBody = []string{"add-reply"}

// roleProblem says why a call open to invited people doesn't name the least
// role it needs, or names too little for a change.
func roleProblem(e Endpoint) string {
	switch {
	case e.Guard != GuardShared && e.Role != "":
		return fmt.Sprintf("a role is for guard %q", GuardShared)
	case e.Guard != GuardShared:
		return ""
	case e.Role != RoleView && e.Role != RoleEdit:
		return fmt.Sprintf("it is open to invited people: name the least role it needs, %q or %q, got %q", RoleView, RoleEdit, e.Role)
	case !strings.HasPrefix(e.Path, "/api/v1/") || !strings.Contains(e.Path, "{id}") && !slices.Contains(partInBody, e.Name):
		return "its {id} is the artifact the server asks about"
	case e.Method != "GET" && e.Role == RoleView && !slices.Contains(ownMarks, e.Name):
		return "it changes something, and somebody who may only view could call it"
	}
	return ""
}

// AgentReachable lists the endpoints an agent's key can call; transport
// tests check each guard behaves (internal/adapters/httpapi).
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

// Leaving an artifact does not close an open link: the same link lets the
// person back in, as the open-links docs say. The API reference must not
// promise a fresh invitation.
func TestLeaveDoesNotCloseAnOpenLink(t *testing.T) {
	e, ok := Lookup("shared-leave")
	if !ok {
		t.Fatal("shared-leave is not in the spec")
	}
	if strings.Contains(e.Summary, "Only a new invitation") {
		t.Errorf("shared-leave promises a fresh invitation: %q", e.Summary)
	}
	if !strings.Contains(e.Summary, "accept an open link") {
		t.Errorf("shared-leave does not say an open link lets you in again: %q", e.Summary)
	}
}

func TestLookup(t *testing.T) {
	if e, ok := Lookup("post"); !ok || e.Path != "/api/v1/posts" {
		t.Fatal("Lookup(post) failed")
	}
	if _, ok := Lookup("nope"); ok {
		t.Fatal("Lookup(nope) should fail")
	}
}

func TestTemplateOwnerCalls(t *testing.T) {
	for _, name := range strings.Fields("catalog catalog-item catalog-use catalog-discard catalog-delete catalog-restore catalog-check catalog-save page-preview page-new page-save block-fill") {
		if !slices.ContainsFunc(Endpoints, func(e Endpoint) bool {
			return e.Name == name && e.Auth == AuthOwner && e.Guard == GuardOwnerOnly && !e.Agent
		}) {
			t.Errorf("missing owner call %s", name)
		}
	}
	if !slices.Contains(ServerFeatures(), "templates") {
		t.Error("missing templates feature")
	}
}
