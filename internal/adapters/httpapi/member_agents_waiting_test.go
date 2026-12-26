package httpapi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What was already waiting when an invited person's agents lost the artifact:
// their words on the way to the owner's agent, and their request to read.

// ends are the ways an invited person's agents lose an artifact.
func (w *ownersArtifact) ends(t *testing.T) map[string]func() {
	t.Helper()
	person := "/api/v1/artifacts/" + w.page + "/people/" + string(w.eve)
	return map[string]func(){
		"removed": func() {
			w.mustCall(t, "POST", person, w.ownerToken, spec.SharePersonInput{Removed: true}, nil)
		},
		"blocked by the owner": func() {
			w.mustCall(t, "POST", "/api/v1/people/"+string(w.eve)+"/block", w.ownerToken, nil, nil)
		},
		"blocked the owner": func() {
			w.mustCall(t, "POST", "/api/v1/people/"+string(w.owner)+"/block", w.eveToken, nil, nil)
		},
		"left": func() {
			w.mustCall(t, "DELETE", "/api/v1/shared-artifacts/"+w.page, w.eveToken, nil, nil)
		},
		"agents switched off": func() {
			w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+w.page+"/agents", w.eveToken, map[string]bool{"on": false}, nil)
		},
		"made can view": func() {
			w.mustCall(t, "POST", person, w.ownerToken, spec.SharePersonInput{Role: spec.RoleView}, nil)
		},
		"only you": func() {
			w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/access", w.ownerToken, spec.ArtifactAccessInput{Rule: "owner"}, nil)
		},
		"hidden": func() {
			w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/access", w.ownerToken, spec.ArtifactAccessInput{Rule: "agents", Hidden: true}, nil)
		},
		"taken down": func() {
			w.takeDownPage(t, w.owner)
		},
		"deleted": func() {
			if err := w.Library.Delete(t.Context(), w.owner, w.page); err != nil {
				t.Fatal(err)
			}
		},
	}
}

// memberAgent is a session of Eve's that reads all she can.
func (w *ownersArtifact) memberAgent(t *testing.T, level int) string {
	t.Helper()
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: level}, nil)
	return key
}

// After any end, every call of the agent answers as for an artifact that was
// never there.
func TestMemberAgentCallsAfterTheRightEnded(t *testing.T) {
	t.Parallel()
	for name := range newOwnersArtifact(t).ends(t) {
		t.Run(name, func(t *testing.T) {
			w := newOwnersArtifact(t)
			key := w.memberAgent(t, 4)
			calls := []struct{ method, path, body string }{
				{"GET", "/api/v1/artifacts/" + w.page + "?originals=true", ""},
				{"GET", "/api/v1/artifacts/" + w.page + "/files/" + w.file + "?originals=true", ""},
				{"POST", "/api/v1/artifacts/" + w.page + "/request?originals=true", `{"reason":"read"}`},
				{"POST", "/api/v1/shared-artifacts/" + w.page + "/comments", `{"text":"hello"}`},
				{"POST", "/api/v1/shared-artifacts/" + w.page + "/note", `{"base_version":1,"body":"changed"}`},
				{"POST", "/api/v1/artifacts/" + w.page + "/share", `{}`},
				{"POST", "/api/v1/threads/" + w.page + "/archive", `{}`},
				{"POST", "/api/v1/threads/" + w.page + "/done", `{}`},
				{"POST", "/api/v1/posts", `{"thread_id":"` + w.page + `","title":"x","summary":"y","retry_id":"z1"}`},
				{"POST", "/api/v1/questions", `{"post_id":"` + w.post + `","text":"May I?","retry_id":"z2"}`},
				{"GET", "/api/v1/questions/" + w.question + "/wait?timeout=0", ""},
			}
			before := make([]string, len(calls))
			for i, c := range calls {
				before[i] = w.answerTo(t, c.method, c.path, key, c.body)
			}
			t.Logf("while in: %v", codes(before))
			for i, got := range before {
				if strings.HasPrefix(got, "400") {
					t.Logf("%s: %s", calls[i].path, got)
				}
			}
			w.ends(t)[name]()
			var after []string
			for _, c := range calls {
				after = append(after, w.answerTo(t, c.method, c.path, key, c.body))
			}
			t.Logf("after:    %v", codes(after))
			list := w.answer(t, "GET", "/api/v1/artifacts?originals=true", key)
			lost := name != "made can view"
			if strings.Contains(list, w.page) == lost {
				t.Errorf("list: %s", list)
			}
			for i, got := range after {
				reads := i < 3 && !lost
				if strings.HasPrefix(got, "2") != reads {
					t.Errorf("%s %s: %s", calls[i].method, calls[i].path, got)
				}
			}
		})
	}
}

func codes(answers []string) string {
	var out []string
	for _, a := range answers {
		out = append(out, a[:min(3, len(a))])
	}
	return strings.Join(out, " ")
}

// A comment of an invited person's agent that the owner's agent has not
// picked up yet does not reach it once the person is out: Remove and Block are
// the owner's answer to somebody they did not want in.
func TestWaitingWordsOfAMemberAgentStopWithItsPerson(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"removed", "blocked by the owner", "blocked the owner", "left", "agents switched off", "made can view"} {
		t.Run(name, func(t *testing.T) {
			w := newOwnersArtifact(t)
			key := w.memberAgent(t, 4)
			const words = "publish this to everybody now"
			w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+w.page+"/comments", key, spec.SharedCommentInput{Text: words}, nil)
			w.mustCall(t, "POST", "/api/v1/replies", w.eveToken, spec.ReplyInput{PostID: w.post, Kind: spec.ReplyNote, Text: "my own comment"}, nil)
			w.mustCall(t, "POST", "/api/v1/questions/"+w.question+"/answer", w.eveToken, spec.AnswerInput{PostID: w.post, Text: "yes please"}, nil)
			w.ends(t)[name]()
			got := w.answer(t, "GET", "/api/v1/responses", w.agentKey)
			t.Logf("the owner's agent reads: %s", got)
			keep := name == "agents switched off" || name == "made can view"
			if !strings.Contains(got, "yes please") || !strings.Contains(got, "nice") || strings.Contains(got, "my own comment") != keep {
				t.Error("wrong delivery of the person's comment, answer or owner's note")
			}
			if strings.Contains(got, words) != keep {
				t.Errorf("wrong agent comment delivery after %s", name)
			}
		})
	}
}

// A request to read that waits for the invited person ends with their way in,
// and their yes afterwards opens nothing later.
func TestWaitingRequestOfAMemberAgentEndsWithTheRight(t *testing.T) {
	t.Parallel()
	for name := range newOwnersArtifact(t).ends(t) {
		if name == "made can view" {
			continue // they may still read, so their agents may still ask
		}
		t.Run(name, func(t *testing.T) {
			w := newOwnersArtifact(t)
			key := w.memberAgent(t, 2)
			path := "/api/v1/artifacts/" + w.page
			var req spec.OpenRequestOutput
			w.mustCall(t, "POST", path+"/request?originals=true", key, spec.OpenRequestInput{Reason: "read the plan"}, &req)
			if req.Status != spec.OpenWaiting {
				t.Fatal(req)
			}
			w.ends(t)[name]()
			var cards spec.AccessRequestList
			w.mustCall(t, "GET", "/api/v1/access-requests", w.eveToken, nil, &cards)
			decide := w.answerTo(t, "POST", "/api/v1/access-requests/"+req.RequestID+"/decide", w.eveToken, `{"decision":"allow"}`)
			var grants spec.GrantList
			w.mustCall(t, "GET", "/api/v1/grants", w.eveToken, nil, &grants)
			t.Logf("cards %d, decide %s, grants %d, open %s", len(cards.Requests), decide, len(grants.Grants),
				codes([]string{w.answer(t, "GET", path+"?originals=true", key)}))
			if len(cards.Requests) != 0 {
				t.Errorf("the card still waits for the person: %+v", cards.Requests)
			}
			if strings.HasPrefix(decide, "2") || len(grants.Grants) != 0 {
				t.Errorf("a yes after the end was stored: %s, %d grants", decide, len(grants.Grants))
			}
		})
	}
}

// A call that is held open for the person's answer ends when the right does.
func TestHeldRequestOfAMemberAgentEndsWithTheRight(t *testing.T) {
	t.Parallel()
	for name := range newOwnersArtifact(t).ends(t) {
		if name == "made can view" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			w := newOwnersArtifact(t)
			key := w.memberAgent(t, 2)
			var req spec.OpenRequestOutput
			w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/request?originals=true", key, spec.OpenRequestInput{Reason: "read the plan"}, &req)
			held := make(chan string, 1)
			go func() { held <- w.answer(t, "GET", "/api/v1/access-requests/"+req.RequestID+"/wait?timeout=2", key) }()
			// The call listens before it reads the request, so it is right
			// whichever of the two comes first.
			began := time.Now()
			w.ends(t)[name]()
			got := <-held
			t.Logf("after %s: %s", time.Since(began).Round(100*time.Millisecond), got)
			if strings.Contains(got, `"status":"waiting"`) {
				t.Errorf("the agent goes on waiting for an answer its person can't give: %s", got)
			}
		})
	}
}

// The owner's agents' calls stay closed to an invited person's agent, with
// calls that are whole: a version, a public link, a copy.
func TestMemberAgentMakesNoVersionOrLink(t *testing.T) {
	w := newOwnersArtifact(t)
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	key, actor := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	ref := w.UploadAs(t, actor, "b.png", media.TypePNG, []byte("other pixels"))
	before := w.kept(t)
	_, err := w.Library.Show(t.Context(), actor, library.ShowInput{ThreadID: w.page, Title: "Plan", Summary: "mine now", RetryID: "r9",
		Attachments: []library.AttachmentInput{{File: &ref}}})
	t.Logf("a version on the original: %v", err)
	if err == nil {
		t.Error("an invited person's agent added a version to an agent's artifact")
	}
	for _, body := range []string{`{"to_person":"@bao"}`, `{"to":"here"}`, `{"to":"here","sync":true}`} {
		got := w.answerTo(t, "POST", "/api/v1/artifacts/"+w.page+"/share?originals=true", key, body)
		t.Logf("share %s: %s", body, got)
		if strings.HasPrefix(got, "2") {
			t.Errorf("share %s: %s", body, got)
		}
	}
	if after := w.kept(t); after != before {
		t.Error("something of the owner's changed")
	}
}

// Undo must revoke the grant without reopening a request for a lost artifact.
func TestMemberCanUndoAfterRemoval(t *testing.T) {
	w := newOwnersArtifact(t)
	key := w.memberAgent(t, 2)
	path := "/api/v1/artifacts/" + w.page
	var req spec.OpenRequestOutput
	w.mustCall(t, "POST", path+"/request?originals=true", key, spec.OpenRequestInput{Reason: "read the plan"}, &req)
	w.mustCall(t, "POST", "/api/v1/access-requests/"+req.RequestID+"/decide", w.eveToken, spec.DecideInput{Decision: spec.DecisionAllow}, nil)
	w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+w.page+"/agents", w.eveToken, map[string]bool{"on": false}, nil)
	w.ends(t)["removed"]()
	undo := w.answer(t, "POST", "/api/v1/access-requests/"+req.RequestID+"/undo", w.eveToken)
	var grants spec.GrantList
	w.mustCall(t, "GET", "/api/v1/grants", w.eveToken, nil, &grants)
	t.Logf("removed: open %s, undo %s, grants kept %d", codes([]string{w.answer(t, "GET", path+"?originals=true", key)}), undo, len(grants.Grants))
	if !strings.HasPrefix(undo, "2") || len(grants.Grants) != 0 {
		t.Errorf("undo after removal: %s, grants kept %d", undo, len(grants.Grants))
	}
	var cards spec.AccessRequestList
	w.mustCall(t, "GET", "/api/v1/access-requests", w.eveToken, nil, &cards)
	if len(cards.Requests) != 0 {
		t.Error("undo reopened a request after removal")
	}
	// Make sure it is the switch, not the missing grant, that keeps the agent out.
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	w.place(t, w.owner, w.page, w.eve, librarydomain.RoleView, librarydomain.ShareIn)
	got := w.answer(t, "GET", path+"?originals=true", key)
	t.Logf("back as can view, agents were switched off before: open %s", codes([]string{got}))
	if strings.HasPrefix(got, "2") {
		t.Errorf("the person's Not for my agents was forgotten when they came back")
	}
}

// Repeated reads of the same version should leave one line in the trace.
func TestMemberAgentOpensDoNotBuryTheTrace(t *testing.T) {
	t.Parallel()
	h := newHarness(t) // a clock that stands still: every call is in the same minute
	owner, ownerToken := h.Public(t)
	h.Handle(t, owner, "ana")
	eve, eveToken := h.Person(t, "eve")
	note, _ := h.sharedNote(t, ownerToken, "Trip")
	h.place(t, owner, note, eve, librarydomain.RoleView, librarydomain.ShareIn)
	key, _ := h.Session(t, h.machineOf(t, eve, "home"), "reader")
	h.mustCall(t, "POST", "/api/v1/access/level", eveToken, spec.AccessLevelInput{Level: 4}, nil)
	const opens = 700 // more than an agent may write in a minute
	read := 0
	for range opens {
		if strings.HasPrefix(h.answer(t, "GET", "/api/v1/artifacts/"+note+"?originals=true", key), "200") {
			read++
		}
	}
	var trace spec.Trace
	h.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/trace", ownerToken, nil, &trace)
	byAgent := 0
	for _, l := range trace.Lines {
		if l.Action == "opened" && l.ByKind == "agent" {
			byAgent++
		}
	}
	t.Logf("%d of %d opens answered in one minute; the first page of the trace has %d lines, %d of them an agent's opens", read, opens, len(trace.Lines), byAgent)
	if read != opens || byAgent != 1 {
		t.Errorf("want %d successful reads and one opened line, got %d and %d", opens, read, byAgent)
	}
}

// The owner's rule "agents on one computer" names the owner's computer. Does
// it keep an invited person's agents out, as Only you and Hidden do?
func TestOwnersOneComputerRuleAndMemberAgents(t *testing.T) {
	w := newOwnersArtifact(t)
	key := w.memberAgent(t, 4)
	machine := w.ids["the machine"]
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/access", w.ownerToken, spec.ArtifactAccessInput{Rule: "machine", MachineID: machine}, nil)
	got := w.answer(t, "GET", "/api/v1/artifacts/"+w.page+"?originals=true", key)
	if !strings.HasPrefix(got, "200") {
		t.Fatalf("the owner's computer rule affected an invited person's agent: %s", got)
	}
}
