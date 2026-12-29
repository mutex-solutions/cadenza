package sharing_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestOwnerMentionInvitesOnce(t *testing.T) {
	f := setup(t)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	_, err = f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: strings.Repeat("@bao ", 10)})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, f.artifact)
	must(t, err)
	if len(rows) != 1 || rows[0].Person != f.bao || rows[0].State != "invited" || rows[0].Role != "view" {
		t.Fatalf("want one view invitation, got %+v", rows)
	}
}

// Every name somebody may have invites them, also one of digits only. A number
// that is nobody's name invites nobody.
func TestANameOfDigitsInvites(t *testing.T) {
	f := setup(t)
	name := "007"
	_, err := f.Sharing.SetPeople(ctx, f.bao, sharing.PeopleInput{Handle: &name})
	must(t, err)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	_, err = f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: "3 @100 each, or @10:30? Ask @007."})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, f.artifact)
	must(t, err)
	if len(rows) != 1 || rows[0].Person != f.bao || rows[0].State != "invited" {
		t.Fatalf("want one invitation, got %+v", rows)
	}
}

func (f *fixture) mentionPost(t *testing.T, text string) library.ShowOutput {
	t.Helper()
	out, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", ThreadID: f.artifact, Summary: text, RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	return out
}

func (f *fixture) mentionQuestions(t *testing.T) []sharing.MentionQuestion {
	t.Helper()
	must(t, f.Sharing.ProcessMentions(ctx))
	got, err := f.Sharing.MentionQuestions(ctx, library.Caller{Account: f.ana}, f.artifact)
	must(t, err)
	return got
}

func (f *fixture) previously(t *testing.T, person kernel.OwnerID, reverse bool) {
	t.Helper()
	from, to := f.ana, person
	if reverse {
		from, to = to, from
	}
	must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: from, Person: to, ArtifactID: kernel.NewID("t"), State: "in", Role: "view",
		CameBy: "handle", CreatedAt: f.Clock.Now(), AcceptedAt: f.Clock.Now()}))
}

func TestMentionByAuthor(t *testing.T) {
	for _, tc := range []struct{ author, relationship, level, want string }{
		{"owner", "new", "edit", "view"},
		{"member", "known", "edit", "asked"},
		{"agent", "known", "", "view"},
		{"agent", "known", "edit", "edit"},
		{"agent", "known", "off", "asked"},
		{"agent", "reverse", "edit", "asked"},
		{"agent", "new", "off", "asked"},
		{"agent", "new", "edit", "asked"},
	} {
		t.Run(tc.author+"/"+tc.relationship+"/"+tc.level, func(t *testing.T) {
			f := setup(t)
			if tc.level != "" {
				must(t, f.Sharing.SetMentionLevel(ctx, f.ana, tc.level))
			}
			if tc.relationship != "new" {
				f.previously(t, f.chi, tc.relationship == "reverse")
			}
			if tc.author == "agent" {
				f.mentionPost(t, "Please check @chi")
			} else {
				who := f.ana
				if tc.author == "member" {
					f.gives(t, "@bao", "edit")
					f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
					who = f.bao
				}
				x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, "edit")
				must(t, err)
				posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
				must(t, err)
				_, err = f.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: "Please check @chi"})
				must(t, err)
			}
			qs := f.mentionQuestions(t)
			row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.chi)
			if tc.want == "view" || tc.want == "edit" {
				must(t, err)
				if row.Role != tc.want || row.State != "invited" || len(qs) != 0 {
					t.Fatalf("got %+v, questions %+v", row, qs)
				}
			} else {
				if !kernel.Is(err, kernel.KindNotFound) {
					t.Fatalf("shared without asking: %+v %v", row, err)
				}
				if (tc.want == "asked") != (len(qs) == 1) {
					t.Fatalf("questions: %+v", qs)
				}
			}
		})
	}
}

// The clock does not move and the resolver is not running. A save has to
// finish first, with identical output and work left for either kind of name.
func TestMentionSaveNeverWaitsForNameResolution(t *testing.T) {
	f := setup(t)
	var answers []library.ShowOutput
	for _, word := range []string{"@bao", "@mia"} {
		out := f.mentionPost(t, word)
		out.PostID = ""
		out.Version = 0
		answers = append(answers, out)
	}
	if !reflect.DeepEqual(answers[0], answers[1]) {
		t.Fatalf("different answers: %+v", answers)
	}
	jobs, err := f.Store.Sharing().PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	if len(jobs) != 2 || jobs[0].Handle != "bao" || jobs[1].Handle != "mia" || jobs[0].NameSeq != jobs[1].NameSeq || !jobs[0].At.Equal(jobs[1].At) {
		t.Fatalf("different work: %+v", jobs)
	}
	c := library.Caller{Account: f.ana}
	before, err := f.Sharing.MentionQuestions(ctx, c, f.artifact)
	must(t, err)
	if len(before) > 0 || len(f.listed(t)) > 0 {
		t.Fatal("resolved a name on the save path")
	}
	// A handle claimed after the save must not receive a share, even in the same millisecond.
	f.Person(t, "mia")
	qs := f.mentionQuestions(t)
	if len(qs) != 1 || qs[0].Person.ID != string(f.bao) || qs[0].By.ID != f.agent.SessionID || qs[0].Excerpt != "@bao" {
		t.Fatalf("questions: %+v", qs)
	}
}

func TestMentionDecisionIsForOnePersonOnly(t *testing.T) {
	f := setup(t)
	c := library.Caller{Account: f.ana}
	f.mentionPost(t, "Review @bao @chi @missing")
	qs := f.mentionQuestions(t)
	if len(qs) != 2 || len(f.listed(t)) != 0 {
		t.Fatalf("questions: %+v", qs)
	}
	for _, other := range []library.Caller{{Account: f.chi}, {Account: f.ana, SessionID: f.agent.SessionID}} {
		if _, err := f.Sharing.MentionQuestions(ctx, other, f.artifact); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatal(err)
		}
		if err := f.Sharing.DecideMention(ctx, other, f.artifact, string(f.chi), true); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatal(err)
		}
	}
	if err := f.Sharing.DecideMention(ctx, c, f.artifact, "unasked", true); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
	must(t, f.Sharing.DecideMention(ctx, c, f.artifact, string(f.bao), true))
	must(t, f.Sharing.DecideMention(ctx, c, f.artifact, string(f.chi), false))
	if err := f.Sharing.DecideMention(ctx, c, f.artifact, string(f.chi), true); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
	f.mentionPost(t, "taken out")
	f.mentionPost(t, "again @bao @chi")
	if qs := f.mentionQuestions(t); len(qs) != 0 {
		t.Fatalf("asked again: %+v", qs)
	}
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, f.artifact)
	must(t, err)
	if len(rows) != 1 || rows[0].Person != f.bao || rows[0].Role != "view" || rows[0].State != "invited" {
		t.Fatalf("got %+v", rows)
	}
}

func TestMentionLimits(t *testing.T) {
	f := setup(t)
	var names []string
	for i := range 10 {
		name := fmt.Sprintf("person%d", i)
		id, _ := f.Person(t, name)
		if i < 6 {
			f.previously(t, id, false)
		}
		names = append(names, "@"+name)
	}
	post := f.mentionPost(t, strings.Join(names, " "))
	receipts := f.Sharing.PostMentions(ctx, f.agent, post)
	if len(receipts) != len(names) || receipts[4].State != "invited" || receipts[5].State != "pending" || receipts[6].State != "needs_owner" {
		t.Errorf("unbounded immediate delivery: %+v", receipts)
	}
	if got := len(f.mentionQuestions(t)); got != 3 {
		t.Fatalf("%d questions", got)
	}
	if got := len(f.listed(t)); got != 5 {
		t.Fatalf("%d invitations", got)
	}
	f.Clock.Advance(24 * time.Hour)
	f.mentionPost(t, "no name")
	f.mentionPost(t, names[5])
	must(t, f.Sharing.ProcessMentions(ctx))
	if got := len(f.listed(t)); got != 6 {
		t.Fatalf("%d invitations after a day", got)
	}
}

func TestMentionDoesNotUndoBlockOrRemoval(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", "view")
	_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
	must(t, err)
	must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), true))
	f.previously(t, f.bao, false)
	f.previously(t, f.chi, false)
	f.mentionPost(t, "Meet @bao and @chi")
	if len(f.mentionQuestions(t)) != 0 {
		t.Fatal("asked about a blocked or removed share")
	}
	// The owner reads of who blocked them what they read of who said no, and
	// that person sees nothing of it.
	if got := f.listed(t); len(got) != 1 || !strings.HasPrefix(got[0], "@chi") {
		t.Errorf("listed %v", got)
	}
	row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.chi)
	must(t, err)
	if row.State != "declined" {
		t.Fatalf("reopened a blocked share: %+v", row)
	}
}

func TestMentionInAnswerAndAgentReply(t *testing.T) {
	f := setup(t)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	id := posts[0].ID
	q, err := f.Library.Ask(ctx, f.agent, library.AskInput{PostID: id, Text: "Who?", RetryID: "who"})
	must(t, err)
	_, err = f.Library.Answer(ctx, f.ana, q.QuestionID, library.AnswerInput{Text: "@chi"})
	must(t, err)
	note, err := f.Library.AddReply(ctx, f.ana, library.ReplyInput{PostID: id, Kind: "note", Text: "anybody else?"})
	must(t, err)
	must(t, f.Library.AgentReply(ctx, f.agent, note.ReplyID, "@bao"))
	qs := f.mentionQuestions(t)
	if len(qs) != 1 || qs[0].Person.ID != string(f.bao) || len(f.originals(t, f.chi)) != 1 {
		t.Fatalf("questions: %+v, shares: %+v", qs, f.listed(t))
	}
}

func TestImportedTextCannotMentionForItsReader(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Import(ctx, f.ana, library.Imported{Title: "Other people's words", Body: "@bao"})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, out.ArtifactID)
	must(t, err)
	if len(rows) != 0 {
		t.Fatalf("import shared with %d people", len(rows))
	}
}

func TestCorrectedAnswerMentionsOnlyNewNames(t *testing.T) {
	f := setup(t)
	posts, err := f.Store.Library().ListPosts(ctx, f.ana, f.artifact)
	must(t, err)
	ask, err := f.Library.Ask(ctx, f.agent, library.AskInput{Text: "Who?", PostID: posts[0].ID, RetryID: "who"})
	must(t, err)
	first, err := f.Library.Answer(ctx, f.ana, ask.QuestionID, library.AnswerInput{Text: "Try @mia"})
	must(t, err)
	must(t, f.Library.AckReplies(ctx, f.agent, 0, []string{first.ReplyID}))
	must(t, f.Sharing.ProcessMentions(ctx))
	f.Person(t, "mia")
	_, err = f.Library.Answer(ctx, f.ana, ask.QuestionID, library.AnswerInput{Text: "Try @mia or @bao", Again: true})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, f.artifact)
	must(t, err)
	if len(rows) != 1 || rows[0].Person != f.bao {
		t.Fatalf("corrected answer shared with %d people", len(rows))
	}
}

func TestNewMentionMayBeShorterThanThePreviousName(t *testing.T) {
	f := setup(t)
	f.mentionPost(t, "Check @baolan")
	f.mentionPost(t, "Check @bao")
	if qs := f.mentionQuestions(t); len(qs) != 1 || qs[0].Person.ID != string(f.bao) {
		t.Fatalf("got %+v", qs)
	}
}

func TestKeptVersionAndPutBackNeverReapplyAMention(t *testing.T) {
	f := setup(t)
	rev := int64(0)
	var draft string
	for i, body := range []string{"@mia @bao", "fixed @mia @bao", "gone"} {
		if i == 1 {
			f.Person(t, "mia")
		}
		d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{ID: draft, Title: "Note", Body: body, Live: true, Revision: &rev})
		must(t, err)
		draft, rev = d.ID, d.Revision
		f.Clock.Advance(time.Hour)
		_, err = f.Library.KeepResting(ctx)
		must(t, err)
		must(t, f.Sharing.ProcessMentions(ctx))
	}
	d, err := f.Library.Draft(ctx, f.ana, draft)
	must(t, err)
	_, err = f.Library.PutBack(ctx, f.ana, d.ArtifactID, library.PutBackInput{Version: 1, BaseVersion: 3})
	must(t, err)
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, d.ArtifactID)
	must(t, err)
	if len(rows) != 1 || rows[0].Person != f.bao {
		t.Fatalf("restored version shared with %d people", len(rows))
	}
}

func TestMentionDoesNotInheritLaterPermission(t *testing.T) {
	f := setup(t)
	f.previously(t, f.bao, false)
	f.mentionPost(t, "Check @bao and @chi")
	f.Clock.Advance(time.Minute)
	must(t, f.Sharing.SetMentionLevel(ctx, f.ana, "edit"))
	f.previously(t, f.chi, false)
	qs := f.mentionQuestions(t)
	if len(qs) != 1 || qs[0].Person.ID != string(f.chi) {
		t.Errorf("expected a question for Chi, got %+v", qs)
	}
	row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
	must(t, err)
	if row.Role != "view" {
		t.Errorf("permission widened to %s after save", row.Role)
	}
}

func TestMentionQuestionMakesRoomWhenTheOwnerGivesDirectly(t *testing.T) {
	f := setup(t)
	f.Person(t, "mia")
	lan, _ := f.Person(t, "lan")
	f.mentionPost(t, "@bao @chi @mia")
	if len(f.mentionQuestions(t)) != 3 {
		t.Fatal("expected three questions")
	}
	f.gives(t, "@bao", "view")
	f.mentionPost(t, "@lan")
	qs := f.mentionQuestions(t)
	if len(qs) != 3 {
		t.Fatalf("got %d after a direct invitation, want 3", len(qs))
	}
	for _, q := range qs {
		if q.Person.ID == string(lan) {
			return
		}
	}
	t.Fatal("no question for Lan")
}

func TestMentionKnowsAnAcceptedCopyButNotAnInvitation(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	f.send(t, "@chi")
	_, err := f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	post := f.mentionPost(t, "@bao and @chi")
	got := f.Sharing.PostMentions(ctx, f.agent, post)
	if len(got) != 2 || got[0].State != "invited" || got[1].State != "needs_owner" {
		t.Errorf("copy receipts: %+v", got)
	}
	qs := f.mentionQuestions(t)
	if len(qs) != 1 || qs[0].Person.ID != string(f.chi) {
		t.Fatalf("questions: %+v", qs)
	}
	row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
	must(t, err)
	if row.Role != "view" || row.State != "invited" {
		t.Fatalf("given %+v", row)
	}
}

func TestConcurrentMentionDecisionsSendOnlyOnce(t *testing.T) {
	f := setup(t)
	f.mentionPost(t, "@bao")
	if len(f.mentionQuestions(t)) != 1 {
		t.Fatal("missing question")
	}
	before := f.mails()
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- f.Sharing.DecideMention(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), true)
		}()
	}
	close(start)
	var allowed int
	for range 2 {
		err := <-results
		if err == nil {
			allowed++
		} else if !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("decision: %v", err)
		}
	}
	if sent := f.mails() - before; allowed != 1 || sent != 1 {
		t.Fatalf("allowed %d, sent %d", allowed, sent)
	}
}
