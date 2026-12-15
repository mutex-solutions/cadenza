package httpapi

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The person guards hold on their own, whatever Auth a route declares: an
// agent's key never passes GuardOwnerOnly, and only the owner or an admin
// passes GuardAdmin.
func TestCheckPersonGuard(t *testing.T) {
	roles := []accessdomain.Role{accessdomain.RoleOwner, accessdomain.RoleAdmin, accessdomain.RoleMember,
		accessdomain.RoleMachine, accessdomain.RoleSession}
	want := map[spec.Guard]map[accessdomain.Role]bool{
		spec.GuardOwnerOnly: {accessdomain.RoleOwner: true, accessdomain.RoleAdmin: true, accessdomain.RoleMember: true},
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
