package sharing_test

// Allow sends the version the owner was shown, and a request for a copy that
// keeps up to date is never the same request as one for a single copy.

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// sentVersions are the versions of the copies of Ana's artifact that are out.
func (f *fixture) sentVersions(t *testing.T) []int {
	t.Helper()
	out, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	vs := make([]int, 0, len(out.Copies))
	for _, c := range out.Copies {
		vs = append(vs, c.Version)
	}
	return vs
}

func (f *fixture) allow(t *testing.T, id string, version int) error {
	t.Helper()
	_, err := f.Sharing.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishAllow, Version: version})
	return err
}

// The request names the version Allow would send and whether the copy keeps
// up to date; once the work moves on it names the new version.
func TestRequestNamesItsVersionAndMode(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Sync: true})
	must(t, err)
	if got := f.waiting(t); got.Version != 1 || !got.Sync {
		t.Fatalf("the request shows version %d, sync %v; want version 1 that keeps up to date", got.Version, got.Sync)
	}
	f.publish(t, f.artifact)
	if got := f.waiting(t); got.Version != 2 {
		t.Fatalf("after a new version the request shows version %d, want 2", got.Version)
	}
}

// The request says how many pages Allow would send, for the version it names.
func TestRequestCountsThePagesOfItsVersion(t *testing.T) {
	f := setup(t)
	f.ask(t, f.agent, "")
	if got := f.waiting(t); got.Pages != 0 {
		t.Fatalf("a version without pages counts %d", got.Pages)
	}
	pages := `{"$pages":[
		{"id":"start","title":"Start","blocks":[{"block":"text","value":"Hello"}]},
		{"id":"plan","title":"Plan","blocks":[{"block":"text","value":"One"}]},
		{"id":"costs","title":"Costs","blocks":[{"block":"text","value":"Few"}]}]}`
	_, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", ThreadID: f.artifact, RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &f.file}, {Template: template.LayoutName, Version: template.LayoutVersion, Data: []byte(pages)}}})
	must(t, err)
	if got := f.waiting(t); got.Version != 2 || got.Pages != 3 {
		t.Fatalf("the request shows version %d with %d pages, want version 2 with 3", got.Version, got.Pages)
	}
}

// Allowing version 1 after the agent posted version 2 sends nothing: the
// request waits, now for version 2, and allowing that one sends version 2.
func TestAllowRefusesAVersionThatIsNotTheLatest(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	f.publish(t, f.artifact)
	err := f.allow(t, out.RequestID, 1)
	wantKind(t, err, kernel.KindConflict, "allowing version 1 when version 2 exists")
	if kernelFix(err) == "" {
		t.Fatalf("the refusal says nothing to do: %v", err)
	}
	if got := f.sentVersions(t); len(got) != 0 {
		t.Fatalf("a refused allow sent versions %v", got)
	}
	req, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, out.RequestID)
	must(t, err)
	if req.Status != sharingdomain.RequestOpen || req.Version != 1 {
		t.Fatalf("the refused request is %s for version %d, want it left open as the agent asked", req.Status, req.Version)
	}
	must(t, f.allow(t, out.RequestID, 2))
	if got := f.sentVersions(t); len(got) != 1 || got[0] != 2 {
		t.Fatalf("sent versions %v, want [2]", got)
	}
}

// A version that does not exist is refused like an old one.
func TestAllowRefusesAVersionThatDoesNotExist(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	wantKind(t, f.allow(t, out.RequestID, 7), kernel.KindConflict, "allowing version 7 of one")
	if got := f.sentVersions(t); len(got) != 0 {
		t.Fatalf("sent versions %v", got)
	}
}

// oldRequest is an ask for Bao stored before requests kept versions.
func (f *fixture) oldRequest(t *testing.T) string {
	t.Helper()
	id := kernel.NewID("pr")
	must(t, f.Store.Sharing().CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: id, Owner: f.ana,
		SessionID: f.agent.SessionID, MachineID: f.agent.MachineID, Agent: f.agent.Agent, ArtifactID: f.artifact,
		Dest: sharingdomain.DestPerson, To: "@bao", Status: sharingdomain.RequestOpen, CreatedAt: f.Clock.Now()}))
	return id
}

// A request made before versions were kept shows the latest version, and an
// Allow is checked against that. An app that names none can't allow it:
// nobody knows what it showed. The agent asking again finds the same request.
func TestRequestFromBeforeVersionsStillWorks(t *testing.T) {
	f := setup(t)
	id := f.oldRequest(t)
	if out := f.ask(t, f.agent, ""); out.RequestID != id {
		t.Fatalf("the same ask after the update got %s, want %s", out.RequestID, id)
	}
	f.publish(t, f.artifact)
	if got := f.waiting(t); got.ID != id || got.Version != 2 {
		t.Fatalf("an old request shows %+v, want version 2 of %s", got, id)
	}
	for _, version := range []int{0, 1} {
		wantKind(t, f.allow(t, id, version), kernel.KindConflict, "naming version "+strconv.Itoa(version))
	}
	must(t, f.allow(t, id, 2))
	if got := f.sentVersions(t); len(got) != 1 || got[0] != 2 {
		t.Fatalf("sent versions %v, want [2]", got)
	}
}

// The request says the version's number as the tabs do, without the posts
// that are only a question, and so does the refusal.
func TestRequestNumbersVersionsAsTheTabsDo(t *testing.T) {
	f := setup(t)
	_, err := f.Library.Ask(ctx, f.agent, library.AskInput{Text: "Blue?", Why: "unclear", IfYes: "I use it", IfNo: "I don't",
		ThreadID: f.artifact, RetryID: "q1"})
	must(t, err)
	f.publish(t, f.artifact)
	out := f.ask(t, f.agent, "")
	if got := f.waiting(t); got.Version != 3 || got.Number != 2 {
		t.Fatalf("the request shows version %d as number %d, want 3 as 2", got.Version, got.Number)
	}
	if err := f.allow(t, out.RequestID, 1); err == nil || !strings.Contains(err.Error(), "now version 2") {
		t.Fatalf("the refusal says %v, want version 2", err)
	}
}

// Asking for a copy that keeps up to date while a request for a single copy
// waits is a second request, and each says which it is.
func TestKeepUpToDateIsItsOwnRequest(t *testing.T) {
	f := setup(t)
	once, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	must(t, err)
	synced, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Sync: true})
	must(t, err)
	if synced.RequestID == once.RequestID {
		t.Fatalf("a request that keeps up to date was merged with the one for a single copy (%s)", once.RequestID)
	}
	reqs, err := f.Sharing.PublishRequests(ctx, f.ana)
	must(t, err)
	modes := map[string]bool{}
	for _, r := range reqs.Requests {
		modes[r.ID] = r.Sync
	}
	if len(modes) != 2 || modes[once.RequestID] || !modes[synced.RequestID] {
		t.Fatalf("requests %+v", reqs.Requests)
	}
	// Each repeat finds its own.
	again, err := f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Sync: true})
	must(t, err)
	if again.RequestID != synced.RequestID {
		t.Fatalf("the repeat got %s, want %s", again.RequestID, synced.RequestID)
	}
}

// Asking again after a new version is a new request for that version. The
// one for the old version closes: nothing could be allowed from it any more.
func TestAskForANewVersionIsANewRequest(t *testing.T) {
	f := setup(t)
	first := f.ask(t, f.agent, "")
	f.publish(t, f.artifact)
	second := f.ask(t, f.agent, "")
	if second.RequestID == first.RequestID || second.Status != sharingdomain.ShareWaiting {
		t.Fatalf("the ask for version 2 got %+v, the one for version 1 was %s", second, first.RequestID)
	}
	if got := f.waiting(t); got.ID != second.RequestID || got.Version != 2 {
		t.Fatalf("waiting: %+v, want %s for version 2", got, second.RequestID)
	}
	old, err := f.Store.Sharing().GetPublishRequest(ctx, f.ana, first.RequestID)
	must(t, err)
	if old.Status != sharingdomain.RequestExpired || old.Version != 1 {
		t.Fatalf("the request for version 1 is %s for version %d", old.Status, old.Version)
	}
	wantKind(t, f.allow(t, first.RequestID, 1), kernel.KindConflict, "allowing the closed request")
	// Replacing its own request leaves the session's count as it was.
	for range sharingdomain.MaxOpenPerSession {
		f.publish(t, f.artifact)
		f.ask(t, f.agent, "")
	}
}

// A no covers the place, whatever the version or the kind of copy: a new
// version or asking for one that keeps up to date is not a way to ask again.
func TestANoCoversEveryVersionAndMode(t *testing.T) {
	f := setup(t)
	out := f.ask(t, f.agent, "")
	_, err := f.Sharing.DecidePublish(ctx, f.ana, out.RequestID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
	must(t, err)
	f.Clock.Advance(sharingdomain.UndoWindow)
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao", Sync: true})
	wantKind(t, err, kernel.KindForbidden, "asking for a copy that keeps up to date after a no")
	f.publish(t, f.artifact)
	_, err = f.Sharing.AgentShare(ctx, f.agent, f.artifact, sharing.AgentShareInput{ToPerson: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "asking for the new version after a no")
}

// An allow that a crash left under way, with no copy out yet, is checked
// like any other when it is tried again: the work moved on, so it waits.
func TestInterruptedAllowIsCheckedAgain(t *testing.T) {
	f := setup(t)
	st := f.Store.Sharing()
	out := f.ask(t, f.agent, "")
	if ok, err := st.ClaimPublishRequest(ctx, f.ana, out.RequestID, f.Clock.Now(), 1); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	f.publish(t, f.artifact)
	wantKind(t, f.allow(t, out.RequestID, 1), kernel.KindConflict, "resuming an allow of version 1 when version 2 exists")
	req, err := st.GetPublishRequest(ctx, f.ana, out.RequestID)
	must(t, err)
	if req.Status != sharingdomain.RequestOpen || len(f.sentVersions(t)) != 0 {
		t.Fatalf("the request is %s for version %d, sent %v", req.Status, req.Version, f.sentVersions(t))
	}
	must(t, f.allow(t, out.RequestID, 2))
	req, err = st.GetPublishRequest(ctx, f.ana, out.RequestID)
	must(t, err)
	if got := f.sentVersions(t); len(got) != 1 || got[0] != 2 || req.Status != sharingdomain.RequestAllowed || req.Version != 2 {
		t.Fatalf("sent versions %v, the request is %s for version %d", got, req.Status, req.Version)
	}
}
