package permission

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The account's choice "Agents may edit" in the service: setting it, what a
// request to edit answers with it, and the list of who can edit.

func setAgentsEdit(t *testing.T, f fixture, choice permissiondomain.AgentsEdit) AccessSettings {
	t.Helper()
	out, err := f.svc.SetAgentsEdit(ctx, owner, string(choice))
	noErr(t, err)
	return out
}

func TestSetAgentsEdit(t *testing.T) {
	f := editFixture()
	got, err := f.svc.Settings(ctx, owner)
	noErr(t, err)
	eq(t, "before anybody chose", got.AgentsEdit, "own")
	if _, err := f.svc.SetAgentsEdit(ctx, owner, "all"); !kernel.Is(err, kernel.KindInvalid) || len(f.store.events) != 0 {
		t.Fatalf("a choice that does not exist: %v, %d events", err, len(f.store.events))
	}
	out := setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	eq(t, "the answer", []any{out.AgentsEdit, out.Level}, []any{"each_other", int(permissiondomain.DefaultLevel)})
	eq(t, "the event", []any{len(f.store.events), f.store.events[0].Kind}, []any{1, eventlogdomain.EventAccessLevel})
	got, err = f.svc.Settings(ctx, owner)
	noErr(t, err)
	eq(t, "read again", got.AgentsEdit, "each_other")
	// The level keeps it, and it keeps the level.
	_, err = f.svc.SetLevel(ctx, owner, permissiondomain.LevelAllAgents)
	noErr(t, err)
	out = setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	eq(t, "after a change of the level", []any{out.AgentsEdit, out.Level}, []any{"each_other", permissiondomain.LevelAllAgents})
}

// With each other's work on, a request to edit what the session can read is
// answered at once; what it can't read still waits for the owner, and so
// does the owner's canvas.
func TestAskToEditWithEachOthersWork(t *testing.T) {
	f := editFixture()
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	out, err := f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	eq(t, "a session that reads it", []any{out.Status, out.Wants, out.RequestID}, []any{permissiondomain.OpenEditable, WantsEdit, ""})
	out, err = f.svc.Request(ctx, s3, work, "", true)
	noErr(t, err)
	eq(t, "a session that can't read it", out.Status, permissiondomain.OpenWaiting)
	page := canvas
	page.Editable = true
	f.svc.artifacts.(fakeArtifacts)[page.ID] = page
	_, err = f.svc.SetLevel(ctx, owner, permissiondomain.LevelEverything)
	noErr(t, err)
	out, err = f.svc.Request(ctx, s2, page, "", true)
	noErr(t, err)
	eq(t, "the owner's canvas", out.Status, permissiondomain.OpenWaiting)
}

// The owner's no to a request to edit stands with each other's work on, also
// after a change of the level or of who can read the artifact. The session may
// ask to read again then, and Can edit is what ends the no.
func TestANoToEditingStandsUntilCanEdit(t *testing.T) {
	f := editFixture()
	out, err := f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	noErr(t, f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDeny))
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	if mayEdit(t, f, s2) {
		t.Fatal("the choice beat the owner's no")
	}
	_, err = f.svc.SetLevel(ctx, owner, permissiondomain.LevelAllAgents)
	noErr(t, err)
	if mayEdit(t, f, s2) {
		t.Fatal("a change of the level ended the owner's no")
	}
	if !mayEdit(t, f, s3) {
		t.Fatal("at this level the session on the other computer reads it, so it edits it")
	}
	noErr(t, f.svc.SetArtifactAccess(ctx, owner, work.ID, ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly}))
	out, err = f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	eq(t, "asking to edit again", out.Status, permissiondomain.OpenDenied)
	out, err = f.svc.Request(ctx, s2, work, "", false)
	noErr(t, err)
	eq(t, "asking to read again", out.Status, permissiondomain.OpenWaiting)
	noErr(t, f.svc.SetArtifactAccess(ctx, owner, work.ID, ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}))
	if mayEdit(t, f, s2) {
		t.Fatal("a change of who can read the artifact ended the owner's no to editing")
	}
	_, err = f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s2.SessionID, CanEdit: true})
	noErr(t, err)
	if !mayEdit(t, f, s2) {
		t.Fatal("Can edit did not end the no")
	}
}

// The list of who can edit beyond the maker: sessions with Can edit first,
// then those the choice lets. Ended sessions are not in it.
func TestEditorsOfAnArtifact(t *testing.T) {
	f := editFixture()
	editors := func() []EditorSession {
		t.Helper()
		acc, err := f.svc.ArtifactAccess(ctx, owner, work.ID)
		noErr(t, err)
		return acc.Editors
	}
	eq(t, "nobody allowed", len(editors()), 0)
	_, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID, CanEdit: true})
	noErr(t, err)
	eq(t, "a grant", editors(), []EditorSession{{SessionID: s3.SessionID, By: permissiondomain.EditGrant}})
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	eq(t, "a grant and the choice", editors(), []EditorSession{{SessionID: s3.SessionID, By: permissiondomain.EditGrant},
		{SessionID: s2.SessionID, By: permissiondomain.EditSetting}})
	f.store.dead = map[string]bool{s2.SessionID: true}
	eq(t, "an ended session", editors(), []EditorSession{{SessionID: s3.SessionID, By: permissiondomain.EditGrant}})
	acc, err := f.svc.ArtifactAccess(ctx, owner, file.ID)
	noErr(t, err)
	eq(t, "an upload", len(acc.Editors), 0)
}

// The access panel reads the level and the choice together. With nobody who
// could edit it reads no sessions and no refusals; the refusals only when
// the choice could let a session edit; and it hands on the maker's session
// when that was among the live ones.
func TestTheAccessPanelReadsOnlyWhatCanChangeIt(t *testing.T) {
	f := editFixture()
	reads := func(when string, choices, refusals, lives int, maker bool) {
		t.Helper()
		f.store.choices, f.store.refusals, f.store.lives = 0, 0, 0
		acc, err := f.svc.ArtifactAccess(ctx, owner, work.ID)
		noErr(t, err)
		if f.store.choices != choices || f.store.refusals != refusals || f.store.lives != lives || (acc.Maker != nil) != maker {
			t.Fatalf("%s: %d reads of the choices, %d of refusals, %d of live sessions, maker %+v; want %d, %d, %d, maker %v",
				when, f.store.choices, f.store.refusals, f.store.lives, acc.Maker, choices, refusals, lives, maker)
		}
		if maker && (acc.Maker.SessionID != work.SessionID || acc.Maker.By != "") {
			t.Fatalf("%s: the maker is %+v", when, acc.Maker)
		}
	}
	f.store.usedAt = map[string]time.Time{work.SessionID: f.svc.clock.Now()}
	reads("nobody could edit", 1, 0, 0, false)
	_, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s2.SessionID})
	noErr(t, err)
	reads("a session may only view", 1, 0, 0, false)
	_, err = f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID, CanEdit: true})
	noErr(t, err)
	reads("a session was let edit", 1, 0, 1, true)
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	reads("each other's work too", 1, 1, 1, true)
	f.store.usedAt[work.SessionID] = f.svc.clock.Now().Add(-accessdomain.SessionKeyIdleTTL)
	reads("the maker's key stopped working this instant", 1, 1, 1, false)
}

// Don't allow beats "Each other's work too" until the owner lets that session
// edit. Changing who can read the artifact, or hiding it for a while, is not
// that.
func TestDontAllowOutlastsAChangeOfWhoCanRead(t *testing.T) {
	f := editFixture()
	out, err := f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	noErr(t, f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDeny))
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	if mayEdit(t, f, s2) {
		t.Fatal("the choice beat the owner's no")
	}
	for _, hidden := range []bool{true, false} {
		noErr(t, f.svc.SetArtifactAccess(ctx, owner, work.ID, ArtifactAccessInput{Rule: permissiondomain.RuleFollow, Hidden: hidden}))
	}
	if mayEdit(t, f, s2) {
		t.Error("hiding the artifact and showing it again let a session edit that the owner refused")
	}
}
