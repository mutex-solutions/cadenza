package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// newSharedNote is a note of Ana's that Mai may edit.
func newSharedNote(t *testing.T) (w *together, note, file string) {
	t.Helper()
	w = newTogether(t)
	note, file = w.sharedNote(t, w.anaToken, "Trip")
	w.place(t, w.ana, note, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	return w, note, file
}

func (w *together) text(t *testing.T, note, token string) spec.NoteText {
	t.Helper()
	var out spec.NoteText
	w.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/note", token, nil, &out)
	return out
}

// saveAs saves a note as an app that says it shows these things. It may run
// beside others.
func (w *together) saveAs(note, token, shows string, in spec.NoteSaveInput) (int, spec.NoteSaved, spec.ErrorBody, error) {
	var out struct {
		spec.NoteSaved
		Error spec.ErrorBody `json:"error"`
	}
	body, err := json.Marshal(in)
	if err != nil {
		return 0, out.NoteSaved, out.Error, err
	}
	req, err := http.NewRequest(http.MethodPost, w.srv.URL+"/api/v1/artifacts/"+note+"/note", bytes.NewReader(body))
	if err != nil {
		return 0, out.NoteSaved, out.Error, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(spec.HeaderAppShows, shows)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, out.NoteSaved, out.Error, err
	}
	defer res.Body.Close()
	err = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out.NoteSaved, out.Error, err
}

func (w *together) save(t *testing.T, note, token string, in spec.NoteSaveInput) (int, spec.NoteSaved, spec.ErrorBody) {
	t.Helper()
	code, out, e, err := w.saveAs(note, token, spec.ShowsAuthors, in)
	w.must(t, err)
	return code, out, e
}

func (w *together) picture(t *testing.T, token, content string) media.FileRef {
	t.Helper()
	ref := media.FileRef{SHA256: sha(content), Size: int64(len(content)), Type: media.TypePNG, Name: "new.png"}
	w.upload(t, token, ref, []byte(content))
	return ref
}

// What Mai saves is the note's next version under her name, for everybody who
// reads it; the note keeps its name, and it is news to Ana alone.
func TestAnInvitedPersonSavesANote(t *testing.T) {
	w, note, _ := newSharedNote(t)
	was := w.text(t, note, w.maiToken)
	in := spec.NoteSaveInput{BaseVersion: was.Version, Body: "# Another name\n\nwith the boat ![](new.png)", Files: append(was.Files, w.picture(t, w.maiToken, "a new picture"))}
	w.mustCall(t, "POST", "/api/v1/threads/"+note+"/read", w.anaToken, nil, nil)
	w.Clock.Advance(time.Minute)
	code, out, e := w.save(t, note, w.maiToken, in)
	if code != 200 || out.Version != 2 || out.ArtifactID != note || out.PostID == "" {
		t.Fatalf("%d %+v %+v", code, out, e)
	}
	for who, token := range map[string]string{"ana": w.anaToken, "mai": w.maiToken} {
		w.seesMaisSave(t, note, who, token)
	}
	// The same save again, its answer having been lost, is the same version.
	if code, again, e := w.save(t, note, w.maiToken, in); code != 200 || again != out {
		t.Errorf("again: %d %+v %+v", code, again, e)
	}
	var trace spec.Trace
	w.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/trace", w.anaToken, nil, &trace)
	if l := trace.Lines[0]; l.Action != librarydomain.TraceVersion || l.Version != 2 || l.Person == nil || l.Person.Handle != "mai" {
		t.Errorf("the trace: %+v", l)
	}
}

// seesMaisSave checks what who reads after TestAnInvitedPersonSavesANote's save.
func (w *together) seesMaisSave(t *testing.T, note, who, token string) {
	t.Helper()
	got := w.text(t, note, token)
	if got.Version != 2 || !strings.HasSuffix(got.Body, "(new.png)") || len(got.Files) != 2 || got.Title != "Trip" {
		t.Errorf("%s reads %+v", who, got)
	}
	_, v, _ := w.view(t, note, token, spec.ShowsAuthors)
	if by := v.Posts[1].Author; by == nil || by.Handle != "mai" || v.Posts[0].Author != nil {
		t.Errorf("%s sees it by %+v", who, by)
	}
	if v.Thread.Unread != (who == "ana") || v.Thread.Title != "Trip" {
		t.Errorf("%s sees %+v", who, v.Thread)
	}
	for _, f := range got.Files {
		w.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/files/"+f.SHA256, token, nil, nil)
	}
}

// An agent that read the note learns that Mai wrote the new version, in the
// server's words.
func TestAnAgentLearnsWhoSavedTheNote(t *testing.T) {
	w, note, _ := newSharedNote(t)
	w.mustCall(t, "POST", "/api/v1/access/level", w.anaToken, spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	w.must(t, w.Library.Acknowledge(t.Context(), w.agent, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: note, Version: 1}}}))
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "new"}); code != 200 {
		t.Fatalf("%d %+v", code, e)
	}
	res, err := w.Library.Responses(t.Context(), w.agent)
	w.must(t, err)
	if len(res.Updates) != 1 || res.Updates[0].Text != "Trip: version 2 (invited person @mai (can edit) wrote it)" {
		t.Errorf("the updates say %+v", res.Updates)
	}
}

// A save from an older version stores nothing and names who was faster; after
// reading the note again it goes in.
func TestAStaleSaveKeepsTheText(t *testing.T) {
	w, note, _ := newSharedNote(t)
	chi, chiToken := w.Person(t, "chi")
	w.place(t, w.ana, note, chi, librarydomain.RoleEdit, librarydomain.ShareIn)
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's"}); code != 200 {
		t.Fatalf("%d %+v", code, e)
	}
	code, _, e := w.save(t, note, chiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "chi's"})
	if code != 409 || e.Reason != kernel.ReasonStale || !strings.EqualFold(e.Message, "mai changed the note meanwhile") || e.ArtifactID != note {
		t.Errorf("chi: %d %+v", code, e)
	}
	if _, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's other window"}); e.Reason != kernel.ReasonStale || e.Message != "you changed the note meanwhile" {
		t.Errorf("mai's other window: %+v", e)
	}
	if got := w.text(t, note, chiToken); got.Version != 2 || got.Body != "mai's" {
		t.Errorf("a refused save changed the note: %+v", got)
	}
	if code, out, e := w.save(t, note, chiToken, spec.NoteSaveInput{BaseVersion: 2, Body: "mai's and chi's"}); code != 200 || out.Version != 3 {
		t.Errorf("after reading again: %d %+v", code, e)
	}
}

// Nothing Ana is still writing becomes a version by Mai's save, and Mai is
// told to wait; once it is a version, Mai's save is stale as any other.
func TestASaveWaitsWhileTheOwnerWrites(t *testing.T) {
	w, note, _ := newSharedNote(t)
	var d spec.DraftOutput
	w.mustCall(t, "POST", "/api/v1/drafts", w.anaToken, spec.DraftInput{ArtifactID: note, BaseVersion: 1, Title: "Trip", Body: "not for mai yet", Live: true, Revision: new(int64)}, &d)
	code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's"})
	if code != 409 || e.Reason != kernel.ReasonWriting || !strings.HasSuffix(e.Message, "is writing in this note now") {
		t.Errorf("while ana writes: %d %+v", code, e)
	}
	if got := w.text(t, note, w.maiToken); got.Version != 1 || strings.Contains(got.Body, "not for mai") {
		t.Errorf("mai reads %+v", got)
	}
	w.mustCall(t, "POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d&keep=true", d.ID, d.Revision), w.anaToken, nil, nil)
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's"}); code != 409 || e.Reason != kernel.ReasonStale || !strings.EqualFold(e.Message, "ana changed the note meanwhile") {
		t.Errorf("once ana's is a version: %d %+v", code, e)
	}
}

// Ana's phone from before Share goes on with the note Mai saved in: its save
// is refused as after any other change, reading its draft gives it Mai's text,
// and what it saves then loses nobody's words.
func TestTheOwnersOldPhoneLosesNothing(t *testing.T) {
	w, note, _ := newSharedNote(t)
	save := func(d spec.DraftOutput, base int, body string, rev int64) (int, spec.DraftOutput) {
		var out spec.DraftOutput
		in := spec.DraftInput{ID: d.ID, BaseVersion: base, Title: "Trip", Body: body, Live: true, Revision: &rev}
		if d.ID == "" {
			in.ArtifactID = note
		}
		code, _ := w.call(t, "POST", "/api/v1/drafts", w.anaToken, in, &out)
		return code, out
	}
	keep := func(d spec.DraftOutput) {
		w.mustCall(t, "POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d&keep=true", d.ID, d.Revision), w.anaToken, nil, nil)
	}
	_, d := save(spec.DraftOutput{}, 1, "ana's", 0)
	keep(d)
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 2, Body: "ana's, mai's"}); code != 200 {
		t.Fatalf("%d %+v", code, e)
	}
	if code, _ := save(d, 2, "ana's more", d.Revision); code != 409 {
		t.Errorf("the phone wrote over mai's version: %d", code)
	}
	var now spec.Draft
	w.mustCall(t, "GET", "/api/v1/drafts/"+d.ID, w.anaToken, nil, &now)
	if now.Body != "ana's, mai's" || now.Dirty || now.BaseVersion != 3 {
		t.Errorf("the phone reads %+v", now)
	}
	code, d := save(d, 3, "ana's more, mai's", now.Revision)
	if code != 200 && code != 201 {
		t.Fatalf("the merged text: %d", code)
	}
	keep(d)
	if _, v, _ := w.view(t, note, w.maiToken, spec.ShowsAuthors); len(v.Posts) != 4 || v.Posts[2].Summary != "ana's, mai's" || v.Posts[3].Summary != "ana's more, mai's" || v.Posts[3].Author != nil {
		t.Errorf("the versions: %+v", v.Posts)
	}
	if code, _, e := w.view(t, note, w.anaToken, ""); code != 403 || e.Reason != kernel.ReasonNeedsUpdate {
		t.Errorf("the old phone opens the note: %d %+v", code, e)
	}
}

// An app that can't show whose words are whose may not save, and is told so
// plainly; nothing is stored.
func TestAnAppTooOldDoesNotSave(t *testing.T) {
	w, note, _ := newSharedNote(t)
	for _, shows := range []string{"", "stars"} {
		code, _, e, err := w.saveAs(note, w.maiToken, shows, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's"})
		w.must(t, err)
		if code != 409 || e.Reason != kernel.ReasonNeedsUpdate || !strings.HasPrefix(e.Message, "update the app") {
			t.Errorf("%q: %d %+v", shows, code, e)
		}
	}
	if got := w.text(t, note, w.maiToken); got.Version != 1 {
		t.Errorf("stored all the same: %+v", got)
	}
}

// By naming a file Mai gets none of Ana's others into the note, and by naming
// one of the note's another way she makes no page of a picture.
func TestASaveGivesNoFileOfTheOwners(t *testing.T) {
	w, note, inNote := newSharedNote(t)
	_, secret := w.sharedNote(t, w.anaToken, "Not shared")
	size := int64(len("pixels of Not shared"))
	was := w.text(t, note, w.maiToken).Files[0]
	theirs := media.FileRef{SHA256: secret, Size: size, Type: media.TypePNG, Name: "x.png"}
	for name, f := range map[string]media.FileRef{
		"another file of ana's": theirs,
		"it as a preview":       {SHA256: was.SHA256, Size: was.Size, Type: was.Type, Name: "x.png", PreviewSHA256: secret},
	} {
		code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: w.text(t, note, w.maiToken).Version, Body: "see file:" + secret, Files: []media.FileRef{f}})
		if got := w.answer(t, "GET", "/api/v1/artifacts/"+note+"/files/"+secret, w.maiToken); !strings.HasPrefix(got, "404") {
			t.Errorf("%s: %d %+v, then the file: %s", name, code, e, got)
		}
	}
	page := was
	page.Type, page.Name = media.TypeHTML, "x.html"
	base := w.text(t, note, w.maiToken).Version
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: base, Body: "page", Files: []media.FileRef{page}}); code != 200 {
		t.Fatalf("%d %+v", code, e)
	}
	if got := w.text(t, note, w.maiToken).Files[0]; got.SHA256 != inNote || got.Type != media.TypePNG {
		t.Errorf("the picture is now %+v", got)
	}
	html := media.FileRef{SHA256: sha("<p>"), Size: 3, Type: media.TypeHTML, Name: "new.html"}
	w.upload(t, w.maiToken, html, []byte("<p>"))
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: base + 1, Body: "page", Files: []media.FileRef{html}}); code != 400 {
		t.Errorf("a page: %d %+v", code, e)
	}
}

// usage is what is counted for Mai in Ana's artifacts, days and minutes.
func (w *together) usage(t *testing.T, x library.Reach) (day, minute library.MemberUse) {
	t.Helper()
	w.must(t, w.Store.Library().InTx(t.Context(), func(r library.Repo) (err error) {
		day, minute, err = r.AddMemberUse(t.Context(), x, w.Clock.Now(), library.MemberUse{})
		return err
	}))
	return day, minute
}

// Mai's saves stop at 30 in a minute, and count for her alone; the owner has no
// limit. The answer says when the next one may come.
func TestTheVersionsOfAPersonAreLimited(t *testing.T) {
	w := newTogetherAt(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.place(t, w.ana, note, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	chi, chiToken := w.Person(t, "chi")
	w.place(t, w.ana, note, chi, librarydomain.RoleEdit, librarydomain.ShareIn)
	w.Clock.Advance(time.Minute - time.Duration(w.Clock.Now().Second())*time.Second + 10*time.Second)
	n := 1
	add := func(token string) (int, spec.ErrorBody) {
		code, out, e := w.save(t, note, token, spec.NoteSaveInput{BaseVersion: n, Body: fmt.Sprint("text ", n)})
		n = max(n, out.Version)
		return code, e
	}
	for i := range library.MemberVersions {
		if code, e := add(w.maiToken); code != 200 {
			t.Fatalf("save %d: %d %+v", i+1, code, e)
		}
	}
	code, e := add(w.maiToken)
	if code != 429 || e.RetryAfter != 50 {
		t.Errorf("one too many: %d %+v", code, e)
	}
	// Putting back is a version too.
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+note+"/put-back", w.maiToken, fmt.Sprintf(`{"version":1,"base_version":%d}`, n)); !strings.HasPrefix(got, "429") {
		t.Errorf("a put back: %s", got)
	}
	if code, e := add(chiToken); code != 200 {
		t.Errorf("chi: %d %+v", code, e)
	}
	for i := range library.MemberVersions + 1 {
		if code, e := add(w.anaToken); code != 200 {
			t.Fatalf("the owner's save %d: %d %+v", i+1, code, e)
		}
	}
	w.Clock.Advance(time.Duration(e.RetryAfter) * time.Second)
	if code, e := add(w.maiToken); code != 200 {
		t.Errorf("in the next minute: %d %+v", code, e)
	}
}

// What Mai adds to Ana's storage in a day is counted, in notes and in
// comments, once for each file; what is over the limit is not stored.
func TestTheBytesOfAPersonAreLimited(t *testing.T) {
	w := newTogetherAt(t)
	note, _ := w.sharedNote(t, w.anaToken, "Trip")
	w.place(t, w.ana, note, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.mai}, note, librarydomain.RoleEdit)
	w.must(t, err)
	pic, second := w.picture(t, w.maiToken, "0123456789"), w.picture(t, w.maiToken, "012345678")
	in := spec.NoteSaveInput{BaseVersion: 1, Body: "12345", Files: []media.FileRef{pic}}
	if code, _, e := w.save(t, note, w.maiToken, in); code != 200 {
		t.Fatalf("%d %+v", code, e)
	}
	_, v, _ := w.view(t, note, w.maiToken, spec.ShowsAuthors)
	comment := func(f media.FileRef) string {
		return w.answerTo(t, "POST", "/api/v1/replies", w.maiToken, jsonOf(t, spec.ReplyInput{PostID: v.Posts[1].ID, Kind: spec.ReplyNote, Text: "see", Files: []media.FileRef{f}}))
	}
	if got := comment(pic); !strings.HasPrefix(got, "201") {
		t.Fatal(got)
	}
	if day, _ := w.usage(t, x); day != (library.MemberUse{Bytes: 15, Versions: 1}) {
		t.Errorf("counted %+v, want the text and the picture once", day)
	}
	w.must(t, w.Store.Library().InTx(t.Context(), func(r library.Repo) error {
		_, _, err := r.AddMemberUse(t.Context(), x, w.Clock.Now(), library.MemberUse{Bytes: library.MemberBytes - 15 - 8})
		return err
	}))
	if got := comment(second); !strings.HasPrefix(got, "400") || !strings.Contains(got, kernel.ReasonTooMany) {
		t.Errorf("a comment over the limit: %s", got)
	}
	in = spec.NoteSaveInput{BaseVersion: 2, Body: "123456789", Files: []media.FileRef{pic}}
	if code, _, e := w.save(t, note, w.maiToken, in); code != 400 || e.Reason != kernel.ReasonTooMany || !strings.Contains(e.Message, "100 MB of text and files a day") {
		t.Errorf("a save over the limit: %d %+v", code, e)
	}
	if day, _ := w.usage(t, x); day.Bytes != library.MemberBytes-8 || day.Versions != 1 {
		t.Errorf("what was refused is counted: %+v", day)
	}
	if _, err := w.Store.Files().GetFile(t.Context(), w.ana, second.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("ana has the refused picture: %v", err)
	}
	w.Clock.Advance(24 * time.Hour)
	if code, _, e := w.save(t, note, w.maiToken, in); code != 200 {
		t.Errorf("the next day: %d %+v", code, e)
	}
}

// saveOrRemoval is one note Mai saves in while Ana removes them from it.
type saveOrRemoval struct {
	note    string
	pic     media.FileRef
	code    int // the answer to the save
	e       spec.ErrorBody
	err     error
	removed int // the answer to the removal
}

func (p *saveOrRemoval) save(w *together) {
	p.code, _, p.e, p.err = w.saveAs(p.note, w.maiToken, spec.ShowsAuthors, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's", Files: []media.FileRef{p.pic}})
}

func (p *saveOrRemoval) remove(w *together) {
	req, _ := http.NewRequest(http.MethodPost, w.srv.URL+"/api/v1/artifacts/"+p.note+"/people/"+string(w.mai), strings.NewReader(`{"removed":true}`))
	req.Header.Set("Authorization", "Bearer "+w.anaToken)
	req.Header.Set("Content-Type", "application/json")
	if res, err := http.DefaultClient.Do(req); err == nil {
		p.removed = res.StatusCode
		res.Body.Close()
	}
}

// check looks at what is stored: all of the save, or nothing of it.
func (p *saveOrRemoval) check(t *testing.T, w *together, i int) {
	t.Helper()
	w.must(t, p.err)
	if p.removed != 200 {
		t.Errorf("pair %d: the removal answered %d", i, p.removed)
	}
	got := w.text(t, p.note, w.anaToken)
	_, ferr := w.Store.Files().GetFile(t.Context(), w.ana, p.pic.SHA256)
	var trace spec.Trace
	w.mustCall(t, "GET", "/api/v1/artifacts/"+p.note+"/trace", w.anaToken, nil, &trace)
	if trace.Lines[0].Action != librarydomain.TracePersonOut {
		t.Errorf("pair %d: after the removal came %+v", i, trace.Lines[0])
	}
	if p.code == 200 {
		if got.Version != 2 || got.Body != "mai's" || ferr != nil {
			t.Errorf("pair %d was saved: %+v %v", i, got, ferr)
		}
		return
	}
	if p.code != 404 || p.e.Reason != "" || got.Version != 1 || !kernel.Is(ferr, kernel.KindNotFound) {
		t.Errorf("pair %d was refused with %d %+v: %+v, the picture: %v", i, p.code, p.e, got, ferr)
	}
}

// Ana removes Mai while Mai's saves, each with a picture, are on their way.
// What was before the removal is a version; of what came after it nothing is
// stored, not the picture nor a count, and Mai is told only "not found".
func TestARemovalDuringSaves(t *testing.T) {
	w := newTogetherAt(t)
	const pairs = 12
	ps := make([]saveOrRemoval, pairs)
	for i := range ps {
		ps[i].note, _ = w.sharedNote(t, w.anaToken, fmt.Sprint("Trip ", i))
		w.place(t, w.ana, ps[i].note, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
		ps[i].pic = w.picture(t, w.maiToken, fmt.Sprint("picture ", i))
	}
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.mai}, ps[0].note, librarydomain.RoleEdit)
	w.must(t, err)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range ps {
		p, first := &ps[i], make(chan struct{})
		// A third races head on; in the others one side is first, so that both orders occur.
		sides := []func(){func() { p.save(w) }, func() { p.remove(w) }}
		if i%3 == 2 {
			slices.Reverse(sides)
		}
		wg.Go(func() { <-start; sides[0](); close(first) })
		wg.Go(func() {
			<-start
			if i%3 != 0 {
				<-first
			}
			sides[1]()
		})
	}
	close(start)
	wg.Wait()
	saved := 0
	for i := range ps {
		ps[i].check(t, w, i)
		if ps[i].code == 200 {
			saved++
		}
	}
	if saved == 0 || saved == pairs {
		t.Errorf("%d of %d were saved: both orders should occur", saved, pairs)
	}
	if day, _ := w.usage(t, x); day.Versions != int64(saved) {
		t.Errorf("%d versions are counted, %d were saved", day.Versions, saved)
	}
}

func TestOnlyTheWriterSeesTheNoteSaveReceipt(t *testing.T) {
	w, note, _ := newSharedNote(t)
	in := spec.NoteSaveInput{BaseVersion: 1, Body: "new text", SaveID: "save-0001"}
	if code, _, e := w.save(t, note, w.maiToken, in); code != 200 {
		t.Fatalf("save: %d %+v", code, e)
	}
	_, other := w.Person(t, "khoa")
	w.place(t, w.ana, note, w.accountOf(t, other), librarydomain.RoleEdit, librarydomain.ShareIn)
	for _, reader := range []struct{ name, token, want string }{
		{"writer", w.maiToken, in.SaveID}, {"owner", w.anaToken, ""}, {"other editor", other, ""},
	} {
		code, v, e := w.view(t, note, reader.token, spec.ShowsAuthors)
		if code != 200 || len(v.Posts) != 2 {
			t.Fatalf("view: %d %+v", code, e)
		}
		if got := v.Posts[1].SaveID; got != reader.want {
			t.Errorf("%s sees save_id %q, want %q", reader.name, got, reader.want)
		}
	}
}

// Once Ana stopped writing for a while, her text is kept as a version. Mai's
// save, made from the version before it, meets it as any other version: it is
// refused as stale and not as "writing now", so that Mai's app reads Ana's text
// and sends both. Put in after it unread, Mai's text would leave Ana's out.
func TestASaveMeetsTheOwnersRestedTextAsAVersion(t *testing.T) {
	w, note, _ := newSharedNote(t)
	w.mustCall(t, "POST", "/api/v1/drafts", w.anaToken, spec.DraftInput{ArtifactID: note, BaseVersion: 1, Title: "Trip", Body: "ana's", Live: true, Revision: new(int64)}, nil)
	w.Clock.Advance(2 * time.Minute)
	if code, _, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 1, Body: "mai's"}); code != 409 || e.Reason != kernel.ReasonStale {
		t.Fatalf("mai's save over text she has not read: %d %+v", code, e)
	}
	if _, v, _ := w.view(t, note, w.maiToken, spec.ShowsAuthors); len(v.Posts) != 2 || v.Posts[1].Summary != "ana's" {
		t.Fatalf("ana's text is the latest version: %+v", v.Posts)
	}
	code, out, e := w.save(t, note, w.maiToken, spec.NoteSaveInput{BaseVersion: 2, Body: "ana's\nmai's"})
	if code != 200 || out.Version != 3 {
		t.Errorf("mai's save with both: %d %+v %+v", code, out, e)
	}
}
