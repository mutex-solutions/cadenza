package library

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

var t0 = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)

func actor(session string) Actor {
	return Actor{Owner: "o_1", SessionID: session, MachineID: "m_1", MachineName: "vm-03", Agent: "claude-code"}
}

func TestThreadLifecycle(t *testing.T) {
	th := NewThread(actor("s_1"), "Checkout redesign", t0)
	if th.Status != librarydomain.ThreadActive || th.NextSeq != 1 || !kernel.HasPrefix(th.ID, "t") {
		t.Fatalf("bad new thread %+v", th)
	}
	seq, err := th.AddPost(t0)
	if err != nil || seq != 1 || th.NextSeq != 2 {
		t.Fatalf("AddPost = %d, %v", seq, err)
	}
	if err := th.ApplyVerdict(librarydomain.VerdictRequestChanges, t0); err != nil || th.Status != librarydomain.ThreadChangesRequested {
		t.Fatalf("request changes: %v %s", err, th.Status)
	}
	if seq, _ := th.AddPost(t0.Add(time.Minute)); seq != 2 || th.Status != librarydomain.ThreadActive {
		t.Fatalf("a new post must answer the change request: seq %d status %s", seq, th.Status)
	}
	if !th.UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Fatal("UpdatedAt not moved")
	}
	if err := th.MarkReady(t0); err != nil || th.Status != librarydomain.ThreadReady {
		t.Fatal("MarkReady failed")
	}
	if err := th.ApplyVerdict(librarydomain.VerdictApprove, t0); err != nil || th.Status != librarydomain.ThreadApproved {
		t.Fatal("approve failed")
	}
	if err := th.ApplyVerdict("maybe", t0); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("unknown verdict accepted")
	}
	if err := th.SetStatus(librarydomain.ThreadArchived, t0); err != nil || th.Open() {
		t.Fatal("archive failed")
	}
	if _, err := th.AddPost(t0); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "starts a new artifact") {
		t.Fatalf("posting to an archived thread: %v", err)
	}
	if err := th.MarkReady(t0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("ready on archived thread")
	}
	if err := th.ApplyVerdict(librarydomain.VerdictApprove, t0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("verdict on archived thread")
	}
	if err := th.SetStatus(librarydomain.ThreadReady, t0); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("owner may not set ready")
	}
	if err := th.SetStatus(librarydomain.ThreadActive, t0); err != nil || !th.Open() {
		t.Fatal("reopen failed")
	}
}

func TestThreadUnread(t *testing.T) {
	th := NewThread(actor("s_1"), "x", t0)
	if !th.Unread() {
		t.Fatal("a new thread is unread")
	}
	th.MarkRead(t0)
	if th.Unread() {
		t.Fatal("read thread")
	}
	if _, err := th.AddPost(t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !th.Unread() {
		t.Fatal("a new post makes it unread")
	}
	if err := th.ApplyVerdict(librarydomain.VerdictApprove, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if th.Unread() {
		t.Fatal("the owner's own verdict is not news")
	}
	if err := th.SetStatus(librarydomain.ThreadArchived, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if th.Unread() {
		t.Fatal("the owner's own status change is not news")
	}
}

// Reading never implies writing: only the holding session continues a
// thread, or the same agent on the same machine once the holder is revoked
// or idle for AdoptAfterIdle (the /clear case).
func TestContinuableBy(t *testing.T) {
	th := NewThread(actor("s_1"), "x", t0)
	now := t0.Add(time.Hour)
	live := Holder{Found: true, Agent: "claude-code", LastUsed: now.Add(-time.Minute)}
	idle := Holder{Found: true, Agent: "claude-code", LastUsed: now.Add(-AdoptAfterIdle)}
	revoked := Holder{Found: true, Agent: "claude-code", Revoked: true, LastUsed: now}
	other := actor("s_2")
	codex := other
	codex.Agent = "codex"
	elsewhere := other
	elsewhere.MachineID = "m_2"
	stranger := other
	stranger.Owner = "o_2"
	canvas := *th
	canvas.Author = permissiondomain.AuthorOwner
	cases := []struct {
		name string
		th   *Thread
		a    Actor
		h    Holder
		want bool
	}{
		{"the holder", th, actor("s_1"), live, true},
		{"another session while the holder is live", th, other, live, false},
		{"the same agent after /clear (holder idle)", th, other, idle, true},
		{"the same agent once the holder is revoked", th, other, revoked, true},
		{"another agent kind, holder idle", th, codex, idle, false},
		{"another machine, holder idle", th, elsewhere, idle, false},
		{"another owner", th, stranger, idle, false},
		{"an unknown holder", th, other, Holder{}, false},
		{"the owner's canvas", &canvas, actor("s_1"), live, false},
	}
	for _, c := range cases {
		if got := c.th.ContinuableBy(c.a, c.h, now); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestThreadSummaryClearedOnActivity(t *testing.T) {
	th := NewThread(actor("s_1"), "x", t0)
	th.Summary = "finished"
	if err := th.MarkReady(t0); err != nil {
		t.Fatal(err)
	}
	if err := th.ApplyVerdict(librarydomain.VerdictApprove, t0); err != nil || th.Summary != "finished" {
		t.Fatalf("approving keeps the finished summary: %v %q", err, th.Summary)
	}
	th.Summary = "finished"
	if !th.UndoVerdict(t0) || th.Summary != "" || th.Status != librarydomain.ThreadActive {
		t.Fatalf("undoing a verdict clears the summary: %+v", th)
	}
	for name, clear := range map[string]func(){
		"post": func() { _, _ = th.AddPost(t0) },
		"ask":  func() { th.Touch(t0) },
		"status": func() {
			th.Status = librarydomain.ThreadReady
			_ = th.SetStatus(librarydomain.ThreadActive, t0)
		},
		"request changes": func() { _ = th.ApplyVerdict(librarydomain.VerdictRequestChanges, t0) },
	} {
		th.Summary = "finished"
		clear()
		if th.Summary != "" {
			t.Errorf("%s left summary %q", name, th.Summary)
		}
	}
}

func TestThreadAdoption(t *testing.T) {
	th := NewThread(actor("s_1"), "x", t0)
	other := actor("s_2")
	if th.Adopt(actor("s_1")) {
		t.Fatal("adopting your own thread is a no-op")
	}
	if !th.Adopt(other) || th.SessionID != "s_2" {
		t.Fatal("adopt failed")
	}
}

func TestQuestionLifecycle(t *testing.T) {
	newQ := func() *Question {
		return &Question{ID: "q_1", Status: librarydomain.QuestionOpen, Choices: []string{"yes", "no"}}
	}
	q := newQ()
	if err := q.Answer("maybe", "", t0); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("answer outside choices accepted")
	}
	if err := q.Answer("", "", t0); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("empty answer accepted")
	}
	if err := q.Answer("yes", "and keep it", t0); err != nil || q.Status != librarydomain.QuestionAnswered || q.ClosedAt == nil {
		t.Fatalf("answer failed: %v", err)
	}
	if err := q.Dismiss(t0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("dismissing an answered question")
	}
	q = newQ()
	if err := q.Answer("", "free text works", t0); err != nil {
		t.Fatal(err)
	}
	q = newQ()
	if err := q.Dismiss(t0); err != nil || q.Status != librarydomain.QuestionDismissed {
		t.Fatal("dismiss failed")
	}
	q = newQ()
	if err := q.ReplaceWith("q_2", t0); err != nil || q.Status != librarydomain.QuestionReplaced || q.ReplacedBy != "q_2" {
		t.Fatal("replace failed")
	}
	if err := q.ReplaceWith("q_3", t0); !kernel.Is(err, kernel.KindConflict) || q.ReplacedBy != "q_2" {
		t.Fatal("replacing twice")
	}
}

func TestNextStep(t *testing.T) {
	cases := []struct {
		items []Response
		want  string
	}{
		{nil, "Nothing new"},
		{[]Response{{Kind: librarydomain.ReplyAnswer}}, "Use the answers below and carry on. The owner sent 1 answer."},
		{[]Response{{Kind: librarydomain.ReplyComment}, {Kind: librarydomain.ReplyComment}, {Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictRequestChanges}},
			"Changes requested: address every comment and note below, then post a new version with `cadenza post`. The owner sent 2 comments."},
		{[]Response{{Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictApprove}}, "Approved: carry on with the next step."},
		{[]Response{{Kind: librarydomain.ReplyNote}, {Kind: librarydomain.ReplySketch}, {Kind: librarydomain.ReplySketch}, {Kind: librarydomain.ReplyAnswer}},
			"Read each item below and act on it; reply to comments with `cadenza reply <id> <text>` when done. The owner sent 1 answer, 1 note and 2 sketches."},
		{[]Response{{Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictRequestChanges}, {Kind: librarydomain.ReplyVerdict, Verdict: librarydomain.VerdictApprove}},
			"Approved"},
	}
	for _, c := range cases {
		if got := NextStep(c.items); !strings.HasPrefix(got, c.want) {
			t.Errorf("NextStep = %q, want prefix %q", got, c.want)
		}
	}
}

func TestTextHelpers(t *testing.T) {
	if firstLine("Keep promo?\nmore detail", 100) != "Keep promo?" {
		t.Fatal("firstLine")
	}
	if clipRunes("héllo", 2) != "hé" || clipRunes("ab", 5) != "ab" {
		t.Fatal("clipRunes")
	}
	if err := checkText("title", " ", true, 10); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("blank required text accepted")
	}
	if err := checkText("title", strings.Repeat("é", 11), false, 10); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("long text accepted")
	}
	if err := checkText("title", "", false, 10); err != nil {
		t.Fatal(err)
	}
}

func TestThreadRowSummary(t *testing.T) {
	r := ThreadRow{Thread: Thread{ID: "t_1", Title: "x", Status: librarydomain.ThreadActive, UpdatedAt: t0, OpenQuestions: 1}, MachineName: "vm-03", Agent: "claude-code", Posts: 2}
	s := r.Summary()
	if s.ID != "t_1" || s.Machine != "vm-03" || s.Posts != 2 || s.Open != 1 || s.UpdatedAt != t0.UnixMilli() {
		t.Fatalf("bad summary %+v", s)
	}
}
