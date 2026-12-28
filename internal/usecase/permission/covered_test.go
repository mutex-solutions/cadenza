package permission

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// A request to edit that waits when the owner turns on "Each other's work
// too" has its answer: the agent hears that it may edit, and no card is left
// that asks for what the agent has.
func TestAWaitingRequestIsAnsweredByEachOthersWork(t *testing.T) {
	f := editFixture()
	out, err := f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	eq(t, "before the choice", out.Status, permissiondomain.OpenWaiting)
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	if !mayEdit(t, f, s2) {
		t.Fatal("the choice does not let it edit")
	}
	got, err := f.svc.RequestState(ctx, s2, out.RequestID)
	noErr(t, err)
	if got.Status != permissiondomain.OpenEditable {
		t.Errorf("the waiting agent hears %q, want %q", got.Status, permissiondomain.OpenEditable)
	}
	reqs, err := f.svc.Requests(ctx, owner)
	noErr(t, err)
	if len(reqs.Requests) != 0 {
		t.Errorf("%d cards still ask to allow what the agent may do already", len(reqs.Requests))
	}
}

// Whatever lets the agent do what it waits for answers its request, once, and
// makes no permission of its own: taking the change back takes the access too.
func TestAChangeAnswersTheRequestsItCovers(t *testing.T) {
	for name, c := range map[string]struct {
		edit   bool
		before permissiondomain.AgentsEdit
		change func(t *testing.T, f fixture)
		want   string
	}{
		"a wider level": {false, permissiondomain.AgentsEditOwn, func(t *testing.T, f fixture) {
			_, err := f.svc.SetLevel(ctx, owner, permissiondomain.LevelAllAgents)
			noErr(t, err)
		}, permissiondomain.OpenReadable},
		"a wider level, with each other's work on": {true, permissiondomain.AgentsEditEachOther, func(t *testing.T, f fixture) {
			_, err := f.svc.SetLevel(ctx, owner, permissiondomain.LevelAllAgents)
			noErr(t, err)
		}, permissiondomain.OpenEditable},
		"the artifact's rule": {false, permissiondomain.AgentsEditOwn, func(t *testing.T, f fixture) {
			noErr(t, f.svc.SetArtifactAccess(ctx, owner, work.ID, ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}))
		}, permissiondomain.OpenReadable},
		"Can edit": {true, permissiondomain.AgentsEditOwn, func(t *testing.T, f fixture) {
			_, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: work.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID, CanEdit: true})
			noErr(t, err)
		}, permissiondomain.OpenEditable},
		"reading only": {true, permissiondomain.AgentsEditOwn, func(t *testing.T, f fixture) {
			_, err := f.svc.SetLevel(ctx, owner, permissiondomain.LevelAllAgents)
			noErr(t, err)
		}, permissiondomain.OpenWaiting},
	} {
		t.Run(name, func(t *testing.T) {
			f := editFixture()
			setAgentsEdit(t, f, c.before)
			asked, err := f.svc.Request(ctx, s3, work, "", c.edit)
			noErr(t, err)
			eq(t, "before", asked.Status, permissiondomain.OpenWaiting)
			c.change(t, f)
			c.change(t, f)
			got, err := f.svc.RequestState(ctx, s3, asked.RequestID)
			noErr(t, err)
			eq(t, "after", got.Status, c.want)
			told := 0
			for _, e := range f.store.events {
				if e.Kind == eventlogdomain.EventAccessDecided && e.RefID == asked.RequestID && e.SessionID == s3.SessionID {
					told++
				}
			}
			want := 1
			if c.want == permissiondomain.OpenWaiting {
				want = 0
			}
			eq(t, "how often the wait was woken", told, want)
		})
	}
}

// Back to "Only their own work", the session that was answered by the setting
// can't edit.
func TestAnAnswerByTheSettingIsNoPermission(t *testing.T) {
	f := editFixture()
	_, err := f.svc.Request(ctx, s2, work, "", true)
	noErr(t, err)
	setAgentsEdit(t, f, permissiondomain.AgentsEditEachOther)
	setAgentsEdit(t, f, permissiondomain.AgentsEditOwn)
	if mayEdit(t, f, s2) || len(f.store.grants) != 0 {
		t.Fatalf("it still edits: %v, permissions %+v", mayEdit(t, f, s2), f.store.grants)
	}
}

// The level widens between the agent's first lookup and storing its request.
type widenedBeforeAsk struct{ Store }

func (s widenedBeforeAsk) PolicyFor(ctx context.Context, v permissiondomain.Viewer, ids ...string) (permissiondomain.PolicyData, error) {
	d, err := s.Store.PolicyFor(ctx, v, ids...)
	d.Level = permissiondomain.DefaultLevel
	return d, err
}

func TestEverythingCoversAnIncomingMemberRequest(t *testing.T) {
	f := newFixture()
	shared := canvas
	shared.Shared = true
	f.svc.artifacts.(fakeArtifacts)[shared.ID] = shared
	_, err := f.svc.SetLevel(ctx, owner, permissiondomain.LevelEverything)
	noErr(t, err)
	f.svc.store = widenedBeforeAsk{f.store}
	got, err := f.svc.Request(ctx, s3, shared, "read", false)
	noErr(t, err)
	if got.Status != permissiondomain.OpenReadable || len(f.store.requests) != 0 {
		t.Fatalf("already covered: %+v, %d requests", got, len(f.store.requests))
	}
}
