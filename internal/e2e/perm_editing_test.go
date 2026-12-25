package e2e

// Who may add versions to an artifact: the session that made it, and a
// session the owner let edit that artifact. Nothing else gives it.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// team is two computers: the maker and a sibling session on vm0, and an
// outsider on the macbook.
type team struct {
	maker, sibling, outsider agent
	vm0, mac                 string // machine ids
}

func (s *system) team() team {
	s.t.Helper()
	vm0, mac := s.pair("vm0"), s.pair("macbook")
	return team{maker: s.agentOn(vm0, "maker"), sibling: s.agentOn(vm0, "sibling"), outsider: s.agentOn(mac, "outsider"),
		vm0: machineOf(s.t, s, "vm0"), mac: machineOf(s.t, s, "macbook")}
}

// cantAdd checks that a's version of thread is refused and nothing is stored.
func (s *system) cantAdd(why string, a agent, thread string, want ...int) {
	s.t.Helper()
	before := s.versions(thread)
	code, out := s.version(a, thread, "Changed", before)
	s.refused(why, code, out, want...)
	if s.versions(thread) != before {
		s.t.Fatalf("%s: a version was stored", why)
	}
}

// Reading never gives editing: not the level, not a computer's grant, not a
// session's grant to read.
func TestReadingNeverGivesEditing(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w := s.make(tm.maker, "Plan")
		s.cantAdd("the level lets a sibling read", tm.sibling, w.thread, http.StatusForbidden)
		s.cantAdd("an outsider only sees the title", tm.outsider, w.thread, http.StatusForbidden, http.StatusNotFound)

		s.must(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": w.thread, "scope": spec.ScopeMachine, "subject_id": tm.mac})
		s.cantAdd("a computer's grant", tm.outsider, w.thread, http.StatusForbidden)
		s.must(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": w.thread, "scope": spec.ScopeSession, "subject_id": tm.sibling.id})
		s.cantAdd("a session's grant to read", tm.sibling, w.thread, http.StatusForbidden)

		s.setLevel(spec.LevelEverything)
		s.cantAdd("the widest level", tm.outsider, w.thread, http.StatusForbidden)
		if _, out := s.do(tm.outsider.key, "GET", "/api/v1/artifacts/"+w.thread, nil); out["can_edit"] == true || len(list(out, "decisions")) != 0 {
			t.Fatalf("a reader is told it can edit, or reads your answers: %v", out)
		}
	})
}

// Editing is for one session, never for a computer.
func TestEditingIsNeverGivenToAComputer(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w := s.make(tm.maker, "Plan")
		code, out := s.do(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": w.thread, "scope": spec.ScopeMachine, "subject_id": tm.mac, "can_edit": true})
		s.refused("editing for a computer", code, out, http.StatusBadRequest)
		g := s.must(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": w.thread, "scope": spec.ScopeMachine, "subject_id": tm.mac})
		code, out = s.do(s.owner, "POST", "/api/v1/grants/"+str(g, "grant")+"/edit", obj{"can_edit": true})
		s.refused("switching a computer's grant to editing", code, out, http.StatusBadRequest)
		s.cantAdd("after both refusals", tm.outsider, w.thread, http.StatusForbidden)
	})
}

// A grant to edit covers that session and that artifact: not the session
// beside it, not the maker's other work.
func TestEditingIsForOneSessionAndOneArtifact(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, other := s.make(tm.maker, "Plan"), s.make(tm.maker, "Budget")
		second := s.agentOn(s.pair("macbook-2"), "second")
		s.allowEdit(tm.outsider, w.thread)
		if code, out := s.version(tm.outsider, w.thread, "Plan v2", 1); code != http.StatusCreated {
			t.Fatalf("the allowed session adds a version: %d %v", code, out)
		}
		s.cantAdd("the maker's other artifact", tm.outsider, other.thread, http.StatusForbidden, http.StatusNotFound)
		s.cantAdd("a session on another computer", second, w.thread, http.StatusForbidden, http.StatusNotFound)
		s.cantAdd("the maker's sibling", tm.sibling, w.thread, http.StatusForbidden)
	})
}

// An edit request answered by an old app's Allow, or with View only, gives
// reading and never editing; Allow editing is not an answer to a request to read.
func TestOnlyAllowEditingGivesEditing(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		for _, decision := range []string{spec.DecisionAllow, spec.DecisionAllowSession} {
			w := s.make(tm.maker, "Plan "+decision)
			asked := s.must(tm.outsider.key, "POST", "/api/v1/artifacts/"+w.thread+"/request", obj{"edit": true, "reason": "to fix a typo"})
			s.must(s.owner, "POST", "/api/v1/access-requests/"+str(asked, "request_id")+"/decide", obj{"decision": decision})
			if !s.canRead(tm.outsider.key, w.thread) {
				t.Fatalf("%s gives reading", decision)
			}
			s.cantAdd(decision+" on a request to edit", tm.outsider, w.thread, http.StatusForbidden)
		}
		w := s.make(tm.maker, "Read me")
		asked := s.must(tm.outsider.key, "POST", "/api/v1/artifacts/"+w.thread+"/request", obj{"reason": "to read"})
		code, out := s.do(s.owner, "POST", "/api/v1/access-requests/"+str(asked, "request_id")+"/decide", obj{"decision": "allow-edit"})
		s.refused("Allow editing on a request to read", code, out, http.StatusBadRequest)
		s.cantAdd("after the refused decision", tm.outsider, w.thread, http.StatusForbidden, http.StatusNotFound)
	})
}

// Taking editing away, by Remove or by Can view, stops the next version, the
// next question and the reading of your answers at once.
func TestTakingEditingAwayStopsItAtOnce(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		for _, how := range []string{"remove", "view"} {
			w := s.make(tm.maker, "Plan "+how)
			grant := s.allowEdit(tm.outsider, w.thread)
			if code, out := s.version(tm.outsider, w.thread, "v2", 1); code != http.StatusCreated {
				t.Fatalf("%s: allowed first: %d %v", how, code, out)
			}
			if how == "remove" {
				s.must(s.owner, "DELETE", "/api/v1/grants/"+grant, nil)
			} else {
				s.must(s.owner, "POST", "/api/v1/grants/"+grant+"/edit", obj{"can_edit": false})
			}
			s.cantAdd(how+": a version", tm.outsider, w.thread, http.StatusForbidden, http.StatusNotFound)
			code, out := s.ask(tm.outsider, w, "May I go on?", nil)
			s.refused(how+": a question", code, out, http.StatusForbidden, http.StatusNotFound)
			code, out = s.do(tm.outsider.key, "POST", "/api/v1/threads/"+w.thread+"/done", obj{"summary": "done"})
			s.refused(how+": done", code, out, http.StatusForbidden, http.StatusNotFound)
			if _, read := s.do(tm.outsider.key, "GET", "/api/v1/artifacts/"+w.thread, nil); read["can_edit"] == true || len(list(read, "decisions")) != 0 {
				t.Fatalf("%s: it still reads as an editor: %v", how, read)
			}
		}
	})
}

// On your canvas an agent you let edit adds versions and nothing else: no
// question, no review, no "done". Your uploads can't be edited at all.
func TestACanvasTakesOnlyVersionsAndUploadsNothing(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		canvas := s.ownerCanvas()
		s.allowEdit(tm.outsider, canvas)
		w := work{thread: canvas, post: str(list(s.thread(canvas), "posts")[0], "id")}
		code, out := s.ask(tm.outsider, w, "Is this right?", nil)
		s.refused("a question on your canvas", code, out, http.StatusForbidden)
		code, out = s.ask(tm.outsider, w, "Approve?", obj{"review": true})
		s.refused("a review on your canvas", code, out, http.StatusForbidden, http.StatusBadRequest)
		code, out = s.do(tm.outsider.key, "POST", "/api/v1/threads/"+canvas+"/done", obj{"summary": "done"})
		s.refused("done on your canvas", code, out, http.StatusForbidden)
		if n := len(list(s.thread(canvas), "questions")); n != 0 {
			t.Fatalf("%d questions reached your canvas", n)
		}

		upload, _ := s.ownerUpload("Brief", "brief.html", []byte("<p>brief"))
		code, out = s.do(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": upload, "scope": spec.ScopeSession, "subject_id": tm.outsider.id, "can_edit": true})
		s.refused("editing for an upload", code, out, http.StatusBadRequest)
		s.must(s.owner, "POST", "/api/v1/grants", obj{"artifact_id": upload, "scope": spec.ScopeSession, "subject_id": tm.outsider.id})
		code, out = s.do(tm.outsider.key, "POST", "/api/v1/artifacts/"+upload+"/request", obj{"edit": true, "reason": "to fix it"})
		s.refused("asking to edit an upload", code, out, http.StatusBadRequest)
		s.cantAdd("an upload", tm.outsider, upload, http.StatusForbidden, http.StatusBadRequest)
	})
}

// An agent you let edit can't add to what you archived, took back or deleted.
func TestEditingEndsWithTheArtifact(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		archived := s.make(tm.maker, "Archived")
		s.allowEdit(tm.outsider, archived.thread)
		s.must(s.owner, "POST", "/api/v1/threads/"+archived.thread+"/status", obj{"status": "archived"})
		s.cantAdd("archived", tm.outsider, archived.thread, http.StatusConflict, http.StatusForbidden, http.StatusNotFound)

		deleted := s.make(tm.maker, "Deleted")
		s.allowEdit(tm.outsider, deleted.thread)
		s.must(s.owner, "DELETE", "/api/v1/artifacts/"+deleted.thread, nil)
		code, out := s.version(tm.outsider, deleted.thread, "Back again", 1)
		s.refused("deleted", code, out, http.StatusNotFound)
		if s.canRead(tm.outsider.key, deleted.thread) {
			t.Fatal("a deleted artifact is still read by its editor")
		}
	})
}

// A session that edits by grant and never opened the artifact can't post over
// it: without the version it was made from, the post is refused.
func TestAnEditorMustHaveSeenTheLatestVersion(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w := s.make(tm.maker, "Plan")
		s.allowEdit(tm.outsider, w.thread)
		code, out := s.version(tm.outsider, w.thread, "Blind", 0)
		s.refused("no base version", code, out, http.StatusConflict)
		if code, out := s.version(tm.maker, w.thread, "v2", 0); code != http.StatusCreated {
			t.Fatalf("the maker's v2: %d %v", code, out)
		}
		code, out = s.version(tm.outsider, w.thread, "From v1", 1)
		s.refused("made from an older version", code, out, http.StatusConflict)
		code, out = s.version(tm.outsider, w.thread, "From the future", 9)
		s.refused("a version that doesn't exist", code, out, http.StatusBadRequest, http.StatusConflict)
		if s.versions(w.thread) != 2 {
			t.Fatalf("versions: %d, want 2", s.versions(w.thread))
		}
	})
}

// Asking to edit counts against the same limits as asking to read: five open
// requests for a session.
func TestEditRequestsAreLimitedLikeReadRequests(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		for i := range 5 {
			w := s.make(tm.maker, "Plan "+string(rune('A'+i)))
			s.must(tm.outsider.key, "POST", "/api/v1/artifacts/"+w.thread+"/request", obj{"edit": true, "reason": "to help"})
		}
		w := s.make(tm.maker, "One too many")
		code, out := s.do(tm.outsider.key, "POST", "/api/v1/artifacts/"+w.thread+"/request", obj{"edit": true, "reason": "to help"})
		if code < 400 || len(s.requestsFor(w.thread)) != 0 {
			t.Fatalf("a sixth open request: %d %v", code, out)
		}
	})
}

// The name of your canvas is yours: a version an agent adds never renames it,
// and the agent hears that its title was not used.
func TestAnAgentsVersionNeverRenamesYourCanvas(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		canvas := s.ownerCanvas()
		s.allowEdit(tm.outsider, canvas)
		in := obj{"title": "Copy rules, checked", "thread_id": canvas, "retry_id": "rename", "base_version": 1,
			"attachments": []obj{{"template": "note", "data": obj{"body": "New text."}}}}
		code, out := s.do(tm.outsider.key, "POST", "/api/v1/posts", in)
		if code != http.StatusCreated || !strings.Contains(fmt.Sprint(out["warnings"]), `keeps its name "Copy rules"`) {
			t.Fatalf("the agent's version: %d %v", code, out)
		}
		v := s.thread(canvas)
		if thread, _ := v["thread"].(obj); str(thread, "title") != "Copy rules" || str(list(v, "posts")[1], "title") != "Copy rules" {
			t.Fatalf("the canvas's name: %v", v)
		}
	})
}

// A version an agent adds to your canvas carries no questions: asking with
// the post is asking, and your canvas takes only versions.
func TestACanvasVersionCarriesNoQuestions(t *testing.T) {
	onEachDB(t, []string{fEditing, fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		canvas := s.ownerCanvas()
		s.allowEdit(tm.outsider, canvas)
		in := obj{"title": "Copy rules", "thread_id": canvas, "retry_id": "canvas-q", "base_version": 1,
			"attachments": []obj{{"template": "note", "data": obj{"body": "New text."}}}}
		if code, out := s.do(tm.outsider.key, "POST", "/api/v1/posts", in); code != http.StatusCreated {
			t.Fatalf("a plain version of your canvas: %d %v", code, out)
		}
		in["retry_id"], in["base_version"] = "canvas-q2", 2
		in["questions"] = []obj{{"text": "Is this right?"}}
		code, out := s.do(tm.outsider.key, "POST", "/api/v1/posts", in)
		s.refused("a version with questions", code, out, http.StatusForbidden, http.StatusBadRequest)
		if v := s.thread(canvas); len(list(v, "questions")) != 0 || len(list(v, "posts")) != 2 {
			t.Fatalf("questions or a version reached your canvas: %v", v)
		}
	})
}
