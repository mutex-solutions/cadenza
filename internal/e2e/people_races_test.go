package e2e

// What two people do to one artifact in the same moment, where the parts of
// Share meet: a picture and a save beside a removal, Accept beside a link that
// closes, and Accept beside Remove.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// Mai saves Long's note with a picture of hers in the moment she is put out or
// may only view. What she was told is stored is there with its picture; what
// was refused left neither text nor picture with Long, and later she gets none
// of it by the artifact.
func TestAPictureWhileSheIsPutOut(t *testing.T) {
	needsRow(t, "2.12", "note-save")
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		ways := map[string]func(id, person string){
			"remove": func(_, person string) { long.do(long.owner, "POST", person, obj{"removed": true}) },
			"view":   func(_, person string) { long.do(long.owner, "POST", person, obj{"role": "view"}) },
			"leave":  func(id, _ string) { mai.do(mai.owner, "DELETE", "/api/v1/shared-artifacts/"+id, nil) },
		}
		for how, goes := range ways {
			for i := range 4 {
				what := fmt.Sprintf("%s %d", how, i)
				id := long.note("Offer " + what)
				long.lets(mai, id, "edit")
				person := long.on(id, mai)
				pic := uploadAsOwner(t, mai.system, "pic.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "+what))
				save := obj{"base_version": 1, "body": "# Offer\n\n![pic](file:" + pic.SHA256 + ")\n\nEleven days.", "files": []media.FileRef{pic}}
				note, file := "/api/v1/artifacts/"+id+"/note", "/api/v1/artifacts/"+id+"/files/"+pic.SHA256
				var code int
				atOnce(func() { goes(id, person) }, func() { code, _ = mai.do(mai.owner, "POST", note, save) })
				if code >= 300 && code != http.StatusNotFound {
					t.Fatalf("%s: Mai got %d, want it stored or not found", what, code)
				}
				if late, _ := mai.do(mai.owner, "POST", note, obj{"base_version": 2, "body": "# Offer\n\nLate."}); late != http.StatusNotFound {
					t.Fatalf("%s: once she can't edit she saves with %d", what, late)
				}
				stored := strings.Contains(str(long.ok("GET", note, nil), "body"), "Eleven days.")
				has, _ := long.do(long.owner, "GET", file, nil)
				if stored != (code < 300) || (has < 300) != stored {
					t.Fatalf("%s: Mai was told %d; her text is stored: %v; Long gets her picture with %d", what, code, stored, has)
				}
				if how == "view" {
					continue
				}
				mai.out(what, id)
				if got, _ := mai.do(mai.owner, "GET", file, nil); got != http.StatusNotFound {
					t.Fatalf("%s: she is out and gets the picture by the artifact with %d", what, got)
				}
			}
		}
	})
}

// Lan accepts a link in the moment Long switches it off, deletes it, gives it
// a new address or deletes the artifact. Whoever was told they are in is in and
// on Long's list; whoever was refused has nothing.
func TestAcceptingWhileTheLinkCloses(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, lan := w.long, w.join("lan", "Lan")
		ways := map[string]func(id, link, address string){
			"off":    func(_, link, _ string) { long.do(long.owner, "POST", "/api/v1/share-links/"+link, obj{"on": false}) },
			"delete": func(_, link, _ string) { long.do(long.owner, "DELETE", "/api/v1/share-links/"+link, nil) },
			"renew": func(_, link, address string) {
				long.do(long.owner, "POST", "/api/v1/share-links/"+link+"/renew", obj{"address": address})
			},
			"gone": func(id, _, _ string) { long.do(long.owner, "DELETE", "/api/v1/artifacts/"+id, nil) },
		}
		for how, closes := range ways {
			for i := range 4 {
				what := fmt.Sprintf("%s %d", how, i)
				x := long.posts("Checkout plan", what)
				made := long.ok("POST", "/api/v1/artifacts/"+x.thread+"/links", obj{"role": "edit", "one_person": i%2 == 1, "send_id": "press-0001"})
				var code int
				atOnce(func() { closes(x.thread, str(made, "id"), str(made, "address")) },
					func() {
						code, _ = lan.do(lan.owner, "POST", "/api/v1/share-links/accept", obj{"token": str(made, "address")})
					})
				if how == "gone" {
					lan.out(what, x.thread)
					long.ok("POST", "/api/v1/artifacts/"+x.thread+"/restore", nil)
					lan.out(what+", after Undo", x.thread)
					continue
				}
				if code >= 300 {
					lan.out(what+", refused", x.thread)
					if got := long.roles(x.thread); got != "" {
						t.Fatalf("%s: Lan got %d, and Long sees %q", what, code, got)
					}
					continue
				}
				lan.opens(x.thread)
				if got := long.roles(x.thread); got != "lan edit in" {
					t.Fatalf("%s: Lan got %d, and Long sees %q", what, code, got)
				}
				if again, _ := lan.do(lan.owner, "POST", "/api/v1/replies", obj{"post_id": x.post, "kind": "note", "text": "Eleven days."}); again >= 300 {
					t.Fatalf("%s: in, and her comment gets %d", what, again)
				}
			}
		}
	})
}

// Mai taps Accept twice, and Long removes her in the moment she accepts.
// She is on the artifact once, came in once, and after Remove she is out
// however the two met, with the link still in her hand.
func TestAcceptTwiceAndAcceptBesideRemove(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai, lan := w.long, w.mai, w.join("lan", "Lan")
		for i := range 4 {
			what := fmt.Sprintf("round %d", i)
			x := long.posts("Checkout plan", what)
			at := "/api/v1/artifacts/" + x.thread
			link := str(long.ok("POST", at+"/links", obj{"role": "edit", "one_person": true, "send_id": "press-0001"}), "address")
			accept := func(p *person) int {
				code, _ := p.do(p.owner, "POST", "/api/v1/share-links/accept", obj{"token": link})
				return code
			}
			var one, two int
			atOnce(func() { one = accept(mai) }, func() { two = accept(mai) })
			if one >= 300 || two >= 300 {
				t.Fatalf("%s: two taps got %d and %d", what, one, two)
			}
			joined := 0
			for _, l := range long.did(x.thread) {
				if l == "@mai person_joined" {
					joined++
				}
			}
			if got := long.roles(x.thread); got != "mai edit in" || joined != 1 {
				t.Fatalf("%s: Long sees %q, and she came in %d times", what, got, joined)
			}
			if got := accept(lan); got != http.StatusConflict {
				t.Fatalf("%s: a link for one person lets a second in with %d", what, got)
			}

			// Invited by name to another one, with an open link to it too.
			y := long.posts("Prices", what)
			open := str(long.ok("POST", "/api/v1/artifacts/"+y.thread+"/links", obj{"role": "edit", "send_id": "press-0002"}), "address")
			given := long.ok("POST", "/api/v1/artifacts/"+y.thread+"/people", obj{"to": "@mai", "role": "view"})
			with, _ := given["with"].(obj)
			by, _ := with["person"].(obj)
			person := "/api/v1/artifacts/" + y.thread + "/people/" + str(by, "id")
			var removed int
			comes := func() { mai.do(mai.owner, "POST", "/api/v1/share-links/accept", obj{"token": open}) }
			if i%2 == 1 {
				comes = func() { mai.do(mai.owner, "POST", "/api/v1/shared/"+y.thread+"/decide", obj{"decision": "once"}) }
			}
			atOnce(func() { removed, _ = long.do(long.owner, "POST", person, obj{"removed": true}) }, comes)
			if removed >= 300 {
				t.Fatalf("%s: Remove got %d", what, removed)
			}
			mai.out(what+", removed while she accepted", y.thread)
			if got, _ := mai.do(mai.owner, "POST", "/api/v1/share-links/accept", obj{"token": open}); got != http.StatusNotFound {
				t.Fatalf("%s: removed, and the open link says %d", what, got)
			}
			mai.out(what+", after the link", y.thread)
			if got := long.roles(y.thread); strings.Contains(got, " in") {
				t.Fatalf("%s: Long sees %q", what, got)
			}
		}
	})
}

// One invited person who may edit writes comment after comment into Long's
// artifact. Somewhere the server says stop, as it does for versions and for
// an agent that writes without end.
func TestAnInvitedPersonsCommentsHaveAnEnd(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		x := long.posts("Checkout plan", "Dates.")
		long.lets(mai, x.thread, "edit")
		const many = 700 // more than an agent may write in a minute
		for i := range many {
			code, _ := mai.do(mai.owner, "POST", "/api/v1/replies", obj{"post_id": x.post, "kind": "note", "text": fmt.Sprintf("Comment %d.", i)})
			if code == http.StatusTooManyRequests || code == http.StatusBadRequest || code == http.StatusForbidden {
				return
			}
			if code >= 300 {
				t.Fatalf("comment %d: %d", i, code)
			}
		}
		t.Errorf("Mai wrote %d comments in a row into Long's artifact and none was refused: Long has %d comments and %d lines in the trace",
			many, len(list(long.opens(x.thread), "replies")), len(long.did(x.thread)))
	})
}
