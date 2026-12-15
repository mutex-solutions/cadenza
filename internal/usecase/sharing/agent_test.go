package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Every send to a person waits for the owner's OK and goes out "sent by"
// the agent; a denied one never goes out (R41).
func TestAgentSendsWaitForTheOwner(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{})
	wantKind(t, err, kernel.KindInvalid, "no destination")
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{To: "Nowhere"})
	wantKind(t, err, kernel.KindNotFound, "an unknown host")
	out, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	if out.Status != sharingdomain.ShareWaiting || len(f.shared(t, f.bao)) != 0 {
		t.Fatalf("waiting %+v", out)
	}
	deny, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@chi"})
	must(t, err)
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	if len(reqs.Requests) != 2 || reqs.Requests[0].Agent == "" {
		t.Fatalf("requests %+v", reqs)
	}
	allowed, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharingdomain.PublishAllow)
	must(t, err)
	items := f.shared(t, f.bao)
	if allowed.Status != sharingdomain.CopySent || len(items) != 1 || items[0].SentBy != "Claude Code" {
		t.Fatalf("allowed %+v %+v", allowed, items)
	}
	denied, err := f.Sharing.DecidePublish(ctx, f.ana, deny.RequestID, sharingdomain.PublishDeny)
	must(t, err)
	if denied.Status != sharingdomain.RequestDenied || len(f.shared(t, f.chi)) != 0 {
		t.Fatalf("denied %+v", denied)
	}
	_, err = f.Sharing.DecidePublish(ctx, f.ana, deny.RequestID, sharingdomain.PublishAllow)
	wantKind(t, err, kernel.KindConflict, "answering twice")
}

// One session may have only so many requests waiting (R70).
func TestAgentRequestsPerSession(t *testing.T) {
	f := setup(t)
	for range sharingdomain.MaxOpenPerSession {
		_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
		must(t, err)
	}
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "one request too many")
}
