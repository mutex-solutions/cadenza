package librarydomain

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestARoleMayWhatALesserOneMay(t *testing.T) {
	for _, c := range []struct {
		role, least string
		may         bool
	}{
		{RoleView, RoleView, true}, {RoleView, RoleEdit, false}, {RoleView, RoleOwner, false},
		{RoleEdit, RoleView, true}, {RoleEdit, RoleEdit, true}, {RoleEdit, RoleOwner, false},
		{RoleOwner, RoleView, true}, {RoleOwner, RoleEdit, true}, {RoleOwner, RoleOwner, true},
		{"", RoleView, false}, {"admin", RoleView, false}, {RoleOwner, "", false}, {RoleOwner, "admin", false}, {"", "", false},
	} {
		if got := RoleMay(c.role, c.least); got != c.may {
			t.Errorf("%q for a call that needs %q: %v", c.role, c.least, got)
		}
	}
}

func TestATraceLineHoldsIDsAndKnownWordsOnly(t *testing.T) {
	good := func() TraceLine {
		return TraceLine{Owner: "o_1", ArtifactID: "t_1", By: ByPerson("o_1"), Action: TracePersonOut, SubjectKind: SubjectPerson, SubjectID: "o_2",
			LinkID: "sl_1", RoleFrom: RoleView, RoleTo: RoleEdit}
	}
	for name, by := range map[string]TraceActor{"a person": ByPerson("o_1"), "an agent": ByAgent("s_1", "o_1"),
		"a mixed-case ID":                    ByPerson("o_azAZ09"),
		"an agent whose session isn't known": ByAgent("", "o_1"), "the server": ByServer()} {
		l := good()
		l.By = by
		if err := l.Check(); err != nil {
			t.Errorf("by %s: %v", name, err)
		}
	}
	for name, change := range map[string]func(*TraceLine){
		"no owner":                   func(l *TraceLine) { l.Owner = "" },
		"no artifact":                func(l *TraceLine) { l.ArtifactID = "" },
		"an unknown action":          func(l *TraceLine) { l.Action = "Ana removed Eve" },
		"nobody":                     func(l *TraceLine) { l.By = TraceActor{} },
		"an unknown kind of actor":   func(l *TraceLine) { l.By.Kind = "admin" },
		"a person without an id":     func(l *TraceLine) { l.By = ByPerson("") },
		"an agent of nobody":         func(l *TraceLine) { l.By = ByAgent("s_1", "") },
		"the server with an id":      func(l *TraceLine) { l.By = TraceActor{Kind: ActorServer, ID: "o_1"} },
		"a kind and no subject":      func(l *TraceLine) { l.SubjectID = "" },
		"a subject and no kind":      func(l *TraceLine) { l.SubjectKind = "" },
		"an unknown kind of subject": func(l *TraceLine) { l.SubjectKind = "email" },
		"an address as subject":      func(l *TraceLine) { l.SubjectID = "eve@example.com" },
		"a link's address":           func(l *TraceLine) { l.LinkID = "https://cadenza.test/s/1" },
		"a name as actor":            func(l *TraceLine) { l.By.ID = "Ana Tran" },
		"an unknown role":            func(l *TraceLine) { l.RoleFrom = "admin" },
		"an unknown new role":        func(l *TraceLine) { l.RoleTo = "a boss" },
	} {
		l := good()
		change(&l)
		if err := l.Check(); err == nil {
			t.Errorf("%s: written", name)
		}
	}
}

func TestOnlyEventsAboutAnArtifactsAccessAreLines(t *testing.T) {
	at := time.UnixMilli(7)
	e := eventlogdomain.Event{Owner: "o_1", Kind: eventlogdomain.EventAccessGranted, ThreadID: "t_1", RefID: "g_1", At: at}
	want := TraceLine{Owner: "o_1", ArtifactID: "t_1", By: ByPerson(kernel.OwnerID("o_1")), Action: TraceAccessGiven, SubjectKind: SubjectGrant, SubjectID: "g_1", At: at}
	if l, ok := AccessLine(e); !ok || l != want || l.Check() != nil {
		t.Errorf("a grant: %+v %v", l, ok)
	}
	e.RefID = "t_1"
	if l, ok := AccessLine(e); !ok || l.SubjectKind != "" || l.Check() != nil {
		t.Errorf("about the artifact itself: %+v %v", l, ok)
	}
	e.ThreadID = ""
	if l, ok := AccessLine(e); ok {
		t.Errorf("about no artifact: %+v", l)
	}
	e.ThreadID, e.Kind = "t_1", "post.created"
	if l, ok := AccessLine(e); ok {
		t.Errorf("another event: %+v", l)
	}
}

// Old lines and unknown words are read as they are stored.
func TestTracedWordsAreReadBack(t *testing.T) {
	for action, hows := range traceHows {
		for _, how := range append([]string{""}, hows...) {
			if a, h := ReadTraced(Traced(action, how)); a != action || h != how || !knownAction(Traced(action, how)) {
				t.Errorf("%s %s is read as %s %s", action, how, a, h)
			}
		}
	}
	for _, stored := range []string{TraceRenamed, "page_changed_sideways", "opened_off", "teleported"} {
		if a, h := ReadTraced(stored); a != stored || h != "" {
			t.Errorf("%s is read as %q %q", stored, a, h)
		}
	}
	if knownAction("page_changed_sideways") || knownAction("opened_off") {
		t.Error("a word nobody knows can be stored")
	}
}
