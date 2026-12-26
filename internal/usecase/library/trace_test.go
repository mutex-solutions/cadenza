package library_test

import (
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

func (f *fixture) traced(t *testing.T, id string) []library.TraceLine {
	t.Helper()
	lines, err := f.Store.Sharing().ListTrace(ctx, f.owner, id, math.MaxInt64, 100)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(lines)
	return lines
}

// did is each line as "who action subject version question".
func did(lines []library.TraceLine) []string {
	var out []string
	for _, l := range lines {
		s := l.By.Kind + " " + l.Action + " " + l.SubjectKind
		if l.Version > 0 {
			s += " v" + strconv.Itoa(l.Version)
		}
		out = append(out, strings.TrimSpace(s))
	}
	return out
}

func wantDid(t *testing.T, lines []library.TraceLine, want ...string) {
	t.Helper()
	if got := did(lines); !slices.Equal(got, want) {
		t.Errorf("the trace:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Everything done on an agent's page writes one line, with who and on what.
func TestTheTraceOfAPage(t *testing.T) {
	f := setup(t)
	no := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := f.post(t, "Plan")
	posts, err := f.Store.Library().ListPosts(ctx, f.owner, id)
	no(err)
	ask := func(text string) string {
		out, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: id, Text: text, RetryID: text})
		no(err)
		return out.QuestionID
	}
	first := ask("one")
	ans, err := f.Library.Answer(ctx, f.owner, first, library.AnswerInput{Text: "a secret word"})
	no(err)
	no(f.Library.TakeBack(ctx, f.owner, ans.ReplyID))
	no(f.Library.Dismiss(ctx, f.owner, first))
	_, err = f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: []string{ask("two")}})
	no(err)
	note, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: posts[0].ID, Kind: librarydomain.ReplyNote, Text: "a secret word"})
	no(err)
	_, err = f.Library.Responses(ctx, f.a)
	no(err)
	no(f.Library.AgentReply(ctx, f.a, note.ReplyID, "a secret word"))
	_, err = f.Library.Done(ctx, f.a, id, "a secret word")
	no(err)
	no(f.Library.SetThreadStatus(ctx, f.owner, id, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}))
	no(f.Library.SetThreadStatus(ctx, f.owner, id, library.ThreadStatusInput{Status: librarydomain.ThreadActive}))
	no(f.Library.Delete(ctx, f.owner, id))
	no(f.Library.Restore(ctx, f.owner, id))
	lines := f.traced(t, id)
	wantDid(t, lines, "agent version post v1", "agent asked question", "person answered reply", "person took_back reply",
		"person dismissed question", "agent asked question", "agent withdrew question", "person commented reply v1", "agent replied reply",
		"agent ready", "person archived", "person reopened", "person deleted", "person restored")
	for _, l := range lines {
		who := string(f.owner)
		if l.By.Kind == librarydomain.ActorAgent {
			who = f.a.SessionID
			if l.By.ForPerson != f.owner || l.Agent != "claude-code" {
				t.Errorf("an agent without its person or name: %+v", l)
			}
		}
		if l.By.ID != who || l.At.IsZero() {
			t.Errorf("who or when: %+v", l)
		}
		v := reflect.ValueOf(l)
		for i := range v.NumField() {
			if strings.Contains(v.Field(i).String(), "secret") {
				t.Errorf("the trace holds a text: %+v", l)
			}
		}
	}
	// What was refused, or changed nothing, leaves no line.
	if err := f.Library.Dismiss(ctx, f.owner, first); err == nil {
		t.Fatal("dismissing it twice")
	}
	if got := f.traced(t, id); len(got) != len(lines) {
		t.Errorf("a refused call wrote %v", did(got[len(lines):]))
	}
}

// The owner's own versions, putting one back, and the trace's end with the artifact.
func TestTheTraceOfANote(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Trip", "one").ArtifactID
	f.publishOn(t, id, "Trip", "two")
	if _, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 1, BaseVersion: 2}); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{f.Library.Rename(ctx, f.owner, id, "Journey"), f.Library.SetPublished(ctx, f.owner, id, false),
		f.Library.SetPublished(ctx, f.owner, id, true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	wantDid(t, f.traced(t, id), "person version post v1", "person version post v2", "person put_back post v3",
		"person renamed", "person unpublished", "person published")
	if err := f.Library.Delete(ctx, f.owner, id); err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(library.DeleteGrace + time.Minute)
	if f.sweep(t).Purged != 1 {
		t.Fatal("not purged")
	}
	if left := f.traced(t, id); len(left) != 0 {
		t.Errorf("the purge leaves %v", did(left))
	}
}

// A line needs an action the trace knows, an artifact and somebody.
func TestTheTraceRefusesWhatItDoesNotKnow(t *testing.T) {
	f := setup(t)
	good := library.TraceLine{Owner: f.owner, ArtifactID: "t_1", By: library.ByPerson(f.owner), Action: librarydomain.TraceRenamed, At: f.Clock.Now()}
	for name, spoil := range map[string]func(*library.TraceLine){
		"an unknown action": func(l *library.TraceLine) { l.Action = "Chi wrote: hello" },
		"no artifact":       func(l *library.TraceLine) { l.ArtifactID = "" },
		"no owner":          func(l *library.TraceLine) { l.Owner = "" },
		"nobody":            func(l *library.TraceLine) { l.By = library.TraceActor{} },
	} {
		l := good
		spoil(&l)
		if err := library.WriteTrace(ctx, f.Store.Sharing(), l); err == nil {
			t.Errorf("%s is written", name)
		}
	}
	if err := library.WriteTrace(ctx, f.Store.Sharing(), good); err != nil {
		t.Error(err)
	}
}

// Resolve never opens the owner's own work to their agent.
func TestResolveRefusesOwnersAgent(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.owner}, id, librarydomain.RoleView)
	if err != nil || !x.Owned() || x.Owner() != f.owner || x.Caller() != f.owner || x.ArtifactID() != id {
		t.Fatalf("the owner: %+v %v", x, err)
	}
	for name, c := range map[string]library.Caller{"their agent": {Account: f.owner, SessionID: f.a.SessionID}, "nobody": {}, "somebody else": {Account: "o_9"}} {
		if _, err := f.Library.Resolve(ctx, c, id, librarydomain.RoleView); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, id := range []string{"", kernel.NewID("t"), strings.Repeat("t", kernel.MaxIDBytes+1)} {
		if _, err := f.Library.Resolve(ctx, library.Caller{Account: f.owner}, id, librarydomain.RoleView); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%.20q: %v", id, err)
		}
	}
}

// Who of the owner's agents may read or edit is changed by the owner, and each
// change is in the trace of the artifact it is about.
func TestWhatAgentsMayDoIsInTheTrace(t *testing.T) {
	f := setup(t)
	no := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := f.post(t, "Plan")
	no(f.Permission.SetArtifactAccess(ctx, f.owner, id, permission.ArtifactAccessInput{Rule: "agents", Hidden: true}))
	g, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: id, Scope: "session", SubjectID: f.a.SessionID})
	no(err)
	no(f.Permission.SetGrantEdit(ctx, f.owner, g.GrantID, permission.GrantEditInput{CanEdit: true}))
	no(f.Permission.RemoveGrant(ctx, f.owner, g.GrantID))
	wantDid(t, f.traced(t, id), "agent version post v1", "person access_changed", "person access_given grant", "person access_changed grant",
		"person access_removed grant")
}
