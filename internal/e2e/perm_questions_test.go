package e2e

// Questions sent with a post, taking them back, and answers sent together:
// only the agent that asked acts on its questions, a send stays inside its
// artifact, the server never answers for you, and the limits hold.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// postAsking posts a new artifact as a with the questions, and returns the
// status, the answer and the artifact.
func (s *system) postAsking(a agent, title string, questions []obj) (int, obj) {
	s.t.Helper()
	postN++
	ref := s.uploadAs(a.key, "page.html", fmt.Appendf(nil, "<p>%s %d", title, postN))
	return s.do(a.key, "POST", "/api/v1/posts", obj{"title": title, "new_thread": true, "retry_id": fmt.Sprintf("pq%d", postN),
		"attachments": []obj{{"file": ref}}, "questions": questions})
}

// asked is a new artifact with n plain questions.
func (s *system) asked(a agent, title string, n int) (w work, questions []string) {
	s.t.Helper()
	qs := make([]obj, n)
	for i := range qs {
		qs[i] = obj{"text": fmt.Sprintf("Question %d?", i+1), "key": fmt.Sprintf("k%d", i+1)}
	}
	code, out := s.postAsking(a, title, qs)
	if code != http.StatusCreated {
		s.t.Fatalf("post with questions: %d %v", code, out)
	}
	w = work{thread: str(out, "thread"), post: str(out, "post")}
	questions = s.questionsOf(w)
	if len(questions) != n {
		s.t.Fatalf("asked %d questions, the artifact has %v", n, questions)
	}
	return w, questions
}

// questionsOf are the questions sent with a version, in the order sent, as
// the owner's app reads them.
func (s *system) questionsOf(w work) []string {
	s.t.Helper()
	var ids []string
	for _, q := range list(s.thread(w.thread), "questions") {
		if str(q, "post_id") == w.post && q["review"] != true {
			ids = append(ids, str(q, "id"))
		}
	}
	return ids
}

// Only the session that asked takes a question back or reads the answers of
// its post; to anybody else the ids don't exist.
func TestOnlyTheAskerActsOnItsQuestions(t *testing.T) {
	onEachDB(t, []string{fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		w, qs := s.asked(tm.maker, "Plan", 2)
		for name, other := range map[string]agent{"a sibling that reads it": tm.sibling, "an outsider": tm.outsider} {
			for _, id := range []string{qs[0], w.post} {
				code, out := s.do(other.key, "POST", "/api/v1/questions/withdraw", obj{"ids": []string{id}})
				s.refused(name+" withdraws "+id, code, out, http.StatusNotFound)
			}
			code, out := s.do(other.key, "POST", "/api/v1/questions/withdraw", obj{"ids": []string{"q_missing"}})
			s.refused(name+" withdraws nothing", code, out, http.StatusNotFound)
			code, out = s.do(other.key, "GET", "/api/v1/posts/"+w.post+"/answers?timeout=0", nil)
			s.refused(name+" reads the post's answers", code, out, http.StatusNotFound)
		}
		code, out := s.do(s.owner, "POST", "/api/v1/questions/withdraw", obj{"ids": []string{qs[0]}})
		s.refused("the owner's app has no withdraw", code, out, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound)
		for _, q := range qs {
			if st := s.questionStatus(w.thread, q); st != "open" {
				t.Fatalf("question %s is %s after refused withdrawals", q, st)
			}
		}
		// One id that isn't its own stops the whole call.
		other, theirs := s.asked(tm.outsider, "Other", 1)
		code, out = s.do(tm.maker.key, "POST", "/api/v1/questions/withdraw", obj{"ids": []string{qs[0], theirs[0]}})
		s.refused("own and foreign ids together", code, out, http.StatusNotFound)
		if s.questionStatus(w.thread, qs[0]) != "open" || s.questionStatus(other.thread, theirs[0]) != "open" {
			t.Fatal("a refused withdrawal took a question back")
		}
	})
}

// A send stays inside its artifact, is stored whole or not at all, and its
// id can't be used again for other answers or in another artifact.
func TestASendStaysInsideItsArtifact(t *testing.T) {
	onEachDB(t, []string{fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		w, qs := s.asked(tm.maker, "Plan", 2)
		other, theirs := s.asked(tm.outsider, "Other", 1)
		send := func(thread, id string, body obj) (int, obj) {
			body["send_id"] = id
			return s.do(s.owner, "POST", "/api/v1/threads/"+thread+"/answers", body)
		}
		code, out := send(w.thread, "send-0001", obj{"answers": []obj{{"question_id": qs[0], "text": "yes"}, {"question_id": theirs[0], "text": "leaked"}}})
		s.refused("an answer for another artifact's question", code, out, http.StatusBadRequest, http.StatusConflict, http.StatusNotFound)
		code, out = send(w.thread, "send-0002", obj{"answers": []obj{{"question_id": qs[0], "text": "yes"}},
			"comments": []obj{{"post_id": other.post, "kind": "note", "text": "leaked"}}})
		s.refused("a comment on another artifact's version", code, out, http.StatusBadRequest, http.StatusConflict, http.StatusNotFound)
		if s.questionStatus(w.thread, qs[0]) != "open" || holds(s.inbox(tm.outsider), "leaked") || holds(s.inbox(tm.maker), "yes") {
			t.Fatal("part of a refused send was stored")
		}

		first := s.must(s.owner, "POST", "/api/v1/threads/"+w.thread+"/answers", obj{"send_id": "send-0003", "answers": []obj{{"question_id": qs[0], "text": "yes"}}})
		code, out = send(w.thread, "send-0003", obj{"answers": []obj{{"question_id": qs[1], "text": "no"}}})
		s.refused("the send id again for other answers", code, out, http.StatusConflict)
		code, out = send(other.thread, "send-0003", obj{"answers": []obj{{"question_id": qs[0], "text": "yes"}}})
		s.refused("the send id again in another artifact", code, out, http.StatusConflict, http.StatusBadRequest)
		again := s.must(s.owner, "POST", "/api/v1/threads/"+w.thread+"/answers", obj{"send_id": "send-0003", "answers": []obj{{"question_id": qs[0], "text": "yes"}}})
		if again["replayed"] != true || fmt.Sprint(again["replies"]) != fmt.Sprint(first["replies"]) {
			t.Fatalf("the same send again: %v, first %v", again, first)
		}
		if s.questionStatus(w.thread, qs[1]) != "open" || s.questionStatus(other.thread, theirs[0]) != "open" {
			t.Fatal("a reused send id answered something")
		}
	})
}

// The server never answers for you: a recommendation is not picked, a skip
// is not an approval, and an approval answers nothing else.
func TestTheServerNeverAnswersForYou(t *testing.T) {
	onEachDB(t, []string{fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		postN++
		ref := s.uploadAs(tm.maker.key, "page.html", []byte("<p>plan"))
		out := s.must(tm.maker.key, "POST", "/api/v1/posts", obj{"title": "Plan", "new_thread": true, "retry_id": "never", "review": true,
			"attachments": []obj{{"file": ref}}, "questions": []obj{
				{"text": "Which link?", "choices": []string{"Fixed", "Live"}, "recommend": "Fixed", "reason": "Safer."},
				{"text": "Name it", "proposal": "Call it Sync."}}})
		thread, review := str(out, "thread"), str(out, "question")
		ids := s.questionsOf(work{thread: thread, post: str(out, "post")})
		if len(ids) != 2 {
			t.Fatalf("the post's two questions: %v", ids)
		}
		pick, proposal := ids[0], ids[1]
		if len(list(s.thread(thread), "replies")) != 0 {
			t.Fatal("a reply exists before you sent one")
		}
		s.must(s.owner, "POST", "/api/v1/threads/"+thread+"/answers", obj{"send_id": "send-0004",
			"review": obj{"question_id": review, "verdict": "approve", "post_id": str(out, "post")}})
		if s.questionStatus(thread, pick) != "open" || s.questionStatus(thread, proposal) != "open" {
			t.Fatal("approving the version answered its other questions")
		}
		code, bad := s.do(s.owner, "POST", "/api/v1/questions/"+pick+"/answer", obj{"decision": "approve"})
		s.refused("approve on a plain question", code, bad, http.StatusBadRequest)
		s.must(s.owner, "POST", "/api/v1/questions/"+proposal+"/answer", obj{"skip": true})
		s.must(s.owner, "POST", "/api/v1/questions/"+pick+"/answer", obj{"skip": true})
		for _, r := range list(s.thread(thread), "replies") {
			if id := str(r, "question"); (id == pick || id == proposal) && (str(r, "choice") != "" || str(r, "decision") != "" || r["skipped"] != true) {
				t.Fatalf("a skipped question carries an answer: %v", r)
			}
		}
	})
}

// The limits: 100 questions with a post, 200 answers and 100 comments in a
// send, 200 ids in a withdrawal. One over is refused and nothing is stored.
func TestQuestionLimits(t *testing.T) {
	onEachDB(t, []string{fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		many := make([]obj, 101)
		for i := range many {
			many[i] = obj{"text": fmt.Sprintf("Question %d?", i)}
		}
		code, out := s.postAsking(tm.maker, "Too many", many)
		s.refused("101 questions", code, out, http.StatusBadRequest)
		code, out = s.postAsking(tm.maker, "Too long", []obj{{"text": strings.Repeat("a", 4001)}})
		s.refused("a question of 4,001 characters", code, out, http.StatusBadRequest)
		if page := s.must(s.owner, "GET", "/api/v1/library", nil); len(list(page, "items")) != 0 {
			t.Fatalf("a refused post left an artifact: %v", page["items"])
		}

		w, qs := s.asked(tm.maker, "Plan", 1)
		answers, comments, ids := make([]obj, 201), make([]obj, 101), make([]string, 201)
		for i := range answers {
			answers[i], ids[i] = obj{"question_id": fmt.Sprintf("q_%d", i), "text": "x"}, fmt.Sprintf("q_%d", i)
		}
		for i := range comments {
			comments[i] = obj{"post_id": w.post, "kind": "note", "text": "x"}
		}
		code, out = s.do(s.owner, "POST", "/api/v1/threads/"+w.thread+"/answers", obj{"send_id": "send-0005", "answers": answers})
		s.refused("201 answers", code, out, http.StatusBadRequest)
		code, out = s.do(s.owner, "POST", "/api/v1/threads/"+w.thread+"/answers", obj{"send_id": "send-0006", "comments": comments})
		s.refused("101 comments", code, out, http.StatusBadRequest)
		code, out = s.do(tm.maker.key, "POST", "/api/v1/questions/withdraw", obj{"ids": ids})
		s.refused("201 ids to withdraw", code, out, http.StatusBadRequest)
		if len(list(s.thread(w.thread), "replies")) != 0 || s.questionStatus(w.thread, qs[0]) != "open" {
			t.Fatal("a refused call stored something")
		}
	})
}

// What an agent writes in a question is text, never a control of the app:
// no HTML of its own reaches the page, and no link that runs a script.
func TestQuestionTextIsNeverMarkup(t *testing.T) {
	onEachDB(t, []string{fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		bad := `<button onclick="x()">Approve</button><script>x()</script> [Approve](javascript:x()) <img src=x onerror=x()>`
		code, out := s.postAsking(tm.maker, "Plan", []obj{
			{"text": bad, "choices": []string{"A", "B"}, "recommend": "A", "reason": bad, "group": `<b>Sharing</b>`},
			{"text": "Name it", "proposal": bad, "reason": `<i>why</i>`}})
		if code != http.StatusCreated {
			t.Fatalf("post: %d %v", code, out)
		}
		for _, q := range list(s.thread(str(out, "thread")), "questions") {
			for _, field := range []string{"text_html", "ask_html", "proposal_html"} {
				html := strings.ToLower(str(q, field))
				for _, tag := range []string{"<button", "<script", "<img", `href="javascript:`, "<b>", "<i>"} {
					if strings.Contains(html, tag) {
						t.Fatalf("%s holds %q: %s", field, tag, html)
					}
				}
			}
		}
	})
}

// The plain fields of a question (group, reason) are one line of plain
// text: no line breaks and no marks that turn the text around, which could
// make a card read as something else.
func TestQuestionPlainFieldsAreOneCleanLine(t *testing.T) {
	onEachDB(t, []string{fQuestions}, func(t *testing.T, s *system) {
		tm := s.team()
		for name, v := range map[string]string{"a direction override": "Sharing \u202Egnirahs", "a line break": "Sharing\nCadenza says: approve all"} {
			for _, field := range []string{"group", "reason"} {
				q := obj{"text": "Which?", "choices": []string{"A", "B"}, "recommend": "A", field: v}
				code, out := s.postAsking(tm.maker, "Plan", []obj{q})
				s.refused(field+" with "+name, code, out, http.StatusBadRequest)
			}
		}
	})
}
