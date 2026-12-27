package e2e

// Long opens an artifact itself to Mai and others, on one server: how they
// come in, answer, and go out again.

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

const byMai = "Invited person @mai (can edit)"

// By name, by email and by link: nothing shows before Accept, everything
// after it. Each person decides whether their agents may ask.
func TestPeopleComeInByNameByEmailAndByLink(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		lan, khoa := w.join("lan", "Lan"), w.join("khoa", "Khoa")
		x := long.posts("Checkout plan", "Dates for the checkout.")
		id, at := x.thread, "/api/v1/artifacts/"+x.thread

		long.ok("POST", at+"/people", obj{"to": "@mai", "role": "edit"})
		mai.out("invited, not accepted", id)
		waits := list(mai.ok("GET", "/api/v1/shared?what=copy,page,original", nil), "items")
		if len(waits) != 1 || str(waits[0], "id") != id {
			t.Fatalf("Mai's invitations: %v", waits)
		}
		if tells := [3]string{str(waits[0], "state"), str(waits[0], "title"), str(waits[0], "role")}; tells != [3]string{spec.ShareRequest, "", "edit"} {
			t.Fatalf("Mai's invitation says %q", tells)
		}
		mai.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"})

		long.ok("POST", at+"/people", obj{"to": "lan@acme.dev", "role": "view"})
		invite, email := w.mail.find(t, "lan@acme.dev", regexp.MustCompile(`https?://\S+/invites/([\w-]+)\s`))
		if strings.Contains(email, "Checkout plan") {
			t.Errorf("the email names the artifact: %s", email)
		}
		khoa.gets("an email that was passed on", http.StatusForbidden, "other_address", "POST", "/api/v1/invites/claim", obj{"token": invite})
		lan.ok("POST", "/api/v1/invites/claim", obj{"token": invite})
		lan.out("came by the email, not accepted", id)
		lan.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"})

		link := str(long.ok("POST", at+"/links", obj{"role": "view", "one_person": true, "name": "For Khoa", "send_id": "press-0001"}), "address")
		if look := khoa.ok("POST", "/api/v1/share-links/look", obj{"token": link}); str(look, "title") != "" || str(look, "role") != "view" {
			t.Errorf("the door tells Khoa %v", look)
		}
		khoa.out("only looked at the link", id)
		khoa.ok("POST", "/api/v1/share-links/accept", obj{"token": link})
		bao := w.join("bao", "Bao")
		bao.gets("a link for one person, used", http.StatusConflict, "used", "POST", "/api/v1/share-links/accept", obj{"token": link})

		for _, p := range []*person{mai, lan, khoa} {
			if v := p.opens(id); len(list(v, "posts")) != 1 || !p.lists(id) {
				t.Errorf("@%s gets %v", p.handle, v)
			}
			p.checkAgentSwitch(long, id)
		}
		bao.out("the link was used up", id)
		if got := long.roles(id); got != "khoa view in, lan view in, mai edit in" {
			t.Errorf("Long sees %s", got)
		}
		if got := fmt.Sprint(mai.sharing(id)); strings.Contains(got, "acme.dev") || strings.Contains(got, "For Khoa") || !strings.Contains(got, "khoa") {
			t.Errorf("Mai sees %s, want names, and neither an email nor a link", got)
		}
	})
}

// The agent asks its own person, who can then close access.
func (p *person) checkAgentSwitch(owner *person, id string) {
	p.t.Helper()
	if out, code := p.cadenza("open", id, "--reason", "my human was invited"); code != spec.ExitWaiting || !strings.Contains(out, `"status":"waiting"`) {
		p.t.Fatalf("@%s's agent should ask: exit %d: %s", p.handle, code, out)
	}
	if len(p.requestsFor(id)) != 1 || len(owner.requestsFor(id)) != 0 {
		p.t.Fatalf("only @%s should have the request", p.handle)
	}
	p.ok("POST", "/api/v1/shared-artifacts/"+id+"/agents", obj{"on": false})
	p.theirAgentIsOut(id)
}

// roles is who is on an artifact, sorted.
func (p *person) roles(id string) string {
	p.t.Helper()
	var all []string
	for _, x := range list(p.sharing(id), "people") {
		by, _ := x["person"].(obj)
		all = append(all, str(by, "handle")+" "+str(x, "role")+" "+str(x, "state"))
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

// Whoever answers first counts. The second learns whose answer it was, and
// Long's agent whose words it reads, whatever Mai calls herself.
func TestTheFirstOfTwoAnswersCounts(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		x := long.posts("Checkout plan", "Dates.")
		long.lets(mai, x.thread, "edit")
		first, second := long.asks(x, "Ship on Friday?"), long.asks(x, "Two trucks?")
		mai.ok("POST", "/api/v1/questions/"+first+"/answer", obj{"text": "Monday"})
		if e := long.gets("Long, second", http.StatusConflict, "just_answered", "POST", "/api/v1/questions/"+first+"/answer", obj{"text": "Friday"}); !strings.Contains(str(e, "message"), "just answered") {
			t.Errorf("Long reads %v", e)
		}
		long.ok("POST", "/api/v1/questions/"+second+"/answer", obj{"text": "One"})
		mai.gets("Mai, second", http.StatusConflict, "just_answered", "POST", "/api/v1/questions/"+second+"/answer", obj{"text": "Two"})

		if a := long.hears(first); str(a, "text") != byMai+" answered: Monday" || str(a, "from") != byMai {
			t.Errorf("the agent hears of Mai: %v", a)
		}
		if a := long.hears(second); str(a, "text") != "One" || str(a, "from") != "" {
			t.Errorf("the agent hears of Long: %v", a)
		}
		out, _ := long.cadenza("open", x.thread)
		if !strings.Contains(out, byMai) || strings.Contains(out, "Long, your human") {
			t.Errorf("the artifact as the agent reads it: %s", out)
		}
	})
}

// atOnce runs both when both are ready, and waits for both.
func atOnce(one, two func()) {
	start, both := make(chan struct{}), sync.WaitGroup{}
	for _, f := range []func(){one, two} {
		both.Go(func() { <-start; f() })
	}
	close(start)
	both.Wait()
}

// Two answers at the same moment: one counts, and the agent hears that one.
func TestTwoAnswersAtOnce(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		x := w.long.posts("Checkout plan", "Dates.")
		w.long.lets(w.mai, x.thread, "edit")
		for i := range 8 {
			q := w.long.asks(x, fmt.Sprintf("Question %d?", i))
			var long, mai int
			atOnce(
				func() {
					long, _ = w.long.do(w.long.owner, "POST", "/api/v1/questions/"+q+"/answer", obj{"text": "by Long"})
				},
				func() {
					mai, _ = w.mai.do(w.mai.owner, "POST", "/api/v1/questions/"+q+"/answer", obj{"text": "by Mai"})
				})
			want := "by Long"
			if mai < 300 {
				want = byMai + " answered: by Mai"
			}
			if (long < 300) == (mai < 300) || max(long, mai) != http.StatusConflict {
				t.Fatalf("Long got %d and Mai %d, want one answer and one conflict", long, mai)
			}
			if a := w.long.hears(q); str(a, "text") != want {
				t.Fatalf("the agent hears %v, want %q", a, want)
			}
		}
	})
}

// Mai puts a version back and attaches an artifact of Long's for his agents.
// What is hidden is not hers to attach, and what she attached goes with her.
func TestMaiPutsBackAndAttaches(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		x := long.posts("Checkout plan", "The first dates.")
		two := long.posts("Checkout plan", "The second dates.", "--artifact", x.thread)
		long.lets(mai, x.thread, "edit")
		back := "/api/v1/artifacts/" + x.thread + "/put-back"
		mai.gets("from a version she has not seen the end of", http.StatusConflict, "", "POST", back, obj{"version": 1, "base_version": 1})
		mai.ok("POST", back, obj{"version": 1, "base_version": 2})
		posts := list(long.opens(x.thread), "posts")
		last := posts[len(posts)-1]
		if by, _ := last["author"].(obj); len(posts) != 3 || !strings.Contains(str(last, "summary")+fmt.Sprint(last), "restored_from:1") || str(by, "handle") != "mai" {
			t.Fatalf("after putting back: %v", last)
		}

		prices, hidden := long.note("Price list"), long.note("Salaries")
		long.lets(mai, prices, "view")
		long.lets(mai, hidden, "view")
		long.setLevel(spec.LevelOwnWork)
		long.ok("POST", "/api/v1/artifacts/"+hidden+"/access", obj{"rule": spec.RuleFollow, "hidden": true})
		comment := func(id string) obj {
			return obj{"post_id": two.post, "kind": "note", "text": "Look at this.", "artifacts": []string{id}}
		}
		mai.gets("something hidden", http.StatusForbidden, "owner_only", "POST", "/api/v1/replies", comment(hidden))
		mai.gets("something of her own", http.StatusNotFound, "", "POST", "/api/v1/replies", comment(mai.note("Mine")))
		reads := func(id string) bool {
			_, code := long.cadenza("open", id, "--reason", "it was attached")
			return code == spec.ExitOK
		}
		if reads(prices) {
			t.Fatal("the agent reads the price list before it is attached")
		}
		mai.ok("POST", "/api/v1/replies", comment(prices))
		if !reads(prices) || reads(hidden) {
			t.Fatal("attached by Mai: the agent reads the price list, and nothing hidden")
		}
		long.ok("POST", long.on(x.thread, mai), obj{"removed": true})
		if reads(prices) {
			t.Error("Mai is out, and what she attached is still open to the agent")
		}
		mai.out("removed", x.thread)
		mai.opens(prices)
	})
}

// note writes a note of the person's own that follows their access level, and
// returns its id.
func (p *person) note(title string) string {
	p.t.Helper()
	p.newNotesFollowLevel()
	d := p.ok("POST", "/api/v1/drafts", obj{"title": title, "body": "# " + title})
	return str(p.ok("POST", "/api/v1/drafts/"+str(d, "id")+"/publish", nil), "artifact_id")
}

// Another role counts at once. Leaving, Remove and Block, by either of them,
// close the artifact, and an open link lets nobody of those back in.
func TestRolesLeavingAndBlocking(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		x := long.posts("Checkout plan", "Dates.")
		id, at := x.thread, "/api/v1/artifacts/"+x.thread
		link := str(long.ok("POST", at+"/links", obj{"role": "view", "send_id": "press-0001"}), "address")
		accept := func(p *person) (int, obj) {
			return p.do(p.owner, "POST", "/api/v1/share-links/accept", obj{"token": link})
		}
		long.lets(mai, id, "view")
		say := obj{"post_id": x.post, "kind": "note", "text": "Eleven days."}
		mai.gets("a comment with Can view", http.StatusNotFound, "", "POST", "/api/v1/replies", say)
		long.ok("POST", long.on(id, mai), obj{"role": "edit"})
		mai.ok("POST", "/api/v1/replies", say)
		long.ok("POST", long.on(id, mai), obj{"role": "view"})
		mai.gets("a comment after she may only view", http.StatusNotFound, "", "POST", "/api/v1/replies", say)
		mai.opens(id)

		mai.ok("DELETE", "/api/v1/shared-artifacts/"+id, nil)
		mai.out("left", id)
		long.lets(mai, id, "edit")
		long.ok("POST", long.on(id, mai), obj{"removed": true})
		if code, out := accept(mai); code != http.StatusNotFound {
			t.Fatalf("Mai was removed, and the open link says %d %v", code, out)
		}
		mai.out("removed, with the link in her hand", id)

		lan := w.join("lan", "Lan")
		if code, out := accept(lan); code >= 300 {
			t.Fatalf("Lan with the same link: %d %v", code, out)
		}
		long.ok("POST", "/api/v1/people/"+idIn(long.on(id, lan))+"/block", nil)
		lan.out("blocked", id)
		if code, _ := accept(lan); code != http.StatusNotFound {
			t.Errorf("blocked, and the link says %d", code)
		}

		khoa := w.join("khoa", "Khoa")
		long.lets(khoa, id, "edit")
		owner, _ := khoa.sharing(id)["owner"].(obj)
		khoa.ok("POST", "/api/v1/people/"+str(owner, "id")+"/block", nil)
		khoa.out("blocked Long", id)
		again := long.ok("POST", at+"/people", obj{"to": "@khoa", "role": "edit"})
		if with, _ := again["with"].(obj); str(with, "state") != "invited" {
			t.Errorf("Long is told of the block: %v", again)
		}
		khoa.out("invited again by who they blocked", id)
	})
}

func idIn(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// Delete puts everybody out and closes the links. Undo brings the artifact
// and its trace back for Long alone.
func TestDeleteAndUndoLetNobodyBackIn(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		x := long.posts("Checkout plan", "Dates.")
		id, at := x.thread, "/api/v1/artifacts/"+x.thread
		link := str(long.ok("POST", at+"/links", obj{"role": "edit", "send_id": "press-0001"}), "address")
		mai.ok("POST", "/api/v1/share-links/accept", obj{"token": link})
		mai.ok("POST", "/api/v1/replies", obj{"post_id": x.post, "kind": "note", "text": "Eleven days."})
		long.ok("DELETE", at, nil)
		mai.out("deleted", id)
		long.ok("POST", at+"/restore", nil)
		if v := long.opens(id); len(list(v, "replies")) != 1 {
			t.Errorf("restored without Mai's comment: %v", v)
		}
		mai.out("restored", id)
		if got := long.roles(id); strings.Contains(got, " in") {
			t.Errorf("after Undo: %s", got)
		}
		for _, p := range []*person{mai, w.join("lan", "Lan")} {
			p.gets("the link after Undo", http.StatusNotFound, "", "POST", "/api/v1/share-links/accept", obj{"token": link})
		}
		want := []string{"agent version", "@long link_made", "@mai person_joined", "@mai commented", "@long deleted", "@long restored"}
		got := long.did(id)
		for _, word := range want {
			i := slices.Index(got, word)
			if i < 0 {
				t.Fatalf("the trace %q lacks %q, or has it out of order", long.did(id), word)
			}
			got = got[i+1:]
		}
	})
}

// Mai writes in the same moment she is put out, in every way she can write and
// every way she can go. What she was told is stored is there once and in the
// trace, before the line that puts her out; what was refused is nowhere, and
// nothing she does later counts.
func TestWritingWhileSheIsPutOut(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		ways := map[string]func(id, person string){
			"remove": func(_, person string) { long.do(long.owner, "POST", person, obj{"removed": true}) },
			"view":   func(_, person string) { long.do(long.owner, "POST", person, obj{"role": "view"}) },
			"leave":  func(id, _ string) { mai.do(mai.owner, "DELETE", "/api/v1/shared-artifacts/"+id, nil) },
			"delete": func(id, _ string) { long.do(long.owner, "DELETE", "/api/v1/artifacts/"+id, nil) },
		}
		for how, goes := range ways {
			for i := range 3 {
				w.putOutWhile(fmt.Sprintf("%s, comment %d", how, i), goes, how == "delete", "commented", func(x work, _ string) (string, any) {
					return "/api/v1/replies", obj{"post_id": x.post, "kind": "note", "text": "Eleven days."}
				})
				w.putOutWhile(fmt.Sprintf("%s, answer %d", how, i), goes, how == "delete", "answered", func(_ work, q string) (string, any) {
					return "/api/v1/questions/" + q + "/answer", obj{"text": "Monday"}
				})
				w.putOutWhile(fmt.Sprintf("%s, put back %d", how, i), goes, how == "delete", "put_back", func(x work, _ string) (string, any) {
					return "/api/v1/artifacts/" + x.thread + "/put-back", obj{"version": 1, "base_version": 2}
				})
			}
		}
	})
}

// putOutWhile is one round of TestWritingWhileSheIsPutOut on a new artifact.
func (w *town) putOutWhile(what string, goes func(id, person string), deleted bool, word string, write func(work, string) (string, any)) {
	w.t.Helper()
	x := w.long.posts("Checkout plan", what)
	two := w.long.posts("Checkout plan", what+", again", "--artifact", x.thread)
	q := w.long.asks(two, "Ship on Friday?")
	w.long.lets(w.mai, x.thread, "edit")
	person := w.long.on(x.thread, w.mai)
	path, in := write(two, q)
	var code int
	atOnce(func() { goes(x.thread, person) }, func() { code, _ = w.mai.do(w.mai.owner, "POST", path, in) })
	if code >= 300 && code != http.StatusNotFound {
		w.t.Fatalf("%s: Mai got %d, want it stored or not found", what, code)
	}
	if late, _ := w.mai.do(w.mai.owner, "POST", path, in); late != http.StatusNotFound {
		w.t.Fatalf("%s: once she is out she gets %d, want not found", what, late)
	}
	if deleted {
		w.long.ok("POST", "/api/v1/artifacts/"+x.thread+"/restore", nil)
	}
	want := 0
	if code < 300 {
		want = 1
	}
	v := w.long.opens(x.thread)
	stored := len(list(v, "replies")) + len(list(v, "posts")) - 2
	traced, out := 0, false
	for _, l := range w.long.did(x.thread) {
		switch l {
		case "@long person_removed", "@long role_changed", "@mai person_left", "@long deleted":
			out = true
		case "@mai " + word:
			traced++
			if out {
				w.t.Fatalf("%s: stored after she was out: %q", what, w.long.did(x.thread))
			}
		}
	}
	if !out {
		w.t.Fatalf("%s: the trace doesn't say she is out: %q", what, w.long.did(x.thread))
	}
	if stored != want || traced != want {
		w.t.Fatalf("%s: Mai got %d, and there are %d things of hers and %d lines, want %d", what, code, stored, traced, want)
	}
}

// Several people with one link for one person, all at once: one is in.
func TestOneOfManyGetsALinkForOnePerson(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		x := w.long.posts("Checkout plan", "Dates.")
		link := str(w.long.ok("POST", "/api/v1/artifacts/"+x.thread+"/links", obj{"role": "edit", "one_person": true, "send_id": "press-0001"}), "address")
		people := []*person{w.mai, w.join("lan", "Lan"), w.join("khoa", "Khoa"), w.join("bao", "Bao")}
		codes := make([]int, len(people))
		start, all := make(chan struct{}), sync.WaitGroup{}
		for i, p := range people {
			all.Go(func() {
				<-start
				codes[i], _ = p.do(p.owner, "POST", "/api/v1/share-links/accept", obj{"token": link})
			})
		}
		close(start)
		all.Wait()
		in := ""
		for i, p := range people {
			switch codes[i] {
			case http.StatusOK:
				in += p.handle + " edit in"
				p.opens(x.thread)
			case http.StatusConflict:
				p.out("somebody else was first", x.thread)
			default:
				t.Errorf("@%s got %d", p.handle, codes[i])
			}
		}
		if got := w.long.roles(x.thread); got != in {
			t.Errorf("Long sees %q, and %q was let in", got, in)
		}
	})
}

// needsRow skips a case for a part that this server doesn't have yet: row is
// its number in the plan of Share, call what it brings.
func needsRow(t *testing.T, row, call string) {
	t.Helper()
	if !slices.ContainsFunc(spec.Endpoints, func(e spec.Endpoint) bool { return e.Name == call }) {
		t.Skipf("row %s: this server has no %s yet", row, call)
	}
}

// Mai writes in Long's note. A text made from an older version is refused, and
// so is one that arrives while she is put out: Long's text is never lost.
func TestMaiWritesInLongsNote(t *testing.T) {
	needsRow(t, "2.12", "note-save")
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		id := long.note("Offer")
		note := "/api/v1/artifacts/" + id + "/note"
		save := func(base int, text string) obj { return obj{"base_version": base, "body": "# Offer\n\n" + text} }
		long.lets(mai, id, "view")
		mai.gets("a save with Can view", http.StatusNotFound, "", "POST", note, save(1, "Ten days."))
		long.ok("POST", long.on(id, mai), obj{"role": "edit"})
		mai.ok("POST", note, save(1, "Ten days."))
		mai.gets("from the version before", http.StatusConflict, "stale", "POST", note, save(1, "Twelve days."))
		if got := long.ok("GET", note, nil); !strings.Contains(str(got, "body"), "Ten days.") || got["version"] != float64(2) {
			t.Errorf("Long reads %v", got)
		}
		person := long.on(id, mai)
		var code int
		atOnce(func() { long.do(long.owner, "POST", person, obj{"removed": true}) },
			func() { code, _ = mai.do(mai.owner, "POST", note, save(2, "Eleven days.")) })
		if code >= 300 && code != http.StatusNotFound {
			t.Fatalf("a save during the removal: %d", code)
		}
		mai.out("removed", id)
		if stored := strings.Contains(str(long.ok("GET", note, nil), "body"), "Eleven days."); stored != (code < 300) {
			t.Errorf("Mai was told %d, and her text is stored: %v", code, stored)
		}
	})
}
