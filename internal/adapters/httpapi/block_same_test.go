package httpapi_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// blockWorld is one server where Ana shares with Bao. said is every answer
// Ana got, status and body, without what differs between any two servers.
type blockWorld struct {
	*harness
	ana, bao, eve       kernel.OwnerID
	anaToken, baoToken  string
	first, second, page string // two notes of Ana's, and a public page of the second
	said                []string
}

// varies is ids, times, hashes and links, and the count of all that happened on
// the server, to anybody.
var varies = regexp.MustCompile(`\b[a-z]{1,3}_[a-z0-9]{8,}\b|\b\d{10,}\b|[0-9a-f]{64}|/[ps]/[A-Za-z0-9_-]+|"as_of":\d+`)

func newBlockWorld(t *testing.T) *blockWorld {
	t.Helper()
	w := &blockWorld{harness: newHarness(t)}
	w.ana, w.anaToken = w.Person(t, "ana")
	w.bao, w.baoToken = w.Person(t, "bao")
	w.eve, _ = w.Person(t, "eve")
	w.first, _ = w.sharedNote(t, w.anaToken, "Trip")
	w.Clock.Advance(time.Second) // the library lists the later one first
	w.second, _ = w.sharedNote(t, w.anaToken, "Plan")
	var host spec.ShareHost
	w.mustCall(t, "POST", "/api/v1/share-hosts/here", w.anaToken, nil, &host)
	var page spec.SentCopy
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.second+"/copies", w.anaToken, spec.PublishInput{HostID: host.ID}, &page)
	w.page = page.ID
	return w
}

// asks has Ana make a call and keeps what she reads.
func (w *blockWorld) asks(t *testing.T, method, path, in string) string {
	t.Helper()
	got := method + " " + path + " " + w.answerTo(t, method, path, w.anaToken, in)
	w.said = append(w.said, varies.ReplaceAllString(got, "…"))
	return got
}

// looks is everything Ana can read about who has her two notes.
func (w *blockWorld) looks(t *testing.T) {
	t.Helper()
	must(t, w.Sharing.ProcessMentions(t.Context()))
	for _, id := range []string{w.first, w.second} {
		for _, part := range []string{"/copies", "/sharing", "/trace", "/mentions"} {
			w.asks(t, "GET", "/api/v1/artifacts/"+id+part, "")
		}
	}
	w.asks(t, "GET", "/api/v1/people", "")
	w.asks(t, "GET", "/api/v1/library?originals=1", "")
	kinds, _ := w.kindsAfter(t, w.anaToken, w.second, 0)
	w.said = append(w.said, "events "+kinds)
}

func (w *blockWorld) blocks(t *testing.T) {
	t.Helper()
	must(t, w.Sharing.Block(t.Context(), w.bao, string(w.ana), true))
}

func (w *blockWorld) becomes(t *testing.T, handle string) {
	t.Helper()
	_, err := w.Sharing.SetPeople(t.Context(), w.bao, sharing.PeopleInput{Handle: &handle})
	must(t, err)
}

// writes puts text on Ana's second note, from who.
func (w *blockWorld) writes(t *testing.T, who kernel.OwnerID, text string) {
	t.Helper()
	ctx := t.Context()
	posts, err := w.Store.Library().ListPosts(ctx, w.ana, w.second)
	must(t, err)
	reach, err := w.Library.Resolve(ctx, library.Caller{Account: who}, w.second, librarydomain.RoleEdit)
	must(t, err)
	_, err = w.Library.AddReplyAs(ctx, reach, library.ReplyInput{PostID: posts[0].ID, Kind: "note", Text: text})
	must(t, err)
	must(t, w.Sharing.ProcessMentions(ctx))
}

func (w *blockWorld) removes(t *testing.T) {
	t.Helper()
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.second+"/people", w.anaToken, spec.ShareGiveInput{To: "@bao", Role: spec.RoleView}, nil)
	_, err := w.Sharing.SetSharePerson(t.Context(), library.Caller{Account: w.ana}, w.second, string(w.bao), sharing.PersonSet{Removed: true})
	must(t, err)
}

// nothingFor checks that Bao, who blocked Ana, sees nothing of hers.
func (w *blockWorld) nothingFor(t *testing.T) {
	t.Helper()
	var list spec.SharedList
	w.mustCall(t, "GET", "/api/v1/shared", w.baoToken, nil, &list)
	if len(list.Items) != 0 {
		t.Errorf("it reached who blocked: %+v", list.Items)
	}
}

// typed is Ana typing a handle that is the new one of who blocked her, or
// nobody's.
func (w *blockWorld) typed(t *testing.T, hidden bool) {
	t.Helper()
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.first+"/send", w.anaToken, spec.SendInput{To: "@bao"}, nil)
	w.blocks(t)
	if hidden {
		w.becomes(t, "quiet.place")
	} else {
		w.becomes(t, "somewhere.else")
	}
	for range 2 {
		w.asks(t, "POST", "/api/v1/artifacts/"+w.first+"/send", `{"to":"@quiet.place"}`)
		w.asks(t, "POST", "/api/v1/artifacts/"+w.second+"/send", `{"to":"@Quiet.Place"}`)
		w.asks(t, "POST", "/api/v1/artifacts/"+w.second+"/people", `{"to":"@quiet.place","role":"view"}`)
		w.asks(t, "POST", "/api/v1/copies/"+w.page+"/tell", `{"to":"@quiet.place"}`)
		w.writes(t, w.ana, "Ask @quiet.place")
		w.looks(t)
	}
	for range 4 { // the limit for handles nobody has counts it too
		w.asks(t, "POST", "/api/v1/artifacts/"+w.first+"/send", `{"to":"@quiet.place"}`)
	}
	if all := strings.Join(w.said, "\n"); !strings.Contains(all, "nobody is @quiet.place") || !strings.Contains(all, kernel.ReasonNobodyTooOften) {
		t.Errorf("want nobody, and then the limit:\n%s", all)
	}
	w.nothingFor(t)
}

// pressed is Bao, who is in one note and has a copy of the other, blocking Ana
// from that copy, or from her page under People.
func (w *blockWorld) pressed(t *testing.T, fromCopy bool) {
	t.Helper()
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.second+"/people", w.anaToken, spec.ShareGiveInput{To: "@bao", Role: spec.RoleEdit}, nil)
	w.mustCall(t, "POST", "/api/v1/shared/"+w.second+"/decide", w.baoToken, spec.ShareDecisionInput{Decision: "once"}, nil)
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.first+"/send", w.anaToken, spec.SendInput{To: "@bao"}, nil)
	if fromCopy {
		var list spec.SharedList
		w.mustCall(t, "GET", "/api/v1/shared", w.baoToken, nil, &list)
		for _, it := range list.Items {
			if it.ID != w.second {
				w.mustCall(t, "POST", "/api/v1/shared/"+it.ID+"/decide", w.baoToken, spec.ShareDecisionInput{Decision: "block"}, nil)
			}
		}
	} else {
		w.blocks(t)
	}
	w.nothingFor(t)
	w.looks(t)
}

// ownerAsks is Ana mentioning Bao, whom she removed.
func (w *blockWorld) ownerAsks(t *testing.T, blocked bool) {
	t.Helper()
	w.removes(t)
	w.question(t, w.ana, blocked)
}

// editorAsks is Eve, who may edit, mentioning Bao, who is new there.
func (w *blockWorld) editorAsks(t *testing.T, blocked bool) {
	t.Helper()
	w.place(t, w.ana, w.second, w.eve, librarydomain.RoleEdit, librarydomain.ShareIn)
	w.question(t, w.eve, blocked)
}

// question is by mentioning Bao, who may have blocked Ana, and Ana allowing it.
func (w *blockWorld) question(t *testing.T, by kernel.OwnerID, blocked bool) {
	t.Helper()
	if blocked {
		w.blocks(t)
	}
	w.writes(t, by, "Ask @bao")
	path := "/api/v1/artifacts/" + w.second + "/mentions"
	if got := w.asks(t, "GET", path, ""); strings.Count(got, `"place"`) != 1 {
		t.Errorf("blocked %v: want one question: %s", blocked, got)
	}
	w.looks(t)
	w.Sharing.FinishMail() // Those from before are not counted below.
	mails := w.Mail.Count()
	w.asks(t, "POST", path+"/"+string(w.bao)+"/decide", `{"allow":true}`)
	w.looks(t)
	if !blocked {
		return
	}
	w.nothingFor(t)
	if w.Sharing.FinishMail(); w.Mail.Count() != mails {
		t.Error("who blocked got an email")
	}
}

// becomesAgain is Bao, who blocked Ana, taking another name and another handle,
// and in the end his old handle back.
func (w *blockWorld) becomesAgain(t *testing.T, changes bool) {
	t.Helper()
	bao := "/api/v1/people/" + string(w.bao)
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.first+"/send", w.anaToken, spec.SendInput{To: "@bao"}, nil)
	w.mustCall(t, "POST", bao+"/always", w.anaToken, nil, nil)
	must(t, w.Store.Sharing().AllowMentions(t.Context(), w.ana, w.bao))
	w.blocks(t)
	reads := func() {
		t.Helper()
		w.looks(t)
		for _, path := range []string{bao, "/api/v1/people/find?q=bao", "/api/v1/people/find?q=quiet", "/api/v1/mentions/settings"} {
			w.asks(t, "GET", path, "")
		}
	}
	if changes {
		name := "Quiet Person"
		_, err := w.Sharing.SetPeople(t.Context(), w.bao, sharing.PeopleInput{Name: &name})
		must(t, err)
	}
	reads()
	if changes {
		w.becomes(t, "quiet.place")
	}
	w.Clock.Advance(sharingdomain.HandleChangeEvery)
	if changes {
		w.becomes(t, "bao")
	}
	var err error
	w.anaToken, err = w.SignIn(w.ana)
	must(t, err)
	reads()
	w.asks(t, "POST", "/api/v1/artifacts/"+w.first+"/send", `{"to":"@bao"}`)
	w.asks(t, "POST", "/api/v1/artifacts/"+w.second+"/people", `{"to":"@bao","role":"view"}`)
	w.writes(t, w.ana, "Ask @bao")
	reads()
	if all := strings.Join(w.said, "\n"); strings.Contains(all, "Quiet Person") {
		t.Errorf("the new name shows:\n%s", all)
	}
}

// What Ana reads is the same, answer for answer, in two worlds that differ
// only in something she may not learn.
func TestABlockReadsTheSame(t *testing.T) {
	for name, run := range map[string]func(w *blockWorld, t *testing.T, hidden bool){
		"a handle typed":                     (*blockWorld).typed,
		"where the block was pressed":        (*blockWorld).pressed,
		"who blocked changes and goes back":  (*blockWorld).becomesAgain,
		"the owner mentions who was removed": (*blockWorld).ownerAsks,
		"an editor mentions somebody new":    (*blockWorld).editorAsks,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, b := newBlockWorld(t), newBlockWorld(t)
			run(a, t, true)
			run(b, t, false)
			if len(a.said) != len(b.said) {
				t.Fatalf("%d answers and %d", len(a.said), len(b.said))
			}
			for i := range a.said {
				if a.said[i] != b.said[i] {
					t.Errorf("answer %d tells:\n%s\n%s", i, a.said[i], b.said[i])
				}
			}
		})
	}
}
