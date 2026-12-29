package httpapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel/mention"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestLibraryMentionsOnlyUntilAnswered(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Person(t, "ana")
	mai, _ := h.Person(t, "mai")
	bao, _ := h.Person(t, "bao")
	editor, other := h.Person(t, "eve")
	key, _ := h.Session(t, h.machineOf(t, owner, "home"), "writer")
	in := spec.ShowInput{Title: "Plan", RetryID: "once", Summary: "@mai @bao",
		Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Plan"}`)}}}
	var post spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", key, in, &post)
	h.place(t, owner, post.ThreadID, editor, librarydomain.RoleEdit, librarydomain.ShareIn)
	check := func(who string, want bool) {
		t.Helper()
		row := rowOver(t, h.answer(t, "GET", "/api/v1/library?originals=1", who), post.ThreadID)
		if (row["review_mentions"] == true) != want || (row["needs_you"] == true) != want || row["open_questions"] != float64(0) {
			t.Fatalf("want review=%v, got review_mentions=%v needs_you=%v questions=%v", want, row["review_mentions"], row["needs_you"], row["open_questions"])
		}
	}
	check(token, false)
	must(t, h.Sharing.ProcessMentions(t.Context()))
	check(token, true)
	check(other, false)
	path := "/api/v1/artifacts/" + post.ThreadID + "/mentions/"
	h.mustCall(t, "POST", path+string(mai)+"/decide", token, spec.MentionDecision{}, nil)
	check(token, true)
	h.mustCall(t, "POST", path+string(bao)+"/decide", token, spec.MentionDecision{Allow: true}, nil)
	check(token, false)
}

func TestMentionSettings(t *testing.T) {
	h := newHarness(t)
	_, token := h.Public(t)
	const path = "/api/v1/settings/mentions"
	var got spec.MentionSettings
	h.mustCall(t, "GET", path, token, nil, &got)
	if got.Level != "view" {
		t.Fatalf("default: %q", got.Level)
	}
	for _, level := range []string{"edit", "off", "view"} {
		h.mustCall(t, "POST", path, token, map[string]string{"level": level}, nil)
		h.mustCall(t, "GET", path, token, nil, &got)
		if got.Level != level {
			t.Fatalf("got %q, want %q", got.Level, level)
		}
	}
}

func TestOnlyOwnerCanAnswerAMention(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Person(t, "ana")
	guest, other := h.Person(t, "mai")
	bao, _ := h.Person(t, "bao")
	id, _ := h.sharedNote(t, token, "Trip")
	h.place(t, owner, id, guest, librarydomain.RoleEdit, librarydomain.ShareIn)
	ctx := t.Context()
	reach, err := h.Library.Resolve(ctx, library.Caller{Account: guest}, id, librarydomain.RoleEdit)
	must(t, err)
	posts, err := h.Store.Library().ListPosts(ctx, owner, id)
	must(t, err)
	_, err = h.Library.AddReplyAs(ctx, reach, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: "Please check @bao"})
	must(t, err)
	must(t, h.Sharing.ProcessMentions(ctx))
	path := "/api/v1/artifacts/" + id + "/mentions"
	decide := path + "/" + string(bao) + "/decide"
	var got spec.MentionQuestions
	h.mustCall(t, "GET", path, token, nil, &got)
	if len(got.Items) != 1 || got.Items[0].Person.Handle != "bao" || got.Items[0].ByID != string(guest) || got.Items[0].Excerpt != "Please check @bao" {
		t.Fatalf("got %+v", got)
	}
	if status, _ := h.call(t, "GET", path, other, nil, nil); status != 404 {
		t.Fatalf("member read: %d", status)
	}
	yes := spec.MentionDecision{Allow: true}
	if status, _ := h.call(t, "POST", decide, other, yes, nil); status != 404 {
		t.Fatalf("member allowed: %d", status)
	}
	if status, _ := h.call(t, "POST", path+"/"+madeUp(string(bao))+"/decide", token, yes, nil); status != 404 {
		t.Fatalf("unasked person: %d", status)
	}
	h.mustCall(t, "POST", decide, token, yes, nil)
	h.mustCall(t, "GET", path, token, nil, &got)
	if len(got.Items) != 0 {
		t.Fatal("still asking")
	}
	row, err := h.Store.Sharing().GetSharePerson(ctx, id, bao)
	if err != nil || row.Role != "view" || row.State != "invited" {
		t.Fatalf("invitation: %+v %v", row, err)
	}
}

func TestAgentArtifactPeopleAndTrace(t *testing.T) {
	w := newOwnersArtifact(t)
	must(t, library.WriteTrace(t.Context(), w.Store.Sharing(), library.TraceLine{Owner: w.owner, ArtifactID: w.page, By: library.ByPerson(w.owner), Action: librarydomain.TraceMentionDropped, At: w.Clock.Now()}))
	var page spec.Trace
	w.mustCall(t, "GET", "/api/v1/artifacts/"+w.page+"/trace?limit=1", w.agentKey, nil, &page)
	if len(page.Lines) != 1 || page.Lines[0].Action != "copy_sent" || page.Next != page.Lines[0].Seq {
		t.Errorf("hidden action took a place: %+v", page)
	}
	for _, who := range []string{w.ownerToken, w.eveToken} {
		key, _ := w.Session(t, w.machineOf(t, w.accountOf(t, who), "reader"), "session")
		for _, suffix := range []string{"people", "trace"} {
			path := "/api/v1/artifacts/" + w.page + "/" + suffix
			if got := w.answer(t, "GET", path, key); !strings.HasPrefix(got, "404") {
				t.Errorf("before permission %s: %s", suffix, got)
			}
		}
		w.mustCall(t, "POST", "/api/v1/access/level", who, spec.AccessLevelInput{Level: 4}, nil)
		for _, suffix := range []string{"people", "trace"} {
			got := w.answer(t, "GET", "/api/v1/artifacts/"+w.page+"/"+suffix, key)
			if !strings.HasPrefix(got, "200") || !strings.Contains(got, `"handle":"ana"`) {
				t.Errorf("after permission %s: %s", suffix, got)
			}
			for _, word := range []string{"@example", `"link_id"`, `"subject_id"`, "vm-03", "mention_dropped", "bao"} {
				if strings.Contains(got, word) {
					t.Errorf("%s exposed %s: %s", suffix, word, got)
				}
			}
			if suffix == "people" && !strings.Contains(got, `"handle":"eve","role":"edit"`) {
				t.Errorf("missing editor: %s", got)
			}
		}
	}
}

func TestAgentPostReportsMentions(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Person(t, "ana")
	known, _ := h.Person(t, "bao")
	h.Person(t, "mai")
	id, _ := h.sharedNote(t, token, "Earlier")
	h.place(t, owner, id, known, "view", "in")
	key, _ := h.Session(t, h.machineOf(t, owner, "home"), "writer")
	const in = `{"title":"Plan","retry_id":"once","summary":"@bao @mai @missing @bao","attachments":[{"template":"note","data":{"body":"ok"}}]}`
	for range 2 {
		got := h.answerTo(t, "POST", "/api/v1/posts", key, in)
		if !strings.Contains(got, `"mentions":[{"handle":"bao","state":"invited"},{"handle":"mai","state":"needs_owner"},{"handle":"missing","state":"needs_owner"}]`) {
			t.Errorf("post: %s", got)
		}
		must(t, h.Sharing.ProcessMentions(t.Context()))
	}
}

func TestNeedsOwnerOnlyAsksForAClaimedHandle(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Person(t, "ana")
	h.Person(t, "mai")
	_, lee := h.Member(t, "lee@example.com", spec.RoleMember)
	var profile spec.PeopleSettings
	h.mustCall(t, "GET", "/api/v1/people", lee, nil, &profile)
	if profile.Handle != "" || profile.Suggested != "lee" {
		t.Fatalf("expected @lee to be a suggestion only, got %q and %q", profile.Handle, profile.Suggested)
	}
	key, _ := h.Session(t, h.machineOf(t, owner, "home"), "writer")
	in := spec.ShowInput{Title: "Plan", RetryID: "once", Summary: "Check with @mai and @lee",
		Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Plan"}`)}}}
	var post spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", key, in, &post)
	want := []spec.MentionResult{{Handle: "mai", State: "needs_owner"}, {Handle: "lee", State: "needs_owner"}}
	if !slices.Equal(post.Mentions, want) {
		t.Fatalf("agent receipts: %+v", post.Mentions)
	}
	must(t, h.Sharing.ProcessMentions(t.Context()))
	var questions spec.MentionQuestions
	h.mustCall(t, "GET", "/api/v1/artifacts/"+post.ThreadID+"/mentions", token, nil, &questions)
	if len(questions.Items) != 1 || questions.Items[0].Person.Handle != "mai" {
		t.Fatalf("owner questions: %+v", questions.Items)
	}
}

func TestMentionAskAgainInPeople(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Person(t, "ana")
	mai, other := h.Person(t, "mai")
	key, _ := h.Session(t, h.machineOf(t, owner, "home"), "writer")
	post := func(title string) spec.ShowOutput {
		in := spec.ShowInput{Title: title, RetryID: title, Summary: "@mai", Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Plan"}`)}}}
		var out spec.ShowOutput
		h.mustCall(t, "POST", "/api/v1/posts", key, in, &out)
		must(t, h.Sharing.ProcessMentions(t.Context()))
		return out
	}
	id := post("First").ThreadID
	path := "/api/v1/artifacts/" + id + "/mentions"
	var questions spec.MentionQuestions
	h.mustCall(t, "GET", path, token, nil, &questions)
	if len(questions.Items) != 1 || !questions.Items[0].Remember || questions.Items[0].Level != "view" {
		t.Error("question does not explain that later mentions give view access")
	}
	h.mustCall(t, "POST", path+"/"+string(mai)+"/decide", token, spec.MentionDecision{Allow: true, Remember: true}, nil)
	const settings = "/api/v1/settings/mentions"
	if !strings.Contains(h.answer(t, "GET", settings, token), `"handle":"mai"`) {
		t.Fatal("missing allowed person in Settings")
	}
	if strings.Contains(h.answer(t, "GET", settings, other), `"handle":"mai"`) {
		t.Fatal("another account saw permission")
	}
	input := map[string]string{"forget": string(mai)}
	if status, _ := h.call(t, "POST", settings, key, input, nil); status == 200 {
		t.Fatal("agent changed permission")
	}
	h.mustCall(t, "POST", settings, token, input, nil)
	if strings.Contains(h.answer(t, "GET", settings, token), `"handle":"mai"`) {
		t.Fatal("still allowed")
	}
	if got := post("Next").Mentions; len(got) != 1 || got[0].State != "needs_owner" {
		t.Fatalf("after undo: %+v", got)
	}
}

// wantOwnersQuestion checks that the only question open is the owner's own, about one person.
func wantOwnersQuestion(t *testing.T, items []spec.MentionQuestion, person, place, excerpt string) {
	t.Helper()
	if len(items) != 1 || items[0].ByKind != "owner" || items[0].Place != place || items[0].Excerpt != excerpt || items[0].Person.ID != person || items[0].Remember {
		t.Fatalf("expected just the owner's invitation question, got %+v", items)
	}
}

func TestOwnMentionOffersInvite(t *testing.T) {
	for _, first := range []string{"removed", "editor"} {
		t.Run(first, func(t *testing.T) {
			h := newHarness(t)
			owner, token := h.Person(t, "ana")
			guest, other := h.Person(t, "mai")
			bao, _ := h.Person(t, "bao")
			chi, _ := h.Person(t, "chi")
			id, _ := h.sharedNote(t, token, "Trip")
			ctx := t.Context()
			posts, err := h.Store.Library().ListPosts(ctx, owner, id)
			must(t, err)
			in := spec.ReplyInput{PostID: posts[0].ID, Kind: spec.ReplyNote, Text: "Ask @bao"}
			if first == "editor" {
				h.place(t, owner, id, guest, librarydomain.RoleEdit, librarydomain.ShareIn)
				in.SendID = "editor-mention-1"
				for range 2 { // the second is the same send again
					var sent map[string]any
					h.mustCall(t, "POST", "/api/v1/replies", other, in, &sent)
					if got, has := sent["mentions"]; has {
						t.Fatalf("an editor was told %v about names in the owner's artifact", got)
					}
				}
				must(t, h.Sharing.ProcessMentions(ctx))
			} else {
				c := library.Caller{Account: owner}
				_, err = h.Sharing.Give(ctx, c, id, sharing.GiveInput{To: "@bao", Role: "view"})
				must(t, err)
				_, err = h.Sharing.SetSharePerson(ctx, c, id, string(bao), sharing.PersonSet{Removed: true})
				must(t, err)
			}
			must(t, h.Sharing.Block(ctx, chi, string(owner), true))
			in.Text, in.SendID = "Check @bao @chi @nobody @bao `@mai`", "own-mention-1"
			var receipt struct {
				Reply    string               `json:"reply"`
				Mentions []spec.MentionResult `json:"mentions"`
			}
			h.mustCall(t, "POST", "/api/v1/replies", token, in, &receipt)
			if !slices.Equal(receipt.Mentions, []spec.MentionResult{{Handle: "bao", State: "pending"}, {Handle: "chi", State: "pending"}, {Handle: "nobody", State: "pending"}}) {
				t.Errorf("expected private pending receipts, got %v", receipt.Mentions)
			}
			must(t, h.Sharing.ProcessMentions(ctx))
			retry := receipt
			retry.Mentions = nil
			h.mustCall(t, "POST", "/api/v1/replies", token, in, &retry)
			if len(retry.Mentions) == 0 || !slices.Equal(retry.Mentions, receipt.Mentions) {
				t.Error("retry lost the private receipt")
			}
			path := "/api/v1/artifacts/" + id + "/mentions"
			var got spec.MentionQuestions
			h.mustCall(t, "GET", path, token, nil, &got)
			wantOwnersQuestion(t, got.Items, string(bao), receipt.Reply, "Check @bao @chi @nobody @bao @mai")
			if row, err := h.Store.Sharing().GetSharePerson(ctx, id, bao); err == nil && row.State != librarydomain.ShareRemoved {
				t.Fatal("invited before confirmation")
			}
			h.mustCall(t, "POST", path+"/"+string(bao)+"/decide", token, spec.MentionDecision{Allow: true}, nil)
			row, err := h.Store.Sharing().GetSharePerson(ctx, id, bao)
			must(t, err)
			if row.State != "invited" || row.Role != "view" {
				t.Fatalf("expected view invite, got %+v", row)
			}
			h.mustCall(t, "GET", path, token, nil, &got)
			if len(got.Items) != 0 {
				t.Fatal("question stayed open")
			}
		})
	}
}

func TestOwnAnswerMentionReceipt(t *testing.T) {
	w := newTogether(t)
	x := w.work(t, false)
	var out struct {
		Mentions []spec.MentionResult `json:"mentions"`
	}
	w.mustCall(t, "POST", "/api/v1/questions/"+x.question+"/answer", w.anaToken, spec.AnswerInput{Text: "Ask @mai and @mai, not `@bao`"}, &out)
	if !slices.Equal(out.Mentions, []spec.MentionResult{{Handle: "mai", State: "pending"}}) {
		t.Fatalf("answer mentions: %v", out.Mentions)
	}
}

// Apps before v0.3.14 say with Allow that this one artifact is shared. They
// send the answer alone, and their person agreed to no more than that.
func TestAnOlderAppsAllowIsForOneArtifact(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Person(t, "ana")
	mai, _ := h.Person(t, "mai")
	key, _ := h.Session(t, h.machineOf(t, owner, "home"), "writer")
	in := spec.ShowInput{Title: "Plan", RetryID: "once", Summary: "@mai", Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Plan"}`)}}}
	var post spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", key, in, &post)
	must(t, h.Sharing.ProcessMentions(t.Context()))
	h.mustCall(t, "POST", "/api/v1/artifacts/"+post.ThreadID+"/mentions/"+string(mai)+"/decide", token, map[string]bool{"allow": true}, nil)
	in.Title, in.RetryID = "Next", "twice"
	h.mustCall(t, "POST", "/api/v1/posts", key, in, &post)
	if len(post.Mentions) != 1 || post.Mentions[0].State != "needs_owner" {
		t.Errorf("the next artifact was shared without a question: %+v", post.Mentions)
	}
}

// One text has so many names looked up; the answer says that those after them
// were not, also when the same post is sent again.
func TestThePostSaysWhichNamesWereNotLookedUp(t *testing.T) {
	h := newHarness(t)
	owner, _ := h.Person(t, "ana")
	key, _ := h.Session(t, h.machineOf(t, owner, "home"), "writer")
	post := func(retry string, names int) spec.ShowOutput {
		t.Helper()
		var text strings.Builder
		for i := range names {
			fmt.Fprintf(&text, "@name%d ", i+1)
		}
		var out spec.ShowOutput
		h.mustCall(t, "POST", "/api/v1/posts", key, spec.ShowInput{Title: "Plan", RetryID: retry, NewThread: true, Summary: text.String() + "@name1",
			Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"Plan"}`)}}}, &out)
		return out
	}
	if out := post("full", mention.MaxNames); len(out.Mentions) != mention.MaxNames || len(out.Warnings) != 0 {
		t.Errorf("%d names: %d looked up, %q", mention.MaxNames, len(out.Mentions), out.Warnings)
	}
	for _, when := range []string{"one more", "sent again"} {
		out := post("more", mention.MaxNames+1)
		if len(out.Mentions) != mention.MaxNames || len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "@name201 and the names after it were not looked up") {
			t.Errorf("%s: %d looked up, %q", when, len(out.Mentions), out.Warnings)
		}
	}
}
