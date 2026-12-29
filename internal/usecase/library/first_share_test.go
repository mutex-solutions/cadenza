package library_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// a made-up password, in two parts so that no scanner takes it for one.
const madeUpPassword = "hunter2" + "hunter2"

func (f *fixture) firstShare(t *testing.T, id string) library.FirstShare {
	t.Helper()
	out, err := f.Library.FirstShare(ctx, library.Caller{Account: f.owner}, id)
	mustOK(t, err)
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "hunter2") {
		t.Errorf("the answer holds the password: %s", raw)
	}
	return out
}

func wantCheck(t *testing.T, got, want library.SecretCheck) {
	t.Helper()
	if got != want {
		t.Errorf("the check: %+v, want %+v", got, want)
	}
}

// The numbers are those of what an invited person gets: versions as the tabs
// count them, each file once and no previews, comments without answers, and
// the pages of the latest version.
func TestTheNumbersBeforeTheFirstShare(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan") // page.html
	f.postTo(t, id, "Plan, again")
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "Ship it?", RetryID: "q1", Attachments: []library.AttachmentInput{
		{Template: library.DecisionTemplate, Data: []byte(`{"what":"Ship it?","why":"Tests pass."}`)}}})
	mustOK(t, err)
	pic := f.UploadAs(t, f.a, "a.webp", media.TypeWebP, []byte("a"))
	preview := f.UploadAs(t, f.a, "a-small.webp", media.TypeWebP, []byte("small"))
	pic.PreviewSHA256 = preview.SHA256
	_, err = f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "Plan", RetryID: "v3", Attachments: []library.AttachmentInput{{File: &pic},
		{Template: template.LayoutName, Version: template.LayoutVersion, Data: []byte(`{"$pages":[
			{"id":"start","title":"Start","blocks":[{"name":"intro","block":"text","value":"Hello"}]},
			{"id":"plan","title":"Plan","blocks":[{"name":"steps","block":"text","value":"One"}]}]}`)}}})
	mustOK(t, err)
	v := f.thread(t, id)
	last := v.Posts[len(v.Posts)-1].ID
	asked, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "OK?", PostID: last, RetryID: "q2"})
	mustOK(t, err)
	sent := f.Upload("reply.webp", media.TypeWebP, []byte("reply"))
	for _, in := range []library.ReplyInput{
		{PostID: last, Kind: librarydomain.ReplyNote, Text: "nice", Files: []media.FileRef{sent, pic}},
		{PostID: last, Kind: librarydomain.ReplyComment, Text: "shorter", Spot: &library.Spot{Attachment: 0}},
	} {
		_, err := f.Library.AddReply(ctx, f.owner, in)
		mustOK(t, err)
	}
	_, err = f.Library.Answer(ctx, f.owner, asked.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	// A question after the pages is no version, so the pages stay.
	_, err = f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "And now?", RetryID: "q3", Attachments: []library.AttachmentInput{
		{Template: library.DecisionTemplate, Data: []byte(`{"what":"And now?","why":"It is late."}`)}}})
	mustOK(t, err)
	want := library.FirstShare{Versions: 3, Files: 3, Comments: 2, Pages: 2, Check: library.SecretCheck{State: library.CheckClean}}
	if got := f.firstShare(t, id); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}

// A password that was pasted and taken out again is still in an old version:
// the check names that version, by its number in the tabs too.
func TestASecretInAnOldVersionIsNamed(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "first").ArtifactID
	f.publishOn(t, id, "Plan", "the login is password="+madeUpPassword)
	for i := range 33 {
		f.publishOn(t, id, "Plan", fmt.Sprint("without it ", i))
	}
	got := f.firstShare(t, id)
	if got.Versions != 35 {
		t.Errorf("%d versions, want 35", got.Versions)
	}
	wantCheck(t, got.Check, library.SecretCheck{State: library.CheckFound, Version: 2, Number: 2, Kind: "assignment", Where: library.SecretInText})
}

// It looks in what a filled template holds, in text files and at their names,
// and tells the seq from the number when a post only asked.
func TestWhereASecretIsFound(t *testing.T) {
	secret := "password=" + madeUpPassword
	for name, c := range map[string]struct {
		attach func(f *fixture) library.AttachmentInput
		title  string
		want   library.SecretCheck
	}{
		"a template": {func(*fixture) library.AttachmentInput { return note(secret)[0] }, "Plan",
			library.SecretCheck{Kind: "assignment", Where: library.SecretInText}},
		"a web page": {func(f *fixture) library.AttachmentInput {
			ref := f.UploadAs(t, f.a, "a.html", media.TypeHTML, []byte("<p>"+secret+"</p>"))
			return library.AttachmentInput{File: &ref}
		}, "Plan", library.SecretCheck{Kind: "assignment", Where: library.SecretInFile}},
		"a text file": {func(f *fixture) library.AttachmentInput {
			ref := f.UploadAs(t, f.a, "a.txt", media.TypeOctetStream, []byte("-----BEGIN "+"PRIVATE KEY-----\nMII"))
			return library.AttachmentInput{File: &ref}
		}, "Plan", library.SecretCheck{Kind: "private-key", Where: library.SecretInFile}},
		"a title": {func(*fixture) library.AttachmentInput { return note("clean")[0] }, secret,
			library.SecretCheck{Kind: "assignment", Where: library.SecretInText}},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id := f.post(t, "Start")
			_, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "Ship it?", RetryID: "q1", Attachments: []library.AttachmentInput{
				{Template: library.DecisionTemplate, Data: []byte(`{"what":"Ship it?","why":"Tests pass."}`)}}})
			mustOK(t, err)
			_, err = f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: c.title, RetryID: "v2", Attachments: []library.AttachmentInput{c.attach(f)}})
			mustOK(t, err)
			f.postTo(t, id, "Clean again")
			c.want.State, c.want.Version, c.want.Number = library.CheckFound, 3, 2
			wantCheck(t, f.firstShare(t, id).Check, c.want)
		})
	}
}

// A password in a question that is a post of its own has a seq and no tab.
func TestASecretInAQuestionsPost(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "Ship it?", RetryID: "q1", Attachments: []library.AttachmentInput{
		{Template: library.DecisionTemplate, Data: []byte(`{"what":"Ship it?","why":"password=` + madeUpPassword + `"}`)}}})
	mustOK(t, err)
	wantCheck(t, f.firstShare(t, id).Check, library.SecretCheck{State: library.CheckFound, Version: 2, Kind: "assignment", Where: library.SecretInQuestion})
}

// What waits in a note becomes its next version by itself, so it is looked at
// too. A draft that waits for Publish is seen by nobody else.
func TestASecretInANotesDraft(t *testing.T) {
	for live, want := range map[bool]library.SecretCheck{
		true:  {State: library.CheckFound, Kind: "assignment", Where: library.SecretInDraft},
		false: {State: library.CheckClean},
	} {
		f := setup(t)
		id := f.canvas(t, "Plan", "first").ArtifactID
		_, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: id, Title: "Plan", Live: live, BaseVersion: 1,
			Body: "password=" + madeUpPassword})
		mustOK(t, err)
		wantCheck(t, f.firstShare(t, id).Check, want)
	}
}

// What the CLI hid before it posted is not reported.
func TestWhatWasHiddenIsNoSecret(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", media.Redact("password="+madeUpPassword)).ArtifactID
	wantCheck(t, f.firstShare(t, id).Check, library.SecretCheck{State: library.CheckClean})
}

// With storage down the owner still gets the numbers.
func TestTheNumbersWithoutStorage(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	got, err := f.reading(func(context.Context) error { return kernel.Unavailable("storage is down") }).FirstShare(ctx, library.Caller{Account: f.owner}, id)
	mustOK(t, err)
	if got.Versions != 1 || got.Files != 1 {
		t.Errorf("%+v", got)
	}
	wantCheck(t, got.Check, library.SecretCheck{State: library.CheckUnfinished, Version: 1, Number: 1})
}

// Storage that hangs costs the owner three seconds, not the numbers.
func TestTheFirstShareWaitsThreeSecondsAtMost(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	f.postTo(t, id, "Plan, again")
	hangs := f.reading(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		got, err := hangs.FirstShare(t.Context(), library.Caller{Account: f.owner}, id)
		mustOK(t, err)
		if took := time.Since(start); took != 3*time.Second || got.Versions != 2 {
			t.Errorf("%s, %+v", took, got)
		}
		wantCheck(t, got.Check, library.SecretCheck{State: library.CheckUnfinished, Version: 2, Number: 2})
		gone, leave := context.WithCancel(t.Context())
		left := f.reading(func(ctx context.Context) error { leave(); return ctx.Err() })
		if _, err := left.FirstShare(gone, library.Caller{Account: f.owner}, id); err == nil {
			t.Error("a caller who left gets an answer")
		}
	})
}

// failingFiles are files whose bytes can't be read.
type failingFiles struct {
	library.Files
	fail func(context.Context) error
}

func (x failingFiles) Open(ctx context.Context, _ kernel.OwnerID, _ string) (io.ReadCloser, error) {
	return nil, x.fail(ctx)
}

// reading is the library over storage whose reads end in fail.
func (f *fixture) reading(fail func(context.Context) error) *library.Service {
	return library.NewService(library.Deps{Store: f.Store.Library(), Files: failingFiles{f.Files, fail}, Clock: f.Clock, Publisher: f.Bus})
}

// An agent session of the owner gets nothing: it is the owner's to know.
func TestFirstShareIsTheOwners(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	for _, c := range []library.Caller{{}, {Account: f.owner, SessionID: f.a.SessionID}, {Account: "o_other"}} {
		if _, err := f.Library.FirstShare(ctx, c, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}
