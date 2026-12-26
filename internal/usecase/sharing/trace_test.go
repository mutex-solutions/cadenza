package sharing_test

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// What was done with pages and copies is in the artifact's trace.
func TestPagesAndCopiesAreInTheTrace(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		name := "For the team"
		p.set(t, c.ID, sharing.CopySetInput{Name: &name})
		p.set(t, c.ID, sharing.CopySetInput{Name: &name}) // changes nothing
		must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
		out, err := p.svc.Trace(ctx, library.Caller{Account: p.ana}, p.artifact, 0, 0)
		must(t, err)
		var did []string
		for _, l := range out.Lines {
			did = append(did, l.ByKind+" "+l.Action)
			if l.SubjectKind == librarydomain.SubjectCopy && l.SubjectID != c.ID {
				t.Errorf("about %q, not %q", l.SubjectID, c.ID)
			}
		}
		if want := []string{"person page_removed", "person page_changed", "person page_made", "agent version"}; !slices.Equal(did, want) {
			t.Errorf("the trace: %q, want %q", did, want)
		}
	})
}

// The trace is the owner's: a person who may edit finds no artifact there.
func TestTheTraceIsTheOwners(t *testing.T) {
	f := setup(t)
	must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: f.bao,
		Role: librarydomain.RoleEdit, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start}))
	if _, err := f.Library.Resolve(ctx, library.Caller{Account: f.bao}, f.artifact, librarydomain.RoleView); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]library.Caller{"who may edit": {Account: f.bao}, "a stranger": {Account: f.chi},
		"the owner's agent": {Account: f.ana, SessionID: f.agent.SessionID}} {
		_, err := f.Sharing.Trace(ctx, c, f.artifact, 0, 0)
		wantKind(t, err, kernel.KindNotFound, name)
	}
}

// words is the trace of an artifact of Ana's, oldest line first, each as "who action".
func (f *fixture) words(t *testing.T, svc *sharing.Service, id string) []string {
	t.Helper()
	out, err := svc.Trace(ctx, library.Caller{Account: f.ana}, id, 0, 0)
	must(t, err)
	var did []string
	for _, l := range out.Lines {
		did = append(did, l.ByKind+" "+l.Action)
	}
	slices.Reverse(did)
	return did
}

// A page that shows another version, and one that is kept up to date from now
// on or no longer, is in the trace: by the owner, and by the server when it
// sends the new version out by itself.
func TestAPagesVersionsAreInTheTrace(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		p.publish(t, p.artifact)
		_, err := p.svc.UpdateCopy(ctx, p.ana, c.ID)
		must(t, err)
		_, err = p.svc.SetSync(ctx, p.ana, c.ID, true)
		must(t, err)
		p.publish(t, p.artifact)
		if n, err := p.svc.SyncDue(ctx); err != nil || n != 1 {
			t.Fatalf("kept up to date: %d %v", n, err)
		}
		_, err = p.svc.SetSync(ctx, p.ana, c.ID, false)
		must(t, err)
		want := []string{"agent version", "person page_made", "agent version", "person page_updated", "person sync_on",
			"agent version", "server page_updated", "person sync_off"}
		if did := p.words(t, p.svc, p.artifact); !slices.Equal(did, want) {
			t.Errorf("the trace: %q, want %q", did, want)
		}
	})
}

// What an agent does to its link is the agent's in the trace, never the
// owner's. Taking a dead one off the list: TestAgentsShareAgainWhenTheirPageIsGone.
func TestAnAgentsWorkOnALinkIsTheAgents(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.publishing(t)
	share := func(sync bool) {
		t.Helper()
		_, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: linkHost, Sync: sync})
		must(t, err)
	}
	share(false)
	f.publish(t, f.artifact)
	share(true)
	want := []string{"agent version", "agent page_made", "agent version", "agent page_updated", "agent sync_on"}
	if did := f.words(t, svc, f.artifact); !slices.Equal(did, want) {
		t.Errorf("the trace: %q, want %q", did, want)
	}
}

// A block ends what is shared between the two, whoever blocks: on the
// blocker's artifacts the other one is removed, on the other's the blocker
// leaves. Taking the block away changes nothing back. The trace says who did
// it to whom, and nothing where somebody was only invited.
func TestABlockEndsEverythingSharedBothWays(t *testing.T) {
	f := setup(t)
	f.Handle(t, f.ana, "ana")
	put := func(owner kernel.OwnerID, id string, person kernel.OwnerID, state string) {
		must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: owner, ArtifactID: id, Person: person,
			Role: librarydomain.RoleEdit, State: state, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start}))
	}
	note := func(owner kernel.OwnerID, title string) string {
		th := library.NewThread(library.Actor{Owner: owner, SessionID: "s_1", MachineID: "m_1"}, title, testkit.Start)
		must(t, f.Store.Library().CreateThread(ctx, th))
		return th.ID
	}
	anas, waiting, baos, asked := f.artifact, note(f.ana, "Waiting"), note(f.bao, "Bao's"), note(f.bao, "Asked")
	put(f.ana, anas, f.bao, librarydomain.ShareIn)
	put(f.ana, anas, f.chi, librarydomain.ShareIn)
	put(f.ana, waiting, f.bao, librarydomain.ShareInvited)
	put(f.bao, baos, f.ana, librarydomain.ShareIn)
	put(f.bao, asked, f.ana, librarydomain.ShareInvited)
	must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), true))
	must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), false))
	for _, c := range []struct {
		owner kernel.OwnerID
		id    string
		who   kernel.OwnerID
		want  string
	}{{f.ana, anas, f.bao, librarydomain.ShareRemoved}, {f.ana, anas, f.chi, librarydomain.ShareIn}, {f.ana, waiting, f.bao, librarydomain.ShareRemoved},
		{f.bao, baos, f.ana, librarydomain.ShareLeft}, {f.bao, asked, f.ana, librarydomain.ShareDeclined}} {
		rows, err := f.Store.Sharing().ListSharePeople(ctx, c.owner, c.id)
		must(t, err)
		i := slices.IndexFunc(rows, func(p sharing.SharePerson) bool { return p.Person == c.who })
		if i < 0 || rows[i].State != c.want {
			t.Errorf("%s with %s: %+v, want %q", c.who, c.id, rows, c.want)
		}
	}
	lines := func(owner kernel.OwnerID, id string) []sharing.TraceEntry {
		t.Helper()
		out, err := f.Sharing.Trace(ctx, library.Caller{Account: owner}, id, 0, 0)
		must(t, err)
		return slices.DeleteFunc(out.Lines, func(l sharing.TraceEntry) bool { return l.SubjectKind != librarydomain.SubjectPerson })
	}
	for _, c := range []struct {
		owner      kernel.OwnerID
		id, action string
		about      kernel.OwnerID
	}{{f.ana, anas, librarydomain.TracePersonOut, f.bao}, {f.bao, baos, librarydomain.TracePersonLeft, f.ana}} {
		got := lines(c.owner, c.id)
		if len(got) != 1 || got[0].Action != c.action || got[0].Person.ID != string(f.ana) || got[0].About.ID != string(c.about) || got[0].RoleFrom != librarydomain.RoleEdit {
			t.Errorf("the trace of %s: %+v, want %s about %s", c.id, got, c.action, c.about)
		}
	}
	for owner, id := range map[kernel.OwnerID]string{f.ana: waiting, f.bao: asked} {
		if got := lines(owner, id); len(got) != 0 {
			t.Errorf("the trace tells of an invitation: %+v", got)
		}
	}
}
