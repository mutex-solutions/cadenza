package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Settings mutes a machine: its agents' requests are refused until the
// owner unmutes it, and a removed machine can't be muted.
func TestMuteAMachineOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	reader, actor := h.Session(t, h.Machine(t, "vm-04"), "s2")
	var m spec.Mute
	h.mustCall(t, "POST", "/api/v1/mutes", owner, spec.MuteInput{Scope: spec.ScopeMachine, SubjectID: actor.MachineID}, &m)
	if m.ID == "" || m.SubjectID != actor.MachineID {
		t.Fatalf("mute %+v", m)
	}
	if code, _ := h.call(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", reader, spec.OpenRequestInput{}, nil); code != http.StatusForbidden {
		t.Fatalf("a muted machine's agents can't ask: %d", code)
	}
	h.mustCall(t, "DELETE", "/api/v1/mutes/"+m.ID, owner, nil, nil)
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", reader, spec.OpenRequestInput{}, nil)
	if code, _ := h.call(t, "POST", "/api/v1/mutes", reader, spec.MuteInput{Scope: spec.ScopeMachine, SubjectID: actor.MachineID}, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("an agent can't mute: %d", code)
	}
	h.mustCall(t, "DELETE", "/api/v1/machines/"+actor.MachineID, owner, nil, nil)
	if code, _ := h.call(t, "POST", "/api/v1/mutes", owner, spec.MuteInput{Scope: spec.ScopeMachine, SubjectID: actor.MachineID}, nil); code != http.StatusNotFound {
		t.Fatalf("muting a removed machine: %d", code)
	}
}
