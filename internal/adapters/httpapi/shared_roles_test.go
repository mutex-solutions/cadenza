package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Keep the expected roles independent of the registry. The HTTP matrix uses
// the registry to decide which calls a viewer should be able to make.
func TestLeastRoleForEachSharedRoute(t *testing.T) {
	want := map[string]string{
		"thread-view":            spec.RoleView,
		"thread-read":            spec.RoleView,
		"star":                   spec.RoleView,
		"unstar":                 spec.RoleView,
		"sharing":                spec.RoleView,
		"member-agents-set":      spec.RoleView,
		"member-file":            spec.RoleView,
		"note-text":              spec.RoleView,
		"shared-leave":           spec.RoleView,
		"shared-artifact-report": spec.RoleView,
		"shared-comment":         spec.RoleEdit,
		"shared-note-save":       spec.RoleEdit,
		"drawing-save":           spec.RoleEdit, "drawing-pictures": spec.RoleEdit,
		"note-save":         spec.RoleEdit,
		"answer":            spec.RoleEdit,
		"send-answers":      spec.RoleEdit,
		"add-reply":         spec.RoleEdit,
		"reply-take-back":   spec.RoleEdit,
		"artifact-put-back": spec.RoleEdit,
	}
	for _, e := range spec.Endpoints {
		if e.Guard != spec.GuardShared {
			continue
		}
		if role, ok := want[e.Name]; !ok || role != e.Role {
			t.Errorf("%s: least role %q, want %q", e.Name, e.Role, role)
		}
		delete(want, e.Name)
	}
	for name := range want {
		t.Errorf("%s is not a shared call", name)
	}
}
