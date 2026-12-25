package e2e

// Who gets what you send, once several agents write to one artifact: the
// agent that asked, or that made the version, and nobody you took out.

import (
	"net/http"
	"testing"
)

// answer answers a question as the owner, with more fields from extra.
func (s *system) answer(question, text string, extra obj) (int, obj) {
	s.t.Helper()
	in := obj{"text": text}
	for k, v := range extra {
		in[k] = v
	}
	return s.do(s.owner, "POST", "/api/v1/questions/"+question+"/answer", in)
}

// shared is an artifact the maker made and the outsider may edit, with a
// version by the outsider.
func (s *system) shared(tm team, title string) (w, theirs work, grant string) {
	s.t.Helper()
	w = s.make(tm.maker, title)
	grant = s.allowEdit(tm.outsider, w.thread)
	code, out := s.version(tm.outsider, w.thread, title+" v2", 1)
	if code != http.StatusCreated {
		s.t.Fatalf("the editor's version: %d %v", code, out)
	}
	return w, work{thread: w.thread, post: str(out, "post")}, grant
}

// only checks that the text waits for one agent and not for the other.
func (s *system) only(what, text string, gets, not agent) {
	s.t.Helper()
	if !holds(s.inbox(gets), text) {
		s.t.Fatalf("%s: the agent it is for did not get %q", what, text)
	}
	if holds(s.inbox(not), text) {
		s.t.Fatalf("%s: another agent got %q", what, text)
	}
}

// An answer goes to the agent that asked, a comment to the agent that made
// that version: sent one by one.
func TestAnAnswerGoesToTheAgentThatAsked(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, theirs, _ := s.shared(tm, "Plan")
		q := s.mustAsk(tm.outsider, theirs, "Blue or green?")
		if code, out := s.answer(q, "use blue", nil); code >= 300 {
			t.Fatalf("answer: %d %v", code, out)
		}
		s.only("the editor's question", "use blue", tm.outsider, tm.maker)

		mine := s.mustAsk(tm.maker, w, "Ship on Friday?")
		s.answer(mine, "ship on Monday", nil)
		s.only("the maker's question", "ship on Monday", tm.maker, tm.outsider)

		s.must(s.owner, "POST", "/api/v1/replies", obj{"post_id": theirs.post, "kind": "note", "text": "too long"})
		s.only("a note on the editor's version", "too long", tm.outsider, tm.maker)
		s.must(s.owner, "POST", "/api/v1/replies", obj{"post_id": w.post, "kind": "note", "text": "good start"})
		s.only("a note on the maker's version", "good start", tm.maker, tm.outsider)
	})
}

// The same holds when answers and comments are sent together: the queue
// never hands an answer to another agent than the one that asked.
func TestSendingTogetherReachesTheSameAgents(t *testing.T) {
	onEachDB(t, []string{fEditing, fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		w, theirs, _ := s.shared(tm, "Plan")
		q, mine := s.mustAsk(tm.outsider, theirs, "Blue or green?"), s.mustAsk(tm.maker, w, "Ship on Friday?")
		s.must(s.owner, "POST", "/api/v1/threads/"+w.thread+"/answers", obj{"send_id": "send-0001",
			"answers":  []obj{{"question_id": q, "text": "use blue"}, {"question_id": mine, "text": "ship on Monday"}},
			"comments": []obj{{"post_id": theirs.post, "kind": "note", "text": "too long"}, {"post_id": w.post, "kind": "note", "text": "good start"}}})
		s.only("the editor's question", "use blue", tm.outsider, tm.maker)
		s.only("the maker's question", "ship on Monday", tm.maker, tm.outsider)
		s.only("a note on the editor's version", "too long", tm.outsider, tm.maker)
		s.only("a note on the maker's version", "good start", tm.maker, tm.outsider)
	})
}

// An answer you sent to an agent and then took that agent out: it doesn't
// read it any more, not in its inbox and not by waiting on the question.
func TestARemovedAgentReadsNoPendingAnswer(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		_, theirs, grant := s.shared(tm, "Plan")
		q := s.mustAsk(tm.outsider, theirs, "Blue or green?")
		s.answer(q, "the launch code is blue", nil)
		s.must(s.owner, "DELETE", "/api/v1/grants/"+grant, nil)
		if holds(s.inbox(tm.outsider), "launch code") {
			t.Fatal("the removed agent still gets your answer in its inbox")
		}
		if code, out := s.do(tm.outsider.key, "GET", "/api/v1/questions/"+q+"/wait?timeout=0", nil); code < 400 {
			t.Fatalf("the removed agent still reads your answer by waiting: %v", out)
		}
		if s.has(fQuestions) {
			if code, out := s.do(tm.outsider.key, "GET", "/api/v1/posts/"+theirs.post+"/answers?timeout=0", nil); code < 400 {
				t.Fatalf("the removed agent still reads the answers of its post: %v", out)
			}
		}
	})
}

// An agent whose session ended gets nothing, and nobody is chosen for you:
// the answer is refused until you name an agent that can edit, and the ended
// one can't be named.
func TestAnEndedAgentGetsNothing(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		_, theirs, _ := s.shared(tm, "Plan")
		q := s.mustAsk(tm.outsider, theirs, "Blue or green?")
		s.must(s.owner, "DELETE", "/api/v1/sessions/"+tm.outsider.id, nil)

		code, out := s.answer(q, "use blue", obj{"session_id": tm.outsider.id})
		s.refused("choosing an ended agent", code, out, http.StatusBadRequest)
		code, out = s.answer(q, "use blue", nil)
		s.refused("an answer for an ended agent, with nobody chosen", code, out, http.StatusConflict)
		if holds(s.inbox(tm.maker), "use blue") {
			t.Fatal("the answer went to another agent by itself")
		}
		code, out = s.answer(q, "use blue", obj{"session_id": tm.maker.id})
		if code >= 300 {
			t.Fatalf("answer: %d %v", code, out)
		}
		if to, _ := out["to"].(obj); str(to, "session_id") != tm.maker.id {
			t.Fatalf("the answer went to %v, want the maker %s", out["to"], tm.maker.id)
		}
		if !holds(s.inbox(tm.maker), "use blue") {
			t.Fatal("the agent you chose did not get the answer")
		}
	})
}

// You can send an answer to another agent only if it can edit the artifact.
func TestAnAnswerIsOnlySentToAnAgentThatCanEdit(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, _, _ := s.shared(tm, "Plan")
		q := s.mustAsk(tm.maker, w, "Ship on Friday?")
		for name, id := range map[string]string{"a reader": tm.sibling.id, "nobody": "as_missing"} {
			code, out := s.answer(q, "ship on Monday", obj{"session_id": id})
			s.refused("an answer for "+name, code, out, http.StatusBadRequest, http.StatusNotFound)
			code, out = s.do(s.owner, "POST", "/api/v1/replies", obj{"post_id": w.post, "kind": "note", "text": "ship on Monday", "session_id": id})
			s.refused("a note for "+name, code, out, http.StatusBadRequest, http.StatusNotFound)
		}
		if holds(s.inbox(tm.sibling), "Monday") || s.questionStatus(w.thread, q) != "open" {
			t.Fatal("a refused answer was stored")
		}
	})
}

// An agent that can edit reads your earlier answers there only after the
// agent they were for picked them up, and never their files.
func TestEditorsReadAnswersOnlyAfterPickup(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, _, _ := s.shared(tm, "Plan")
		q := s.mustAsk(tm.maker, w, "Ship on Friday?")
		s.answer(q, "ship on Monday", nil)
		read := func() []obj {
			return list(s.must(tm.outsider.key, "GET", "/api/v1/artifacts/"+w.thread, nil), "decisions")
		}
		if got := read(); len(got) != 0 {
			t.Fatalf("an answer nobody picked up is read as history: %v", got)
		}
		box := s.must(tm.maker.key, "GET", "/api/v1/responses", nil)
		s.must(tm.maker.key, "POST", "/api/v1/responses/ack", obj{"cursor": box["cursor"]})
		got := read()
		if len(got) != 1 || str(got[0], "text") != "ship on Monday" || got[0]["mine"] == true {
			t.Fatalf("history after pickup: %v", got)
		}
		if _, has := got[0]["files"]; has {
			t.Fatalf("history carries files: %v", got[0])
		}
		if holds(s.inbox(tm.outsider), "Monday") {
			t.Fatal("history became a task in the other agent's inbox")
		}
	})
}
