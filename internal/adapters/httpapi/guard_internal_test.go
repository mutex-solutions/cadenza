package httpapi

import (
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// The person guards hold on their own, whatever Auth a route declares: an
// agent's key never passes GuardOwnerOnly or GuardShared. Only the owner
// or an admin passes GuardAdmin.
func TestCheckPersonGuard(t *testing.T) {
	roles := []accessdomain.Role{accessdomain.RoleOwner, accessdomain.RoleAdmin, accessdomain.RoleMember,
		accessdomain.RoleMachine, accessdomain.RoleSession}
	want := map[spec.Guard]map[accessdomain.Role]bool{
		spec.GuardOwnerOnly: {accessdomain.RoleOwner: true, accessdomain.RoleAdmin: true, accessdomain.RoleMember: true},
		spec.GuardShared:    {accessdomain.RoleOwner: true, accessdomain.RoleAdmin: true, accessdomain.RoleMember: true},
		spec.GuardAdmin:     {accessdomain.RoleOwner: true, accessdomain.RoleAdmin: true},
	}
	for g, ok := range want {
		for _, r := range roles {
			err := checkPersonGuard(g, &accessdomain.Principal{Role: r, Owner: "o"})
			if (err == nil) != ok[r] {
				t.Errorf("%s as %s: err = %v", g, r, err)
			}
		}
		if checkPersonGuard(g, nil) == nil {
			t.Errorf("%s with no principal passed", g)
		}
	}
	if err := checkPersonGuard(spec.GuardArtifact, &accessdomain.Principal{Role: accessdomain.RoleSession}); err != nil {
		t.Errorf("an artifact guard is the use case's to check: %v", err)
	}
}

// Check authentication separately: the person guard also refuses an agent.
func TestAnAgentKeyDoesNotAuthenticateAsAPerson(t *testing.T) {
	e := testkit.New(t)
	key, _ := e.Session(t, e.Machine(t, "vm0"), "agent-1")
	a := &API{d: Deps{Access: e.Access}}
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	r.Header.Set("Authorization", "Bearer "+key)
	if _, err := a.authenticate(r, spec.AuthSession); err != nil {
		t.Fatal(err)
	}
	if _, err := a.authenticate(r, spec.AuthOwner); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("agent key as a person: %v", err)
	}
}
