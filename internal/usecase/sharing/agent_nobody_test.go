package sharing_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A send to a handle nobody has can't work on a later try either: allowing
// it closes the request, and the agent that waits hears why instead of
// waiting for ever.
func TestAllowedSendToNobodyClosesTheRequest(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@nobody"})
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting {
		t.Fatalf("asked: %+v", out)
	}
	_, err = f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
	wantKind(t, err, kernel.KindNotFound, "the owner allowing a send to nobody")
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 0 {
		t.Fatalf("the request still waits for the owner: %+v", reqs.Requests)
	}
	_, err = f.Sharing.PublishRequestState(ctx, f.agent, out.RequestID)
	wantKind(t, err, kernel.KindNotFound, "the agent's wait")
	if msg := err.Error(); !strings.Contains(msg, "nobody is @nobody") {
		t.Fatalf("the agent is not told why: %v", err)
	}
	// The right handle afterwards is a new request.
	again, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if again.Status != sharingdomain.ShareWaiting || again.RequestID == out.RequestID {
		t.Fatalf("sharing again: %+v", again)
	}
}

// refusingRemote is a source that answers every new copy with one error.
type refusingRemote struct {
	recordingRemote
	err error
}

func (r *refusingRemote) Create(context.Context, sharing.Conn, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, r.err
}

// Through a connected source it is the same, but only when the source says
// that nobody has the handle: any other refusal may work on a later try, so
// the request goes back to waiting.
func TestAllowedSendThroughASourceClosesOnlyForNobody(t *testing.T) {
	missing := kernel.NotFound("the source says: nobody is @nobody on host.test")
	for name, c := range map[string]struct {
		err    error
		closes bool
	}{
		"nobody has the handle": {missing.WithReason(kernel.ReasonNobody), true},
		"another not found":     {missing, false},
		"source away":           {kernel.Unavailable("can't reach the source"), false},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "https://host.test", Key: sharingdomain.PrefixHostKey + "k"})
			must(t, err)
			svc := testService(f, f.Store.Sharing(), &refusingRemote{err: c.err})
			out, err := svc.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@nobody", Host: h.ID})
			must(t, err)
			_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 0})
			wantKind(t, err, kernel.KindOf(c.err), "allow")
			st, err := svc.PublishRequestState(ctx, f.agent, out.RequestID)
			if closed := kernel.Is(err, kernel.KindNotFound); closed != c.closes || !closed && st.Status != sharingdomain.ShareWaiting {
				t.Fatalf("closed %v, want %v: %+v %v", closed, c.closes, st, err)
			}
		})
	}
}

// An allow that names its version closes a send to nobody too, and only that
// request: the one for a copy that keeps up to date was not answered and
// still waits for the owner.
func TestAllowedSendToNobodyClosesOnlyTheRequestAnswered(t *testing.T) {
	f := setup(t)
	once, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@nobody"})
	must(t, err)
	kept, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@nobody", Sync: true})
	must(t, err)
	wantKind(t, f.allow(t, once.RequestID, 1), kernel.KindNotFound, "allowing version 1 for nobody")
	if got := f.status(t, once.RequestID); got != sharingdomain.RequestUnsendable {
		t.Fatalf("the allowed request is %s, want unsendable", got)
	}
	if got := f.status(t, kept.RequestID); got != sharingdomain.RequestOpen {
		t.Fatalf("the request nobody answered is %s, want open", got)
	}
	if sent := f.sentVersions(t); len(sent) != 0 {
		t.Fatalf("copies went out: %v", sent)
	}
}
