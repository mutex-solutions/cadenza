package sharing_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// writes adds a reply to the artifact as who.
func (f *fixture) writes(t *testing.T, who kernel.OwnerID, text string) {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, "edit")
	must(t, err)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	_, err = f.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: text})
	must(t, err)
}

func (f *fixture) state(t *testing.T, person kernel.OwnerID) string {
	t.Helper()
	row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, person)
	if kernel.Is(err, kernel.KindNotFound) {
		return ""
	}
	must(t, err)
	return row.State
}

func unknownNames(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "@nobody%d ", i)
	}
	return b.String()
}

func (f *fixture) sendByHand(to string) error {
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: to})
	return err
}

func TestMentionsOfEachOwnerHaveATurn(t *testing.T) {
	f := setup(t)
	for i := range 500 {
		must(t, f.Store.Library().QueueMention(ctx, library.Mention{Owner: f.ana, ArtifactID: f.artifact, Place: "p",
			By: librarydomain.ByAgent(f.agent.SessionID, f.ana), Handle: fmt.Sprintf("nobody%d", i), At: f.Clock.Now()}))
	}
	theirs := f.work(t, f.chi)
	must(t, f.Store.Library().QueueMention(ctx, library.Mention{Owner: f.chi, ArtifactID: theirs, Place: "p", By: library.ByPerson(f.chi),
		Handle: "bao", At: f.Clock.Now()}))
	must(t, f.Sharing.ProcessMentions(ctx))
	if row, err := f.Store.Sharing().GetSharePerson(ctx, theirs, f.bao); err != nil || row.State != "invited" {
		t.Fatalf("one owner's long queue holds up another's name: %+v %v", row, err)
	}
	for range 3 { // 500 names nobody has take her agents three hours
		f.Clock.Advance(time.Hour)
		for range 4 {
			must(t, f.Sharing.ProcessMentions(ctx))
		}
	}
	if jobs, err := f.Store.Sharing().PendingMentions(ctx, sharing.MentionTurn{}); err != nil || len(jobs) != 0 {
		t.Fatalf("%d names left: %v", len(jobs), err)
	}
}

// Ten names nobody has are what a person can look up in an hour, by hand and
// in what they write together. The rest waits and is delivered.
func TestMentionsAPersonWritesCountAsLookingUp(t *testing.T) {
	f := setup(t)
	f.writes(t, f.ana, unknownNames(sharingdomain.NobodyPerHour)+"@bao")
	for range 3 {
		must(t, f.Sharing.ProcessMentions(ctx))
	}
	if got := f.state(t, f.bao); got != "" {
		t.Fatalf("looked up beyond the hour's limit: %q", got)
	}
	if reason, _ := reasonOf(f.sendByHand("@bao")); reason != kernel.ReasonNobodyTooOften {
		t.Fatalf("by hand after ten in a text: %q", reason)
	}
	f.Clock.Advance(time.Hour)
	must(t, f.Sharing.ProcessMentions(ctx))
	if got := f.state(t, f.bao); got != "invited" {
		t.Fatalf("not delivered an hour later: %q", got)
	}
}

func TestMentionsAfterTooManyByHandWait(t *testing.T) {
	f := setup(t)
	for i := range sharingdomain.NobodyPerHour {
		wantKind(t, f.sendByHand(fmt.Sprintf("@nobody%d", i)), kernel.KindNotFound, "a name nobody has")
	}
	f.writes(t, f.ana, "@bao")
	must(t, f.Sharing.ProcessMentions(ctx))
	if got := f.state(t, f.bao); got != "" {
		t.Fatalf("looked up beyond the hour's limit: %q", got)
	}
	f.Clock.Advance(time.Hour)
	must(t, f.Sharing.ProcessMentions(ctx))
	if got := f.state(t, f.bao); got != "invited" {
		t.Fatalf("not delivered an hour later: %q", got)
	}
}

// Names somebody has cost nothing, however many a person writes.
func TestMentionsOfPeopleCostNoLookups(t *testing.T) {
	f := setup(t)
	for i := range 2 * sharingdomain.NobodyPerHour {
		f.Person(t, fmt.Sprintf("real%d", i))
		f.writes(t, f.ana, fmt.Sprintf("@real%d", i))
	}
	must(t, f.Sharing.ProcessMentions(ctx))
	if n := len(f.listed(t)); n != 2*sharingdomain.NobodyPerHour {
		t.Fatalf("%d invitations", n)
	}
}

// A member who writes too many names waits alone: the owner's own words, also
// the same name written later, and lookups by hand go on.
func TestMentionsByAMemberWaitAlone(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", "edit")
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.writes(t, f.bao, unknownNames(199)+"@chi")
	must(t, f.Sharing.ProcessMentions(ctx))
	if qs := f.mentionQuestions(t); len(qs) != 0 {
		t.Fatalf("the member's words beyond the limit: %+v", qs)
	}
	dan, _ := f.Person(t, "dan")
	f.writes(t, f.ana, "@chi and @dan")
	qs := f.mentionQuestions(t)
	if len(qs) != 1 || qs[0].Person.ID != string(f.chi) || f.state(t, dan) != "invited" {
		t.Fatalf("the owner's own words wait for a member's: %+v, @dan %q", qs, f.state(t, dan))
	}
	wantKind(t, f.sendByHand("@nobody-at-all"), kernel.KindNotFound, "the owner's lookup by hand")
	left, err := f.Store.Sharing().PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(left) != 64 {
		t.Fatalf("%d of the member's names wait in the next batch, want a full one", len(left))
	}
}

// The agents of one owner look up a number of names nobody has in an hour,
// together. The rest waits for the next hour, and holds up neither what people
// write nor the owner's lookups by hand, nor the agents of another owner.
func TestMentionsByAgentsHaveTheirOwnLimit(t *testing.T) {
	f := setup(t)
	names := func(owner kernel.OwnerID, artifact, session string, n int, last string) {
		for i := range n + 1 {
			handle := fmt.Sprintf("%s-nobody%d", session, i)
			if i == n {
				handle = last
			}
			must(t, f.Store.Library().QueueMention(ctx, library.Mention{Owner: owner, ArtifactID: artifact, Place: "p",
				By: librarydomain.ByAgent(session, owner), Handle: handle, At: f.Clock.Now()}))
		}
	}
	passes := func() {
		for range 5 {
			must(t, f.Sharing.ProcessMentions(ctx))
		}
	}
	names(f.ana, f.artifact, "one", sharingdomain.AgentNobodyPerHour/2, "bao")
	names(f.ana, f.artifact, "two", sharingdomain.AgentNobodyPerHour/2, "chi")
	passes()
	if qs := f.mentionQuestions(t); len(qs) != 1 || qs[0].Person.ID != string(f.bao) {
		t.Fatalf("within the hour's limit only @bao is looked up: %+v", qs)
	}
	dan, _ := f.Person(t, "dan")
	f.writes(t, f.ana, "@dan")
	theirs := f.work(t, f.chi)
	names(f.chi, theirs, "three", 1, "bao")
	passes()
	if got := f.state(t, dan); got != "invited" {
		t.Errorf("the owner's own word waits for her agents: %q", got)
	}
	if ms, err := f.Store.Sharing().ListMentions(ctx, f.chi, theirs); err != nil || len(ms) != 1 {
		t.Errorf("another owner's agents wait: %+v %v", ms, err)
	}
	wantKind(t, f.sendByHand("@nobody-at-all"), kernel.KindNotFound, "the owner's lookup by hand")
	f.Clock.Advance(time.Hour)
	passes()
	if qs := f.mentionQuestions(t); len(qs) != 2 {
		t.Errorf("an hour later both are looked up: %+v", qs)
	}
}

// Names somebody has cost an agent nothing.
func TestMentionsOfPeopleCostAgentsNoLookups(t *testing.T) {
	f := setup(t)
	for range sharingdomain.AgentNobodyPerHour + 10 {
		must(t, f.Store.Library().QueueMention(ctx, library.Mention{Owner: f.ana, ArtifactID: f.artifact, Place: "p",
			By: librarydomain.ByAgent(f.agent.SessionID, f.ana), Handle: "bao", At: f.Clock.Now()}))
	}
	for range 5 {
		must(t, f.Sharing.ProcessMentions(ctx))
	}
	if left, err := f.Store.Sharing().PendingMentions(ctx, sharing.MentionTurn{}); err != nil || len(left) != 0 {
		t.Fatalf("%d names left: %v", len(left), err)
	}
}
