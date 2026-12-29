package sharing_test

// What removing a machine does to the publish and send requests its agents
// left waiting: they close, and nothing goes out.

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestRemoveMachineClosesItsSendRequests(t *testing.T) {
	f := setup(t)
	_, err := f.Permission.SetLevel(ctx, f.ana, permissiondomain.LevelAllAgents)
	must(t, err)
	_, other := f.Session(t, f.Machine(t, "vm2"), "session-2")
	toBao, toChi := sharing.AgentShareInput{ToPerson: "@bao"}, sharing.AgentShareInput{ToPerson: "@chi"}
	gone, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, toBao)
	must(t, err)
	stays, err := f.Sharing.AgentShare(ctx, other, f.artifact, toChi)
	must(t, err)
	must(t, f.Access.RemoveMachine(ctx, f.ana, f.agent.MachineID))

	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 1 || reqs.Requests[0].ID != stays.RequestID {
		t.Fatalf("only the other machine's request stays: %+v", reqs.Requests)
	}
	_, err = f.Sharing.DecidePublish(ctx, f.ana, gone.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	wantKind(t, err, kernel.KindConflict, "allowing a closed request")
	if n := len(f.shared(t, f.bao)); n != 0 {
		t.Fatalf("closing sent %d copies", n)
	}
	// The owner said nothing, so another agent may still ask for the same.
	again, err := f.Sharing.AgentShare(ctx, other, f.artifact, toBao)
	must(t, err)
	if again.Status != sharingdomain.ShareWaiting || again.RequestID == gone.RequestID {
		t.Fatalf("asking again: %+v", again)
	}
}

// An allow under way when the machine is removed is the owner's own yes and
// carries on; if its copy fails, the request closes instead of reopening.
func TestRemoveMachineDuringAnAllow(t *testing.T) {
	f := setup(t)
	st := f.Store.Sharing()
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if ok, err := st.ClaimPublishRequest(ctx, f.ana, out.RequestID, f.Clock.Now(), 0); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	must(t, f.Access.RemoveMachine(ctx, f.ana, f.agent.MachineID))
	if req, err := st.GetPublishRequest(ctx, f.ana, out.RequestID); err != nil || req.Status != sharingdomain.RequestPublishing {
		t.Fatalf("under way: %+v %v", req, err)
	}
	must(t, st.ReleasePublishRequest(ctx, f.ana, out.RequestID))
	if req, err := st.GetPublishRequest(ctx, f.ana, out.RequestID); err != nil || req.Status != sharingdomain.RequestExpired {
		t.Fatalf("after its copy failed: %+v %v", req, err)
	}
}

// Ending one session closes its requests to publish or send, and leaves what the machine's other
// sessions asked.
func TestEndingASessionClosesWhatItAsked(t *testing.T) {
	f := setup(t)
	_, err := f.Permission.SetLevel(ctx, f.ana, permissiondomain.LevelAllAgents)
	must(t, err)
	key := f.Machine(t, "vm2")
	_, ends := f.Session(t, key, "session-2")
	_, stays := f.Session(t, key, "session-3")
	asks := func(by library.Actor, to string) (request, question string) {
		t.Helper()
		out, err := f.Sharing.AgentShare(ctx, by, f.artifact, sharing.AgentShareInput{ToPerson: to})
		must(t, err)
		q, err := f.Library.Ask(ctx, by, library.AskInput{Title: "T", Text: "which?", RetryID: kernel.NewID("r")})
		must(t, err)
		return out.RequestID, q.QuestionID
	}
	gone, dismissed := asks(ends, "@bao")
	kept, open := asks(stays, "@chi")
	before, err := f.Store.Events().LatestSeq(ctx, f.ana)
	must(t, err)
	must(t, f.Access.RevokeSession(ctx, f.ana, ends.SessionID))

	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 1 || reqs.Requests[0].ID != kept {
		t.Errorf("only the other session's request stays: %+v", reqs.Requests)
	}
	_, err = f.Sharing.DecidePublish(ctx, f.ana, gone, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	wantKind(t, err, kernel.KindConflict, "allowing a closed request")
	if n := len(f.shared(t, f.bao)); n != 0 {
		t.Errorf("closing sent %d copies", n)
	}
	for id, want := range map[string]bool{dismissed: true, open: true} {
		q, err := f.Store.Library().GetQuestion(ctx, f.ana, id)
		must(t, err)
		if q.Open() != want {
			t.Errorf("question %s is open: %v, want %v", id, q.Open(), want)
		}
	}
	evs, err := f.Store.Events().ListEvents(ctx, f.ana, before, 20)
	must(t, err)
	told := map[string]string{}
	for _, e := range evs {
		told[e.RefID] = e.Kind
	}
	if told[gone] != sharingdomain.EventPublishDecided {
		t.Errorf("the owner's apps hear %v", told)
	}
}

// A no for a session that ended since can't be taken back.
func TestNoUndoForAnEndedSession(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	_, err = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	must(t, f.Access.RevokeSession(ctx, f.ana, f.agent.SessionID))
	err = f.Sharing.UndoPublishDecision(ctx, f.ana, out.RequestID)
	if wantKind(t, err, kernel.KindConflict, "undo"); !strings.Contains(err.Error(), "session that asked has ended") {
		t.Errorf("it says %v", err)
	}
}
