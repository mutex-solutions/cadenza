package e2e

import (
	"maps"
	"slices"
	"testing"
)

// repeated is an editor agent's version of somebody else's artifact with a
// question about it, each sent under a retry id, and the grant it had.
func (s *system) repeated(tm team) (w work, post, ask obj, question, grant string) {
	s.t.Helper()
	w = s.make(tm.maker, "Plan")
	grant = s.allowEdit(tm.outsider, w.thread)
	ref := s.uploadAs(tm.outsider.key, "page.html", []byte("<p>theirs"))
	post = obj{"title": "Plan v2", "retry_id": "their-0001", "thread_id": w.thread, "base_version": 1, "attachments": []obj{{"file": ref}}}
	code, first := s.do(tm.outsider.key, "POST", "/api/v1/posts", post)
	if code >= 300 {
		s.t.Fatalf("the editor's version: %d %v", code, first)
	}
	ask = obj{"thread_id": w.thread, "post_id": str(first, "post"), "text": "Blue or green?", "retry_id": "their-ask-0001"}
	code, asked := s.do(tm.outsider.key, "POST", "/api/v1/questions", ask)
	if code >= 300 {
		s.t.Fatalf("the editor's question: %d %v", code, asked)
	}
	return w, post, ask, str(asked, "question"), grant
}

// An agent you took out hears nothing new of the artifact by sending its post
// again: not what other agents asked there since.
func TestARemovedAgentHearsNothingByPostingAgain(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, post, _, _, grant := s.repeated(tm)
		if code, out := s.do(tm.outsider.key, "POST", "/api/v1/posts", post); code >= 300 || len(list(out, "warnings")) != 0 {
			t.Fatalf("the same post again, with the grant: %d %v", code, out)
		}
		s.must(s.owner, "DELETE", "/api/v1/grants/"+grant, nil)
		s.mustAsk(tm.maker, w, "Ship?")
		code, out := s.do(tm.outsider.key, "POST", "/api/v1/posts", post)
		if said, _ := out["warnings"].([]any); code < 400 && len(said) != 0 {
			t.Fatalf("the removed agent hears of the artifact by posting again: %v", said)
		}
		// It still learns that its post is stored, and as which version.
		if keys := slices.Sorted(maps.Keys(out)); code != 201 || !slices.Equal(keys, []string{"post", "thread", "url", "version"}) ||
			out["thread"] != w.thread || out["version"] != 2.0 {
			t.Fatalf("the removed agent's post again: %d %v, want only that it is stored as version 2", code, out)
		}
	})
}

func oneWarning(out obj) bool {
	said, _ := out["warnings"].([]any)
	return len(said) == 1
}

// With its grant an agent still hears what waits, and may say that it is blocked.
func TestAnAgentWithItsGrantRepeatsInFull(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, post, ask, question, _ := s.repeated(tm)
		s.mustAsk(tm.maker, w, "Ship?")
		if code, out := s.do(tm.outsider.key, "POST", "/api/v1/posts", post); code != 201 || !oneWarning(out) {
			t.Fatalf("the same post again, with the grant: %d %v, want one warning", code, out)
		}
		ask["waiting"] = true
		if code, out := s.do(tm.outsider.key, "POST", "/api/v1/questions", ask); code != 201 || out["question"] != question {
			t.Fatalf("the same question again, with the grant: %d %v", code, out)
		}
		for _, q := range list(s.thread(w.thread), "questions") {
			if str(q, "id") == question && q["waiting"] != true {
				t.Fatal("the question doesn't say that its agent is blocked")
			}
		}
	})
}

// Nor does it change its question there by asking again.
func TestARemovedAgentChangesNothingByAskingAgain(t *testing.T) {
	onEachDB(t, []string{fEditing}, func(t *testing.T, s *system) {
		tm := s.team()
		w, _, ask, question, grant := s.repeated(tm)
		s.must(s.owner, "DELETE", "/api/v1/grants/"+grant, nil)
		ask["waiting"] = true
		code, _ := s.do(tm.outsider.key, "POST", "/api/v1/questions", ask)
		for _, q := range list(s.thread(w.thread), "questions") {
			if str(q, "id") == question && q["waiting"] == true {
				t.Fatalf("the removed agent's question now says it is blocked (the call answered %d)", code)
			}
		}
	})
}
