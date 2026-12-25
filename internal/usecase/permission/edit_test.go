package permission

import (
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Asking to edit, the owner's three answers, and the switch on a grant.

// work is s1's artifact, which other sessions may be let to edit; file is an
// upload, which nobody edits.
var (
	work = permissiondomain.Artifact{ID: "t_work", Owner: owner, Author: permissiondomain.AuthorAgent, MachineID: "m_vm0", SessionID: "s_1", Editable: true}
	file = permissiondomain.Artifact{ID: "t_file", Owner: owner, Author: permissiondomain.AuthorOwner}
)

func editFixture() fixture {
	f := newFixture()
	arts := f.svc.artifacts.(fakeArtifacts)
	arts[work.ID], arts[file.ID] = work, file
	return f
}

func mayEdit(t *testing.T, f fixture, v permissiondomain.Viewer) bool {
	t.Helper()
	p, err := f.svc.Policy(ctx, v, work.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p.MayEdit(work)
}

// Reading is never editing: at every level, with a rule for all agents and
// with a grant to read, a session that isn't allowed to edit can't.
func TestReadingIsNotEditing(t *testing.T) {
	for level := 1; level <= 4; level++ {
		f := editFixture()
		if _, err := f.svc.SetLevel(ctx, owner, level); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.SetArtifactAccess(ctx, owner, work.ID, ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}); err != nil {
			t.Fatal(err)
		}
		for _, in := range []GrantInput{
			{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s2.SessionID},
			{ArtifactID: work.ID, Scope: permissiondomain.ScopeMachine, SubjectID: s3.MachineID},
		} {
			if _, err := f.svc.AddGrant(ctx, owner, in); err != nil {
				t.Fatal(err)
			}
		}
		for _, v := range []permissiondomain.Viewer{s2, s3} {
			if mayEdit(t, f, v) {
				t.Fatalf("level %d: %s can edit without being allowed to", level, v.SessionID)
			}
			if out, err := f.svc.Request(ctx, v, work, "", false); err != nil || out.Status != permissiondomain.OpenReadable {
				t.Fatalf("level %d: %s reads: %+v, %v", level, v.SessionID, out, err)
			}
		}
	}
}

// A session that reads already still has to ask to edit; Allow editing lets
// that session, and only it, edit.
func TestAskToEditAndAllow(t *testing.T) {
	f := editFixture()
	out, err := f.svc.Request(ctx, s2, work, "to fix the totals", true)
	noErr(t, err)
	eq(t, "asking to edit what it reads", []any{out.Status, out.Wants, out.RequestID != ""}, []any{permissiondomain.OpenWaiting, WantsEdit, true})
	list, err := f.svc.Requests(ctx, owner)
	noErr(t, err)
	eq(t, "the owner's card", []any{len(list.Requests), list.Requests[0].Wants}, []any{1, WantsEdit})
	noErr(t, f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionAllowEdit))
	st, err := f.svc.RequestState(ctx, s2, out.RequestID)
	noErr(t, err)
	eq(t, "after Allow editing", []any{st.Status, st.Wants}, []any{permissiondomain.OpenEditable, WantsEdit})
	other := permissiondomain.Viewer{Owner: owner, MachineID: s2.MachineID, SessionID: "s_2b"}
	eq(t, "who can edit: the session, another on its computer, another computer",
		[]bool{mayEdit(t, f, s2), mayEdit(t, f, other), mayEdit(t, f, s3)}, []bool{true, false, false})
	// Asking again needs no new request.
	again, err := f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	eq(t, "asking again", []any{again.Status, again.RequestID, len(f.store.requests)}, []any{permissiondomain.OpenEditable, "", 1})
}

// eq fails unless got is want.
func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// View only gives reading for the session and answers the request to edit
// with no: "readable" to the agent, and so again when it repeats.
func TestViewOnlyAnswersReadable(t *testing.T) {
	for _, decision := range []string{permissiondomain.DecisionAllowSession, permissiondomain.DecisionAllow} {
		f := editFixture()
		if _, err := f.svc.SetLevel(ctx, owner, 1); err != nil {
			t.Fatal(err)
		}
		out, err := f.svc.Request(ctx, s3, work, "", true)
		if err != nil || out.Status != permissiondomain.OpenWaiting {
			t.Fatalf("%+v, %v", out, err)
		}
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, decision); err != nil {
			t.Fatal(err)
		}
		st, err := f.svc.RequestState(ctx, s3, out.RequestID)
		if err != nil || st.Status != permissiondomain.OpenReadable || st.Wants != WantsEdit {
			t.Fatalf("%s: %+v, %v", decision, st, err)
		}
		if mayEdit(t, f, s3) {
			t.Fatalf("%s let the session edit", decision)
		}
		again, err := f.svc.Request(ctx, s3, work, "please", true)
		if err != nil || again.Status != permissiondomain.OpenReadable || len(f.store.requests) != 1 {
			t.Fatalf("%s, asking again: %+v, %v", decision, again, err)
		}
	}
}

// A plain no to a session that reads at its level leaves it reading; to one
// that can't read it is a no.
func TestEditDenied(t *testing.T) {
	f := editFixture()
	out, _ := f.svc.Request(ctx, s2, work, "", true)
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDeny); err != nil {
		t.Fatal(err)
	}
	if st, err := f.svc.RequestState(ctx, s2, out.RequestID); err != nil || st.Status != permissiondomain.OpenReadable {
		t.Fatalf("a reader told no: %+v, %v", st, err)
	}
	if _, err := f.svc.SetLevel(ctx, owner, 1); err != nil {
		t.Fatal(err)
	}
	far, _ := f.svc.Request(ctx, s3, work, "", true)
	if err := f.svc.DecideRequest(ctx, owner, far.RequestID, permissiondomain.DecisionDeny); err != nil {
		t.Fatal(err)
	}
	if st, err := f.svc.RequestState(ctx, s3, far.RequestID); err != nil || st.Status != permissiondomain.OpenDenied {
		t.Fatalf("a stranger told no: %+v, %v", st, err)
	}
	if mayEdit(t, f, s2) || mayEdit(t, f, s3) || len(f.store.grants) != 0 {
		t.Fatal("a no gave something")
	}
}

// Allow editing answers only a request to edit, and nobody edits an upload.
func TestEditOnlyWhereItCanBe(t *testing.T) {
	f := editFixture()
	if _, err := f.svc.SetLevel(ctx, owner, 1); err != nil {
		t.Fatal(err)
	}
	read, _ := f.svc.Request(ctx, s3, work, "", false)
	if err := f.svc.DecideRequest(ctx, owner, read.RequestID, permissiondomain.DecisionAllowEdit); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("Allow editing on a request to read: %v", err)
	}
	if len(f.store.grants) != 0 || f.store.requests[read.RequestID].Status != permissiondomain.RequestOpen {
		t.Fatal("the refused answer changed something")
	}
	if _, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: file.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Request(ctx, s3, file, "", true); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("asking to edit an upload: %v", err)
	}
	if _, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: file.ID, Scope: permissiondomain.ScopeSession, SubjectID: s2.SessionID, CanEdit: true}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("letting an agent edit an upload: %v", err)
	}
	if _, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeMachine, SubjectID: s3.MachineID, CanEdit: true}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("letting a whole computer edit: %v", err)
	}
	if len(f.store.requests) != 1 {
		t.Fatal("a refused ask left a request")
	}
}

// A request to read that waits becomes one to edit when the agent asks to
// edit: one card, and the owner is told it changed.
func TestReadRequestBecomesEdit(t *testing.T) {
	f := editFixture()
	if _, err := f.svc.SetLevel(ctx, owner, 1); err != nil {
		t.Fatal(err)
	}
	read, _ := f.svc.Request(ctx, s3, work, "to read", false)
	events := len(f.store.events)
	edit, err := f.svc.Request(ctx, s3, work, "", true)
	if err != nil || edit.RequestID != read.RequestID || edit.Status != permissiondomain.OpenWaiting || edit.Wants != WantsEdit {
		t.Fatalf("%+v, %v", edit, err)
	}
	r := f.store.requests[read.RequestID]
	if !r.WantsEdit || r.Reason != "to read" || len(f.store.requests) != 1 {
		t.Fatalf("the request: %+v", r)
	}
	if len(f.store.events) != events+1 || f.store.events[events].Kind != eventlogdomain.EventAccessChanged {
		t.Fatalf("events: %v", f.store.kinds())
	}
	// Asking only to read afterwards doesn't take the wish back.
	if _, err := f.svc.Request(ctx, s3, work, "", false); err != nil || !f.store.requests[read.RequestID].WantsEdit {
		t.Fatalf("a later read: %v", err)
	}
}

// The owner switches a session between Can edit and Can view, and adds
// editing without a request; a session that reads by a grant keeps that one.
func TestGrantEditSwitch(t *testing.T) {
	f := editFixture()
	g, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID})
	noErr(t, err)
	noErr(t, f.svc.SetGrantEdit(ctx, owner, g.GrantID, GrantEditInput{CanEdit: true}))
	list, _ := f.svc.Grants(ctx, owner)
	eq(t, "Can edit", []any{mayEdit(t, f, s3), len(list.Grants), list.Grants[0].CanEdit}, []any{true, 1, true})
	noErr(t, f.svc.SetGrantEdit(ctx, owner, g.GrantID, GrantEditInput{}))
	out, _ := f.svc.Request(ctx, s3, work, "", false)
	eq(t, "Can view: edits, reads", []any{mayEdit(t, f, s3), out.Status}, []any{false, permissiondomain.OpenReadable})
	same, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID, CanEdit: true})
	noErr(t, err)
	eq(t, "adding editing to a reader", []any{same.GrantID, len(f.store.grants), mayEdit(t, f, s3)}, []any{g.GrantID, 1, true})
	m, _ := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeMachine, SubjectID: s3.MachineID})
	if err := f.svc.SetGrantEdit(ctx, owner, m.GrantID, GrantEditInput{CanEdit: true}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a computer's grant: %v", err)
	}
	if err := f.svc.SetGrantEdit(ctx, owner, "g_none", GrantEditInput{CanEdit: true}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("no such grant: %v", err)
	}
	noErr(t, f.svc.RemoveGrant(ctx, owner, g.GrantID))
	eq(t, "removed", mayEdit(t, f, s3), false)
}

// No editing for a session that ended since it asked.
func TestNoEditForAnEndedSession(t *testing.T) {
	f := editFixture()
	g, _ := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID})
	f.store.dead = map[string]bool{s3.SessionID: true}
	if err := f.svc.SetGrantEdit(ctx, owner, g.GrantID, GrantEditInput{CanEdit: true}); err == nil {
		t.Fatal("an ended session was let to edit")
	}
	if f.store.grants[g.GrantID].CanEdit {
		t.Fatal("the grant changed")
	}
}

// Undo takes back what the answer gave: the grant it made, or the editing
// it added to a grant the session had, which stays to read.
func TestUndoAllowEditing(t *testing.T) {
	f := editFixture()
	out, _ := f.svc.Request(ctx, s2, work, "", true)
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionAllowEdit); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.UndoDecision(ctx, owner, out.RequestID); err != nil {
		t.Fatal(err)
	}
	if mayEdit(t, f, s2) || len(f.store.grants) != 0 || f.store.requests[out.RequestID].Status != permissiondomain.RequestOpen {
		t.Fatalf("after undo: grants %+v", f.store.grants)
	}

	f = editFixture()
	had, _ := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s2.SessionID})
	out, _ = f.svc.Request(ctx, s2, work, "", true)
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionAllowEdit); err != nil || !mayEdit(t, f, s2) {
		t.Fatalf("raising the grant it had: %v", err)
	}
	if err := f.svc.UndoDecision(ctx, owner, out.RequestID); err != nil {
		t.Fatal(err)
	}
	g, kept := f.store.grants[had.GrantID]
	if !kept || g.CanEdit || mayEdit(t, f, s2) {
		t.Fatalf("after undo: %+v", f.store.grants)
	}
}
