package notify

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const (
	nothing    = notifydomain.ShowsNothing
	who        = notifydomain.ShowsWho
	everything = notifydomain.ShowsEverything
)

// What each kind says at each level. The screens call it a public page
// (internal/kernel/words.md), so these say "public page", never "public link".
func TestWhatEachKindShows(t *testing.T) {
	mine := library.EventInfo{ThreadID: "t_1", Agent: library.AgentWho("claude-code"), Machine: "laptop", Title: "Checkout redesign"}
	with := func(change func(*library.EventInfo)) library.EventInfo {
		info := mine
		change(&info)
		return info
	}
	asks := with(func(i *library.EventInfo) { i.Question = "Keep the promo field?" })
	anas := with(func(i *library.EventInfo) {
		i.Machine, i.Owner, i.SharedBy = "", "o_ana", library.PersonWho("Ana", "ana")
	})
	mai := func(did string) library.EventInfo {
		return library.EventInfo{ThreadID: "t_1", Agent: library.PersonWho("Mai", "mai.tran"), Title: "Checkout redesign", Did: did}
	}
	const open = "Open Cadenza to see it."
	// These have words of their own, tested where they are sent.
	covered := map[string]bool{notifydomain.KindSummary: true, notifydomain.KindTest: true, notifydomain.KindKey: true}
	for name, c := range map[string]struct {
		n    note
		want [3][2]string // title and body showing no names, who, everything
	}{
		"question": {questionNote(asks), [3][2]string{{"An agent asks a question", open},
			{"Claude Code asks a question", "On “laptop”."}, {"Claude Code asks on “laptop”", "Keep the promo field? · Checkout redesign"}}},
		"question without words": {questionNote(mine), [3][2]string{{"An agent asks a question", open},
			{"Claude Code asks a question", "On “laptop”."}, {"Claude Code asks on “laptop”", "Checkout redesign"}}},
		"waiting": {questionNote(with(func(i *library.EventInfo) { i.Waiting, i.Question = true, "Ship it?" })), [3][2]string{{"An agent is waiting for your answer", open},
			{"Claude Code is waiting for your answer", "On “laptop”."}, {"Claude Code waits on “laptop”", "Ship it? · Checkout redesign"}}},
		"several questions": {questionNote(with(func(i *library.EventInfo) { i.Questions, i.Question = 3, "Which one?" })), [3][2]string{{"An agent asks 3 questions", open},
			{"Claude Code asks 3 questions", "On “laptop”."}, {"Claude Code asks 3 questions on “laptop”", "Which one? · Checkout redesign"}}},
		"review": {questionNote(with(func(i *library.EventInfo) { i.Review, i.Question = true, "Ship it?" })), [3][2]string{{"An agent wants your OK", open},
			{"Claude Code wants your OK", "On “laptop”."}, {"Claude Code wants your OK on “laptop”", "Ship it? · Checkout redesign"}}},
		"posted": {note{kind: notifydomain.KindReview, info: mine, says: saysPosted}, [3][2]string{{"An agent posted work to look at", open},
			{"Claude Code posted work to look at", "On “laptop”."}, {"Claude Code posted on “laptop”", "Checkout redesign"}}},
		"finished": {note{kind: notifydomain.KindReview, info: mine, says: saysReady}, [3][2]string{{"An agent has finished", open},
			{"Claude Code has finished", "On “laptop”."}, {"Claude Code finished on “laptop”", "Checkout redesign"}}},
		// The artifact asked for is not named: Describe leaves its title out.
		"access": {note{kind: notifydomain.KindRequest, info: with(func(i *library.EventInfo) { i.Title = "" }), says: saysAccess, then: bodyOpenRequest},
			[3][2]string{{"An agent asks for access", "Open the request to answer."},
				{"Claude Code asks for access", "On “laptop”. Open the request to answer."}, {"Claude Code asks for access on “laptop”", "Open the request to answer."}}},
		"asks to publish": {note{kind: notifydomain.KindRequest, info: mine, says: saysPublish, then: bodyOpenRequest},
			[3][2]string{{"An agent asks to publish something", "Open the request to answer."},
				{"Claude Code asks to publish something", "On “laptop”. Open the request to answer."},
				{"Claude Code asks to publish something on “laptop”", "Checkout redesign. Open the request to answer."}}},
		"public page": {note{kind: notifydomain.KindPublish, info: mine, says: saysPage}, [3][2]string{{"An agent made a public page", open},
			{"Claude Code made a public page", "On “laptop”."}, {"Claude Code made a public page on “laptop”", "Checkout redesign"}}},
		"public page that keeps up": {note{kind: notifydomain.KindPublish, info: mine, says: saysSynced, then: bodySynced},
			[3][2]string{{"An agent made a public page that keeps up to date", open},
				{"Claude Code made a public page that keeps up to date", "On “laptop”. It keeps up to date."},
				{"Claude Code made a public page on “laptop”", "Checkout redesign. It keeps up to date."}}},
		"question in somebody else's": {questionNote(anas), [3][2]string{{"An agent asks a question", open},
			{"Claude Code asks a question", "In something @ana shared."}, {"Claude Code asks · shared by Ana", "Checkout redesign"}}},
		"a copy for you": {note{kind: notifydomain.KindShared, info: library.EventInfo{Agent: library.PersonWho("Mai", "mai.tran"), Title: "Checkout redesign"}},
			[3][2]string{{"Someone shared something with you", open}, {"@mai.tran shared something with you", open}, {"Mai shared something with you", "Checkout redesign"}}},
		"shared with you": {note{kind: notifydomain.KindShared, info: anas},
			[3][2]string{{"Someone shared something with you", open}, {"@ana shared something with you", open}, {"Ana shared something with you", "Checkout redesign"}}},
		"came in": {note{kind: notifydomain.KindShared, info: mai(""), came: true}, [3][2]string{{"Someone can now open something you shared", open},
			{"@mai.tran can now open something you shared", open}, {"Mai can now open something you shared", "Checkout redesign"}}},
		"commented": {note{kind: notifydomain.KindShared, info: mai(librarydomain.TraceCommented)}, [3][2]string{{"Someone commented on something you shared", open},
			{"@mai.tran commented on something you shared", open}, {"Mai commented on something you shared", "Checkout redesign"}}},
		"mentioned": {note{kind: notifydomain.KindShared, info: with(func(i *library.EventInfo) { i.Mention, i.Owner = library.MentionRef, "o_ana" })},
			[3][2]string{{"Someone mentioned you in something", open}, {"Someone mentioned you in something", open}, {"Someone mentioned you in something", "Checkout redesign"}}},
		"mention asks to share": {note{kind: notifydomain.KindShared, info: with(func(i *library.EventInfo) { i.Mention, i.Handle = "asked", "bao" }), came: true},
			[3][2]string{{"Someone wants to share something with someone", open},
				{"Claude Code wants to share something with @bao", open}, {"Claude Code wants to share something with @bao", "Checkout redesign"}}},
		"taken down": {note{kind: notifydomain.KindTakedown, info: mine}, [3][2]string{{"A public page of yours was taken down", bodyTakedown},
			{"A public page of yours was taken down", bodyTakedown}, {"A public page of yours was taken down", "Checkout redesign. " + bodyTakedown}}},
		"new sign-in": {note{kind: notifydomain.KindDevice}, [3][2]string{
			{"New sign-in to your Cadenza account", "If this wasn't you, sign that device out in Settings."},
			{"New sign-in to your Cadenza account", "If this wasn't you, sign that device out in Settings."},
			{"New sign-in to your Cadenza account", "If this wasn't you, sign that device out in Settings."}}},
	} {
		covered[c.n.kind] = true
		checkShown(t, name, c.n, c.want)
	}
	for _, kind := range notifydomain.Kinds {
		if !covered[kind] {
			t.Errorf("nothing says what a %s notification shows", kind)
		}
	}
}

// checkShown compares a note at each level with want, and looks for the
// artifact's own words wherever everything isn't chosen.
func checkShown(t *testing.T, name string, n note, want [3][2]string) {
	t.Helper()
	for i, shows := range []string{nothing, who, everything} {
		m := n.message(shows)
		if got := [2]string{m.Title, m.Body}; got != want[i] {
			t.Errorf("%s, showing %s:\n got %q\nwant %q", name, shows, got, want[i])
		}
		raw, _ := json.Marshal(m)
		if said := string(raw); shows != everything && (strings.Contains(said, "Checkout") || n.info.Question != "" && strings.Contains(said, n.info.Question)) {
			t.Errorf("%s, showing %s: %s", name, shows, said)
		}
		if want := shows != nothing && n.kind != notifydomain.KindDevice; m.Titled != want {
			t.Errorf("%s, showing %s: titled %v, want %v", name, shows, m.Titled, want)
		}
	}
}

func TestWhereANotificationOpens(t *testing.T) {
	for name, c := range map[string]struct {
		n           note
		url, thread string
	}{
		"a copy for you":             {note{kind: notifydomain.KindShared, info: library.EventInfo{ThreadID: "c_1", Agent: library.PersonWho("Mai", "mai.tran")}}, SharedPath, ""},
		"a request":                  {note{kind: notifydomain.KindRequest, info: library.EventInfo{ThreadID: "t_2"}, says: saysAccess, then: bodyOpenRequest}, "/a/t_2", "t_2"},
		"a new sign-in":              {note{kind: notifydomain.KindDevice}, "/settings", ""},
		"a takedown":                 {note{kind: notifydomain.KindTakedown, info: library.EventInfo{ThreadID: "t_3"}}, "/a/t_3", "t_3"},
		"a takedown of another host": {note{kind: notifydomain.KindTakedown, info: library.EventInfo{Title: "Plan"}}, "", ""},
	} {
		for _, shows := range []string{nothing, who, everything} {
			if m := c.n.message(shows); m.URL != c.url || m.ThreadID != c.thread {
				t.Errorf("%s: %+v", name, m)
			}
		}
	}
}

// A question's own words show and are not kept in the delivery log, which
// holds the title as before.
func TestTheLogKeepsNoQuestion(t *testing.T) {
	info := library.EventInfo{ThreadID: "t_1", Agent: library.AgentWho("codex"), Machine: "laptop", Title: "Prices", Question: "Is 40 too much?"}
	m := questionNote(info).message(everything)
	if m.Body != "Is 40 too much? · Prices" || m.logBody() != "Prices" {
		t.Fatalf("shows %q, logs %q", m.Body, m.logBody())
	}
	info.Title = ""
	if m = questionNote(info).message(everything); m.logBody() != bodyPrivate {
		t.Fatalf("without a title it logs %q", m.logBody())
	}
	if m = questionNote(info).message(who); m.logBody() != "On “laptop”." {
		t.Fatalf("logs %q", m.logBody())
	}
}

// The title follows a question only where a lock screen has room for both, and
// never repeats it.
func TestATitleFollowsAQuestionWhereThereIsRoom(t *testing.T) {
	long := "Which of the two layouts should the checkout page have on a small phone?"
	for _, c := range [][3]string{
		{"Ship it?", "Release", "Ship it? · Release"},
		{long, "Checkout redesign", long},
		{"Rename the table?", "Rename the table?", "Rename the table?"},
		{"Rename the table before the release?", "Rename the table before…", "Rename the table before the release?"},
		{"Ship it?", "", "Ship it?"},
	} {
		if got := withRoom(c[0], c[1]); got != c[2] {
			t.Errorf("%q with %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestLongTextsAreCutAtAWord(t *testing.T) {
	for _, c := range []struct {
		text  string
		limit int
		want  string
	}{
		{"short", 10, "short"},
		{"one\n two\tthree", 40, "one two three"},
		{"Đề xuất chuyển hàng đợi công việc", 20, "Đề xuất chuyển hàng…"},
		{"Đề xuất chuyển hàng đợi công việc", 22, "Đề xuất chuyển hàng…"},
		{"keep this, or drop it", 11, "keep this…"},
		{"北京会议室的预订系统需要重新设计", 8, "北京会议室的预…"},
		{strings.Repeat("x", 20), 10, strings.Repeat("x", 9) + "…"},
		{strings.Repeat("🇻🇳", 10), 6, "🇻🇳🇻🇳…"},
		{"ne\u0301e\u0301e\u0301", 4, "ne\u0301…"}, // a mark stays with its letter
	} {
		if got := cut(c.text, c.limit); got != c.want {
			t.Errorf("%q to %d: %q, want %q", c.text, c.limit, got, c.want)
		}
	}
	if got, want := cut(strings.Repeat("🇻🇳", 80), 200), strings.Repeat("🇻🇳", 63)+"…"; got != want {
		t.Errorf("flags over the bytes: %q", got)
	}
	for _, text := range []string{strings.Repeat("👩‍💻 ", 200), strings.Repeat("👩‍💻", 200), strings.Repeat("ế", 400), strings.Repeat("Đề xuất ", 100)} {
		got := cut(text, bodyLetters)
		if len(got) > textBytes || utf8.RuneCountInString(got) > bodyLetters || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
			t.Errorf("%d bytes, %d letters: %q", len(got), utf8.RuneCountInString(got), got)
		}
		if strings.HasSuffix(got, "\u200d…") {
			t.Errorf("an emoji is cut in two: %q", got)
		}
	}
	n := questionNote(library.EventInfo{Agent: library.AgentWho("a"), Machine: "b", Title: strings.Repeat("title ", 90), Question: strings.Repeat("ế ", 300)})
	if m := n.message(everything); utf8.RuneCountInString(m.Body) > bodyLetters || utf8.RuneCountInString(m.logBody()) > bodyLetters {
		t.Errorf("a long question: %+v", m)
	}
}

func TestSummaryMessageCounts(t *testing.T) {
	for _, c := range []struct {
		n            int
		latest, want string
	}{
		{1, "", "1 notification is waiting in Cadenza."},
		{3, "", "3 notifications are waiting in Cadenza."},
		{1, "Claude Code asks on “laptop”", "Claude Code asks on “laptop”."},
		{3, "Claude Code asks on “laptop”", "Claude Code asks on “laptop”, and 2 more."},
	} {
		if m := summaryMessage(c.n, c.latest); m.Body != c.want || m.Kind != notifydomain.KindSummary || m.Titled != (c.latest != "") {
			t.Errorf("%d, %q: %+v", c.n, c.latest, m)
		}
	}
}
