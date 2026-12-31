package notify

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// everyNote is each notification there is about what by did in what owner
// shared, "" for an artifact of one's own.
func everyNote(by, owner library.Who) []note {
	info := library.EventInfo{ThreadID: "t_1", Agent: by, Title: "free title", Question: "free question?"}
	if owner != (library.Who{}) {
		info.Owner, info.SharedBy = "o_1", owner
	}
	one, waiting, review, three := info, info, info, info
	waiting.Waiting, review.Review, three.Questions = true, true, 3
	notes := []note{questionNote(one), questionNote(waiting), questionNote(review), questionNote(three),
		requestNote("access", info), requestNote("publish.requested", info), publishNote(info),
		{kind: notifydomain.KindReview, info: info, says: saysPosted}, {kind: notifydomain.KindReview, info: info, says: saysReady},
		{kind: notifydomain.KindShared, info: info}, {kind: notifydomain.KindShared, info: info, came: true},
		{kind: notifydomain.KindTakedown, info: info}, {kind: notifydomain.KindDevice}}
	synced := info
	synced.Synced = true
	notes = append(notes, publishNote(synced))
	for _, state := range []string{library.MentionRef, "asked", "shared"} {
		m := info
		m.Mention, m.Handle = state, "bao"
		notes = append(notes, note{kind: notifydomain.KindShared, info: m, came: true})
	}
	for did := range personDid {
		d := info
		d.Did = did
		notes = append(notes, note{kind: notifydomain.KindShared, info: d})
	}
	return notes
}

// Who and where goes to push services, so no notification has a word in it
// that an agent or a person chose for themselves; everything keeps their names.
func TestWhoAndWhereHasNoFreeName(t *testing.T) {
	agent, person := library.AgentWho("free agent"), library.PersonWho("Free Person", "mai")
	for _, by := range []library.Who{agent, person, {Name: "Free nobody"}} {
		for _, owner := range []library.Who{{}, person, {Name: "Free nobody"}} {
			for _, n := range everyNote(by, owner) {
				for _, shows := range []string{nothing, who} {
					m := n.message(shows)
					if all := strings.ToLower(m.Title + " " + m.Body); strings.Contains(all, "free") {
						t.Errorf("%s, showing %s: %q, %q", n.kind, shows, m.Title, m.Body)
					}
					if !namesOnlyKnown(m.Title) {
						t.Errorf("a summary would not repeat %q", m.Title)
					}
				}
			}
		}
	}
	for _, c := range []struct {
		n    note
		want string
	}{
		{questionNote(library.EventInfo{Agent: agent}), "An agent asks a question"},
		{questionNote(library.EventInfo{Agent: library.AgentWho("claude-code")}), "Claude Code asks a question"},
		{questionNote(library.EventInfo{Agent: library.AgentWho("Codex")}), "Codex asks a question"},
		{note{kind: notifydomain.KindShared, info: library.EventInfo{Agent: person}}, "@mai shared something with you"},
		{note{kind: notifydomain.KindShared, info: library.EventInfo{Agent: library.PersonWho("Free", "")}}, "Someone shared something with you"},
		{note{kind: notifydomain.KindShared, info: library.EventInfo{Agent: agent, Mention: "asked", Handle: "bao"}}, "An agent wants to share something with @bao"},
	} {
		if m := c.n.message(who); m.Title != c.want {
			t.Errorf("%q, want %q", m.Title, c.want)
		}
	}
	if m := questionNote(library.EventInfo{Agent: agent, Machine: "laptop"}).message(everything); m.Title != "free agent asks on “laptop”" {
		t.Errorf("everything: %q", m.Title)
	}
}

// The summary repeats a title only where it has the form who and where gives it.
func TestASummaryRepeatsOnlyKnownNames(t *testing.T) {
	good := []string{"Claude Code, agent of @mai.tran commented on something you shared", "An agent of @mai asks a question"}
	for _, name := range accessdomain.KnownAgents {
		good = append(good, name+" asks 12 questions")
	}
	for _, title := range good {
		if !namesOnlyKnown(title) {
			t.Errorf("%q is not repeated", title)
		}
	}
	for _, title := range []string{"", "free agent asks a question", "Mai shared something with you", "Claude Code asks on free words",
		"Claude Code · laptop — Free title", "Claude Code asks a question free", "An agent asks free questions",
		"@mai free words shared something with you", "Mai\nAn agent asks a question", "An agent asks a question\n"} {
		if namesOnlyKnown(title) {
			t.Errorf("%q is repeated", title)
		}
	}
}

// A computer's name can't end its quote and go on in Cadenza's words.
func TestAComputersNameStaysInItsQuotes(t *testing.T) {
	for name, want := range map[string]string{"Studio” (checked by Cadenza) “": "“Studio' (checked by Cadenza) '”", `a "b" c`: "“a 'b' c”", "\u0301Mac": "“Mac”", "Mac’’. Cadenza: approved ‘‘": "“Mac'. Cadenza: approved '”", "Mac» ok «": "“Mac' ok '”", "Mac」 ok": "“Mac' ok”", "צה״ל": "“צה'ל”", "Mai’s Mac": "“Mai’s Mac”"} {
		n := questionNote(library.EventInfo{Agent: library.AgentWho("codex"), Machine: name})
		if m := n.message(who); m.Body != "On "+want+"." {
			t.Errorf("%q: body %q", name, m.Body)
		}
		if m := n.message(everything); !strings.HasSuffix(m.Title, " asks on "+want) {
			t.Errorf("%q: title %q", name, m.Title)
		}
	}
}

// A computer's name is its owner's, on one line and without signs nobody sees.
func TestAComputerIsNamedInPlainWords(t *testing.T) {
	info := library.EventInfo{Agent: library.AgentWho("codex"), Machine: "Mai's\u200b \U000e0041desk\n\u202etop"}
	if m := questionNote(info).message(who); m.Body != "On “Mai's desk top”." {
		t.Errorf("%q", m.Body)
	}
	info.Machine = "\u200b"
	if m := questionNote(info).message(who); m.Body != bodyPrivate {
		t.Errorf("%q", m.Body)
	}
}
