package sharing_test

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// ledger is a server whose database the test reads, and whose trace it can
// make refuse every line.
type ledger struct {
	*fixture
	db   *sql.DB
	done map[string]bool // the words written so far
}

func setupLedger(t *testing.T) *ledger {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	st, err := sqlite.Open(ctx, path)
	must(t, err)
	t.Cleanup(func() { st.Close() })
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	must(t, err)
	t.Cleanup(func() { db.Close() })
	return &ledger{fixture: setupOn(t, testkit.NewOn(t, st)), db: db, done: map[string]bool{}}
}

func (l *ledger) exec(t *testing.T, q string) {
	t.Helper()
	_, err := l.db.ExecContext(ctx, q)
	must(t, err)
}

// rows is what the query finds, a line for each row.
func (l *ledger) rows(t *testing.T, q string) []string {
	t.Helper()
	rows, err := l.db.QueryContext(ctx, q)
	must(t, err)
	defer rows.Close()
	cols, err := rows.Columns()
	must(t, err)
	var out []string
	for rows.Next() {
		vals, into := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			into[i] = &vals[i]
		}
		must(t, rows.Scan(into...))
		out = append(out, strings.Trim(fmt.Sprintf("%v", vals), "[]"))
	}
	must(t, rows.Err())
	return out
}

// everything is every row of every table but those named.
func (l *ledger) everything(t *testing.T, but ...string) string {
	t.Helper()
	var out strings.Builder
	for _, table := range l.rows(t, "SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name") {
		if !slices.Contains(but, table) {
			fmt.Fprintf(&out, "%s\n  %s\n", table, strings.Join(l.rows(t, `SELECT * FROM "`+table+`"`), "\n  "))
		}
	}
	return out.String()
}

// firstChange is the first line two dumps differ in.
func firstChange(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	table := ""
	for i := range min(len(x), len(y)) {
		if x[i] != y[i] {
			return fmt.Sprintf("in %s %.200q is now %.200q", table, x[i], y[i])
		}
		if !strings.HasPrefix(x[i], " ") {
			table = x[i]
		}
	}
	return "rows were added or removed at the end"
}

// step does act twice. First its line can't be written: act fails and the
// database is as it was. Then it can: the lines are want. beside are the tables
// act changes in a transaction of its own before that.
func (l *ledger) step(t *testing.T, want string, act func() error, beside ...string) {
	t.Helper()
	l.Clock.Advance(1000)
	before := l.everything(t, beside...)
	l.exec(t, "CREATE TRIGGER no_line BEFORE INSERT ON trace BEGIN SELECT RAISE(ABORT, 'no line today'); END")
	err := act()
	l.exec(t, "DROP TRIGGER no_line")
	if !says(err, "no line today") {
		t.Fatalf("%s, and its line can't be written: %v", want, err)
	}
	if after := l.everything(t, beside...); after != before {
		t.Fatalf("%s stays though its line can't be written: %s", want, firstChange(before, after))
	}
	seq := l.rows(t, "SELECT COALESCE(MAX(seq), 0) FROM trace")[0]
	must(t, act())
	got := l.rows(t, "SELECT actor_kind || ' ' || action FROM trace WHERE seq > "+seq+" ORDER BY seq")
	if strings.Join(got, ", ") != want {
		t.Fatalf("the trace got %q, want %q", got, want)
	}
	for _, line := range got {
		l.done[strings.Fields(line)[1]] = true
	}
}

// says reports whether err or a cause of it has the words.
func says(err error, words string) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if strings.Contains(err.Error(), words) {
			return true
		}
	}
	return false
}

// Nothing is done on an artifact without its line in the trace: when the line
// can't be written, what it records didn't happen either.
func TestNothingIsDoneWithoutItsLine(t *testing.T) {
	l := setupLedger(t)
	l.mentions(t)
	l.asksAndAnswers(t)
	l.ownersWork(t)
	l.agentsAccess(t)
	host := l.pagesAndCopies(t)
	l.copyByLink(t, host)
	l.memberOpens(t)
	l.peopleCome(t)
	l.links(t)
	l.peopleGo(t)
	l.adminsDo(t)
	l.step(t, "person deleted", func() error { return l.Library.Delete(ctx, l.ana, l.artifact) })
	l.step(t, "person restored", func() error { return l.Library.Restore(ctx, l.ana, l.artifact) })
	src, err := os.ReadFile("../../domain/librarydomain/trace.go")
	must(t, err)
	words := regexp.MustCompile(`\tTrace\w+ += "(\w+)"`).FindAllStringSubmatch(string(src), -1)
	if len(words) < 30 {
		t.Fatalf("found only %d words of the trace", len(words))
	}
	for _, w := range words {
		if !l.done[w[1]] {
			t.Errorf("no step here writes %q: add one", w[1])
		}
	}
}

func (l *ledger) mentions(t *testing.T) {
	t.Helper()
	f := *l.fixture
	f.artifact = f.publish(t, "")
	for _, name := range []string{"lan", "mai", "minh", "linh"} {
		f.Person(t, name)
	}
	f.mentionPost(t, "@lan @mai @minh")
	if len(f.mentionQuestions(t)) != 3 {
		t.Fatal("expected three open questions")
	}
	process := func() error { return f.Sharing.ProcessMentions(ctx) }
	f.mentionPost(t, "@linh")
	l.step(t, "agent mention_dropped", process)
	known, _ := f.Person(t, "anh")
	f.previously(t, known, false)
	f.mentionPost(t, "@anh")
	l.step(t, "agent mention_shared", process)
}

func (l *ledger) asksAndAnswers(t *testing.T) {
	t.Helper()
	var post, q, reply string
	l.step(t, "agent version", func() error {
		out, err := l.Library.Show(ctx, l.agent, library.ShowInput{Title: "Plan", Summary: "two", ThreadID: l.artifact, RetryID: "v2",
			Attachments: []library.AttachmentInput{{File: &l.file}}})
		post = out.PostID
		return err
	})
	ask := func(retry string, review bool) {
		l.step(t, "agent asked", func() error {
			out, err := l.Library.Ask(ctx, l.agent, library.AskInput{ThreadID: l.artifact, PostID: post, Text: "Ship it?", Review: review, RetryID: retry})
			q = out.QuestionID
			return err
		})
	}
	answer := func(want string, in library.AnswerInput) {
		l.step(t, want, func() error {
			out, err := l.Library.Answer(ctx, l.ana, q, in)
			reply = out.ReplyID
			return err
		})
	}
	ask("q1", false)
	answer("person answered", library.AnswerInput{Text: "yes"})
	l.step(t, "person took_back", func() error { return l.Library.TakeBack(ctx, l.ana, reply) })
	l.step(t, "person dismissed", func() error { return l.Library.Dismiss(ctx, l.ana, q) })
	ask("q2", false)
	l.step(t, "agent withdrew", func() error {
		_, err := l.Library.Withdraw(ctx, l.agent, library.WithdrawInput{IDs: []string{q}})
		return err
	})
	ask("q3", false)
	answer("person skipped", library.AnswerInput{Skip: true})
	ask("q4", true)
	answer("person asked_changes", library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges, Text: "shorter"})
	ask("q5", true)
	answer("person approved", library.AnswerInput{Verdict: librarydomain.VerdictApprove})
	l.step(t, "person commented", func() error {
		out, err := l.Library.AddReply(ctx, l.ana, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: "nice"})
		reply = out.ReplyID
		return err
	})
	in, err := l.Library.Responses(ctx, l.agent)
	must(t, err)
	must(t, l.Library.Ack(ctx, l.agent, in.Cursor))
	l.step(t, "agent replied", func() error { return l.Library.AgentReply(ctx, l.agent, reply, "thanks") })
	l.step(t, "agent ready", func() error {
		_, err := l.Library.Done(ctx, l.agent, l.artifact, "all done")
		return err
	})
	l.step(t, "agent archived", func() error { return l.Library.Archive(ctx, l.agent, l.artifact) })
	status := func(want, status string) {
		l.step(t, want, func() error {
			return l.Library.SetThreadStatus(ctx, l.ana, l.artifact, library.ThreadStatusInput{Status: status})
		})
	}
	status("person reopened", librarydomain.ThreadActive)
	status("person archived", librarydomain.ThreadArchived)
	status("person reopened", librarydomain.ThreadActive)
}

func (l *ledger) ownersWork(t *testing.T) {
	t.Helper()
	note := ""
	for _, body := range []string{"one", "two"} {
		d, err := l.Library.SaveDraft(ctx, l.ana, library.DraftInput{ArtifactID: note, Title: "Trip", Body: body})
		must(t, err)
		l.step(t, "person version", func() error {
			out, err := l.Library.PublishDraft(ctx, l.ana, library.PublishDraftInput{ID: d.ID})
			if err == nil {
				note = out.ArtifactID
			}
			return err
		})
	}
	l.step(t, "person put_back", func() error {
		_, err := l.Library.PutBack(ctx, l.ana, note, library.PutBackInput{Version: 1, BaseVersion: 2})
		return err
	})
	l.step(t, "person renamed", func() error { return l.Library.Rename(ctx, l.ana, note, "Journey") })
	l.step(t, "person unpublished", func() error { return l.Library.SetPublished(ctx, l.ana, note, false) })
	l.step(t, "person published", func() error { return l.Library.SetPublished(ctx, l.ana, note, true) })
}

func (l *ledger) agentsAccess(t *testing.T) {
	t.Helper()
	_, other := l.Session(t, l.Machine(t, "laptop"), "other")
	l.step(t, "person access_changed", func() error {
		return l.Permission.SetArtifactAccess(ctx, l.ana, l.artifact, permission.ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly})
	})
	var grant string
	give := func() {
		l.step(t, "person access_given", func() error {
			out, err := l.Permission.AddGrant(ctx, l.ana, permission.GrantInput{ArtifactID: l.artifact, Scope: permissiondomain.ScopeSession, SubjectID: other.SessionID})
			grant = out.GrantID
			return err
		})
	}
	give()
	l.step(t, "person access_removed", func() error { return l.Permission.RemoveGrant(ctx, l.ana, grant) })
	give()
	_, err := l.Library.Ask(ctx, other, library.AskInput{Text: "Still there?", RetryID: "q"})
	must(t, err)
	l.step(t, "person access_removed, person dismissed", func() error { return l.Access.RemoveMachine(ctx, l.ana, other.MachineID) })
}

// hostKeeps is what the host of a page keeps: it did its part, which this side
// can't take back, before the list and the trace here say so.
var hostKeeps = []string{"copies", "copy_heads", "shared_revision", "host_keys"}

func (l *ledger) pagesAndCopies(t *testing.T) (host string) {
	t.Helper()
	here, err := l.Sharing.PublishHere(ctx, l.ana)
	must(t, err)
	var page sharing.SentCopy
	publish := func(name string) {
		// The host has the page, and the list says so, before its answer is stored.
		l.step(t, "person page_made", func() error {
			var err error
			page, err = l.Sharing.Publish(ctx, l.ana, l.artifact, sharing.PublishInput{HostID: here.ID, Name: name, SendID: "send-" + name})
			return err
		}, append([]string{"sent_copies", "events", "sqlite_sequence"}, hostKeeps...)...)
	}
	publish("team")
	l.step(t, "person page_changed_renamed", func() error {
		name := "for the team"
		_, err := l.Sharing.SetPage(ctx, l.ana, page.ID, sharing.CopySetInput{Name: &name})
		return err
	})
	never, name := int64(0), "for the press"
	soon := kernel.Millis(l.Clock.Now().Add(24 * time.Hour))
	l.step(t, "person page_changed", func() error {
		_, err := l.Sharing.SetPage(ctx, l.ana, page.ID, sharing.CopySetInput{Name: &name, EndsAt: &soon})
		return err
	}, hostKeeps...)
	_, err = l.Sharing.SetPage(ctx, l.ana, page.ID, sharing.CopySetInput{EndsAt: &never})
	must(t, err)
	// The host told them before its line here, and tells nobody twice.
	l.step(t, "person page_told", func() error {
		_, err := l.Sharing.TellPage(ctx, l.ana, page.ID, sharing.PageTellInput{To: "@bao"})
		l.Sharing.FinishMail()
		return err
	}, append([]string{"shared_pages", "events", "sqlite_sequence", "share_invites"}, hostKeeps...)...)
	l.step(t, "person sync_on", func() error {
		_, err := l.Sharing.SetSync(ctx, l.ana, page.ID, true)
		return err
	})
	l.publish(t, l.artifact)
	l.step(t, "person page_updated", func() error {
		_, err := l.Sharing.UpdateCopy(ctx, l.ana, page.ID)
		return err
	}, hostKeeps...)
	l.step(t, "person sync_off", func() error {
		_, err := l.Sharing.SetSync(ctx, l.ana, page.ID, false)
		return err
	})
	l.step(t, "person page_removed", func() error {
		return l.Sharing.RemovePublic(ctx, l.ana, slugOf(page.Link))
	})
	publish("press")
	l.step(t, "person page_removed", func() error { return l.Sharing.RemoveCopy(ctx, l.ana, page.ID) }, hostKeeps...)
	var sent sharing.SentCopy
	l.step(t, "person copy_sent", func() error {
		var err error
		sent, err = l.Sharing.Send(ctx, l.ana, l.artifact, sharing.SendInput{To: "@bao"})
		return err
	})
	l.publish(t, l.artifact)
	l.step(t, "person copy_updated", func() error {
		_, err := l.Sharing.UpdateCopy(ctx, l.ana, sent.ID)
		return err
	})
	l.step(t, "person copy_removed", func() error { return l.Sharing.RemoveCopy(ctx, l.ana, sent.ID) })
	return here.ID
}

func (l *ledger) copyByLink(t *testing.T, host string) {
	t.Helper()
	var c sharing.SentCopy
	l.step(t, "person copy_sent", func() error {
		var err error
		c, err = l.Sharing.CopyLink(ctx, l.ana, l.artifact, sharing.CopyLinkInput{HostID: host, SendID: "send-link"})
		return err
	}, append([]string{"sent_copies", "events", "sqlite_sequence"}, hostKeeps...)...)
	soon := kernel.Millis(l.Clock.Now().Add(24 * time.Hour))
	l.step(t, "person copy_changed", func() error {
		name := "for the class"
		_, err := l.Sharing.SetPage(ctx, l.ana, c.ID, sharing.CopySetInput{Name: &name, EndsAt: &soon})
		return err
	}, hostKeeps...)
	_, err := l.Sharing.AcceptCopyLink(ctx, l.bao, slugOf(c.Link), "")
	must(t, err)
	// The host takes the reader out, and tells them, before the line here.
	l.step(t, "person copy_reader_removed", func() error { return l.Sharing.TakeOutReader(ctx, l.ana, c.ID, string(l.bao)) },
		append([]string{"copy_recipients", "events", "sqlite_sequence"}, hostKeeps...)...)
}

func (l *ledger) memberOpens(t *testing.T) {
	t.Helper()
	d, err := l.Library.SaveDraft(ctx, l.bao, library.DraftInput{Title: "Trip", Body: "one"})
	must(t, err)
	v, err := l.Library.PublishDraft(ctx, l.bao, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	must(t, l.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: l.bao, ArtifactID: v.ArtifactID, Person: l.ana, Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start, AcceptedAt: testkit.Start}))
	_, err = l.Permission.SetLevel(ctx, l.ana, permissiondomain.LevelEverything)
	must(t, err)
	a := l.agent
	a.Originals = true
	l.step(t, "agent opened", func() error {
		_, err := l.Library.ReadArtifact(ctx, a, v.ArtifactID, "")
		return err
	})
	x, err := l.Library.Resolve(ctx, library.Caller{Account: l.ana}, v.ArtifactID, librarydomain.RoleView)
	must(t, err)
	must(t, l.Sharing.Leave(ctx, x))
}

func (l *ledger) peopleCome(t *testing.T) {
	t.Helper()
	l.step(t, "person person_invited", func() error {
		_, err := l.give(l.artifact, "@bao", librarydomain.RoleEdit)
		return err
	})
	l.step(t, "person person_joined", func() error {
		_, err := l.Sharing.Decide(ctx, l.bao, l.artifact, sharingdomain.ShareAcceptOnce)
		return err
	})
	x, err := l.Library.Resolve(ctx, library.Caller{Account: l.bao}, l.artifact, librarydomain.RoleView)
	must(t, err)
	l.step(t, "person person_left", func() error { return l.Sharing.Leave(ctx, x) })
	l.Sharing.FinishMail() // The next email, not Bao's, must be the last one.
	l.step(t, "person person_invited", func() error {
		_, err := l.give(l.artifact, "new@acme.dev", librarydomain.RoleView)
		return err
	})
	token := tokenIn(t, l.lastMail(t))
	dan, _ := l.Member(t, "new@acme.dev", account.RoleMember)
	_, err = l.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	l.step(t, "person person_joined", func() error {
		_, err := l.Sharing.Decide(ctx, dan, l.artifact, sharingdomain.ShareAcceptAlways)
		return err
	})
}

func (l *ledger) peopleGo(t *testing.T) {
	t.Helper()
	for _, who := range []kernel.OwnerID{l.bao, l.chi} {
		must(t, l.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: l.ana, ArtifactID: l.artifact, Person: who,
			Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start}))
	}
	l.step(t, "person person_removed", func() error { return l.Sharing.Block(ctx, l.ana, string(l.chi), true) })
	l.step(t, "person person_left", func() error { return l.Sharing.Block(ctx, l.bao, string(l.ana), true) })
}
