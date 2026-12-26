package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An agent can't archive work while a request to publish or send it waits:
// the owner would not find the request. A no counts as waiting until it can't
// be undone any more, as the agent is told.
func TestAWaitingShareRequestStopsArchiving(t *testing.T) {
	for name, in := range map[string]sharing.AgentShareInput{"publish": toHost, "send": {ToPerson: "@bao"}} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			_, svc, _ := f.asking(t)
			out, err := svc.AgentShare(ctx, f.agent, f.artifact, in)
			must(t, err)
			refused := func(when string) {
				t.Helper()
				err := f.Library.Archive(ctx, f.agent, f.artifact)
				wantKind(t, err, kernel.KindConflict, "archiving "+when)
				if !strings.Contains(err.Error(), "a request to share artifact "+f.artifact+" waits for your human's answer") {
					t.Fatal(err)
				}
			}
			refused("while it waits")
			_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
			must(t, err)
			refused("while the no can be undone")
			f.Clock.Advance(sharingdomain.UndoWindow)
			must(t, f.Library.Archive(ctx, f.agent, f.artifact))
		})
	}
}

// After the yes nothing waits, so the work can be put away.
func TestAnAllowedRequestDoesNotStopArchiving(t *testing.T) {
	f := setup(t)
	_, svc, _ := f.asking(t)
	out, err := svc.AgentShare(ctx, f.agent, f.artifact, toHost)
	must(t, err)
	_, err = svc.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: 1})
	must(t, err)
	must(t, f.Library.Archive(ctx, f.agent, f.artifact))
}
