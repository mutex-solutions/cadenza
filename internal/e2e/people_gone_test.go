package e2e

// Accounts that go, and exports, beside a share: what stays with whom.

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// exported is every file of the person's account export, unpacked, as one text.
func (p *person) exported() string {
	p.t.Helper()
	req, _ := http.NewRequest("GET", p.url+"/api/v1/account/export?id=look", nil)
	req.Header.Set("Authorization", "Bearer "+p.owner)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	file, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		p.t.Fatalf("@%s's export: %d %v", p.handle, res.StatusCode, err)
	}
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		p.t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			p.t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		r.Close()
		all.WriteString(f.Name + "\n" + string(b) + "\n")
	}
	return all.String()
}

// Mai's export holds nothing of Long's artifact she is on. Long's holds what
// she wrote in it and not who she is. When her account goes, Long and Lan
// read the artifact as before, and when Khoa's goes, what he shared is gone
// for Lan and his link leads nowhere.
func TestExportsAndDeletedAccountsBesideAShare(t *testing.T) {
	needsRow(t, "2.12", "note-save")
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		lan, khoa := w.join("lan", "Lan"), w.join("khoa", "Khoa")
		x := long.posts("Checkout plan", "The dates of Long.")
		id := long.note("Offer")
		for _, a := range []string{x.thread, id} {
			long.lets(mai, a, "edit")
			long.lets(lan, a, "view")
		}
		mai.ok("POST", "/api/v1/replies", obj{"post_id": x.post, "kind": "note", "text": "Eleven days, says Mai."})
		mai.ok("POST", "/api/v1/artifacts/"+id+"/note", obj{"base_version": 1, "body": "# Offer\n\nWritten by Mai."})

		if got := mai.exported(); strings.Contains(got, "Checkout plan") || strings.Contains(got, "dates of Long") || strings.Contains(got, "Offer") {
			t.Error("Mai's export holds Long's artifact")
		}
		got := long.exported()
		if !strings.Contains(got, "Written by Mai.") {
			t.Error("Long's export lacks the version Mai wrote in his note")
		}
		for _, hers := range []string{"mai@acme.dev", "lan@acme.dev", "person_joined", "your human"} {
			if strings.Contains(got, hers) {
				t.Errorf("Long's export names the people on his artifact: it has %q", hers)
			}
		}

		his := khoa.note("Khoa's prices")
		link := str(khoa.ok("POST", "/api/v1/artifacts/"+his+"/links", obj{"role": "view", "send_id": "press-0001"}), "address")
		khoa.lets(lan, his, "edit")
		khoa.ok("POST", "/api/v1/account/delete", obj{"confirm": "khoa@acme.dev"})
		lan.out("Khoa's account is gone", his)
		if text := jsonText(lan.ok("GET", "/api/v1/shared?what=copy,page,original", nil)); strings.Contains(text, his) {
			t.Errorf("Lan's Shared with you still has it: %s", text)
		}
		mai.gets("the link of a deleted account", http.StatusNotFound, "", "POST", "/api/v1/share-links/accept", obj{"token": link})

		mai.ok("POST", "/api/v1/account/delete", obj{"confirm": "mai@acme.dev"})
		for _, a := range []string{x.thread, id} {
			for _, p := range []*person{long, lan} {
				v := p.opens(a)
				if text := jsonText(v); strings.Contains(text, "mai@acme.dev") {
					t.Errorf("@%s reads her address after she is gone: %s", p.handle, text)
				}
			}
			if got := long.roles(a); got != "lan view in" {
				t.Errorf("after Mai's account went Long sees %q", got)
			}
			long.did(a)
		}
		if v := long.opens(x.thread); len(list(v, "replies")) != 1 {
			t.Errorf("her comment went with her account: %v", v)
		}
		if got := long.ok("GET", "/api/v1/artifacts/"+id+"/note", nil); !strings.Contains(str(got, "body"), "Written by Mai.") {
			t.Errorf("what she wrote in the note went with her account: %v", got)
		}
	})
}

// Somebody deletes their account in the moment they comment on Long's artifact
// and Long removes them. Nothing fails, nobody waits for the other, and Long
// reads his artifact, its people and its trace afterwards.
func TestAnAccountGoesWhileItWritesAndIsRemoved(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long := w.long
		x := long.posts("Checkout plan", "Dates.")
		for i, handle := range []string{"lan", "khoa", "bao", "chi"} {
			p := w.join(handle, strings.ToUpper(handle[:1])+handle[1:])
			long.lets(p, x.thread, "edit")
			person := long.on(x.thread, p)
			codes := make([]int, 3)
			does := []func(){
				func() {
					codes[0], _ = p.do(p.owner, "POST", "/api/v1/account/delete", obj{"confirm": handle + "@acme.dev"})
				},
				func() {
					codes[1], _ = p.do(p.owner, "POST", "/api/v1/replies", obj{"post_id": x.post, "kind": "note", "text": "From " + handle + "."})
				},
				func() { codes[2], _ = long.do(long.owner, "POST", person, obj{"removed": true}) },
			}
			if i%2 == 1 {
				does[2] = func() { codes[2], _ = long.do(long.owner, "POST", person, obj{"role": "view"}) }
			}
			atOnce(func() { atOnce(does[0], does[1]) }, does[2])
			for n, code := range codes {
				if code >= 500 || n == 0 && code >= 300 {
					t.Fatalf("@%s: delete, comment and Long's change got %v", handle, codes)
				}
			}
			if got := long.roles(x.thread); strings.Contains(got, handle) {
				t.Fatalf("@%s is gone, and Long sees %q", handle, got)
			}
			stored := strings.Contains(jsonText(long.opens(x.thread)), "From "+handle+".")
			if stored != (codes[1] < 300) {
				t.Fatalf("@%s was told %d for the comment, and it is stored: %v", handle, codes[1], stored)
			}
			long.did(x.thread)
		}
	})
}

// Mai keeps Long's picture in his note when she saves it, and names another
// file of his that the note doesn't have. Neither becomes a file of her
// account: she gets his picture by the artifact alone, and not once she is out.
func TestLongsPicturesNeverBecomeMais(t *testing.T) {
	needsRow(t, "2.12", "note-save")
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		pic := uploadAsOwner(t, long.system, "pic.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 in the note"))
		other := uploadAsOwner(t, long.system, "salaries.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 salaries"))
		makes := func(title string, f media.FileRef) string {
			d := long.ok("POST", "/api/v1/drafts", obj{"title": title, "body": "# " + title + "\n\n![pic](file:" + f.SHA256 + ")", "files": []media.FileRef{f}})
			return str(long.ok("POST", "/api/v1/drafts/"+str(d, "id")+"/publish", nil), "artifact_id")
		}
		id := makes("Offer", pic)
		makes("Salaries", other)
		long.lets(mai, id, "edit")
		note := "/api/v1/artifacts/" + id + "/note"
		body := "# Offer\n\n![pic](file:" + pic.SHA256 + ")\n\nBy Mai."
		if code, out := mai.do(mai.owner, "POST", note, obj{"base_version": 1, "body": body + "\n\n![more](file:" + other.SHA256 + ")", "files": []media.FileRef{pic, other}}); code < 300 {
			t.Fatalf("Mai added a file of Long's that the note doesn't have: %d %v", code, out)
		}
		mai.ok("POST", note, obj{"base_version": 1, "body": body, "files": []media.FileRef{pic}})
		own := func(f media.FileRef) int {
			code, _ := mai.do(mai.owner, "GET", "/api/v1/files/"+f.SHA256, nil)
			return code
		}
		if a, b := own(pic), own(other); a != http.StatusNotFound || b != http.StatusNotFound {
			t.Fatalf("Mai's own account gives Long's files: the note's picture %d, the other %d", a, b)
		}
		mai.ok("GET", "/api/v1/artifacts/"+id+"/files/"+pic.SHA256, nil)
		mai.gets("a file the note doesn't show", http.StatusNotFound, "", "GET", "/api/v1/artifacts/"+id+"/files/"+other.SHA256, nil)
		long.ok("POST", long.on(id, mai), obj{"removed": true})
		mai.gets("the picture once she is out", http.StatusNotFound, "", "GET", "/api/v1/artifacts/"+id+"/files/"+pic.SHA256, nil)
		if a := own(pic); a != http.StatusNotFound {
			t.Fatalf("out, and her own account gives the note's picture: %d", a)
		}
	})
}
