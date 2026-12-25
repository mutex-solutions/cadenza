package permission

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Muting a machine from Settings: its sessions can't ask, muting again keeps
// the one mute, and unmuting lets them ask again.
func TestAddMuteMachine(t *testing.T) {
	f := newFixture()
	m, err := f.svc.AddMute(ctx, owner, MuteInput{Scope: permissiondomain.ScopeMachine, SubjectID: s3.MachineID})
	if err != nil || m.ID == "" || m.Scope != permissiondomain.ScopeMachine || m.SubjectID != s3.MachineID {
		t.Fatalf("mute %+v, %v", m, err)
	}
	if _, err := f.svc.Request(ctx, s3, canvas, "", false); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a muted machine's sessions can't ask: %v", err)
	}
	events := len(f.store.events)
	again, err := f.svc.AddMute(ctx, owner, MuteInput{Scope: permissiondomain.ScopeMachine, SubjectID: s3.MachineID})
	if err != nil || again.ID != m.ID {
		t.Fatalf("muting twice is the same as once: %+v, %v", again, err)
	}
	if len(f.store.events) != events {
		t.Fatal("muting again must not record a change")
	}
	mutes, _ := f.svc.Mutes(ctx, owner)
	if len(mutes.Mutes) != 1 {
		t.Fatalf("mutes %+v", mutes)
	}
	if err := f.svc.RemoveMute(ctx, owner, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Request(ctx, s3, canvas, "", false); err != nil {
		t.Fatalf("unmuted: %v", err)
	}
}

func TestAddMuteChecksItsSubject(t *testing.T) {
	f := newFixture()
	if _, err := f.svc.AddMute(ctx, owner, MuteInput{Scope: "team", SubjectID: "x"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown scope: %v", err)
	}
	if _, err := f.svc.AddMute(ctx, owner, MuteInput{Scope: permissiondomain.ScopeMachine, SubjectID: "m_gone"}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a removed machine can't be muted: %v", err)
	}
	m, err := f.svc.AddMute(ctx, owner, MuteInput{Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID})
	if err != nil || m.Scope != permissiondomain.ScopeSession {
		t.Fatalf("session mute %+v, %v", m, err)
	}
}
