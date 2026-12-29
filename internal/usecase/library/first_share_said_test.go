package library_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const madeUpSecret = "password=" + madeUpPassword

func foundIn(where string) library.SecretCheck {
	return library.SecretCheck{State: library.CheckFound, Kind: "assignment", Where: where}
}

// A title that was changed after the last version is in no version.
func TestASecretInTheTitle(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "text").ArtifactID
	mustOK(t, f.Library.Rename(ctx, f.owner, id, madeUpSecret))
	wantCheck(t, f.firstShare(t, id).Check, foundIn(library.SecretInTitle))
	mustOK(t, f.Library.Rename(ctx, f.owner, id, "Plan again"))
	wantCheck(t, f.firstShare(t, id).Check, library.SecretCheck{State: library.CheckClean})
}

// A new title doesn't take a password out of a version that has it too.
func TestATitleAVersionHasTooIsTheVersions(t *testing.T) {
	f := setup(t)
	want := foundIn(library.SecretInText)
	want.Version, want.Number = 1, 1
	id := f.canvas(t, madeUpSecret, "text").ArtifactID
	wantCheck(t, f.firstShare(t, id).Check, want)
	// An agent's artifact keeps the title of its first version, whatever its
	// newer ones are called: nobody could change it.
	agents := f.post(t, madeUpSecret)
	wantCheck(t, f.firstShare(t, agents).Check, want)
	f.postTo(t, agents, "token="+madeUpPassword)
	want.Version, want.Number = 2, 2
	wantCheck(t, f.firstShare(t, agents).Check, want)
}

// A copy of the latest version takes the title of now. A title that only an
// older version has too is named first: the advice for that version is a copy.
func TestATitleOnlyAnOlderVersionHasTooIsNamed(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, madeUpSecret, "first").ArtifactID
	f.publishOn(t, id, "Plan", "second")
	mustOK(t, f.Library.Rename(ctx, f.owner, id, madeUpSecret))
	wantCheck(t, f.firstShare(t, id).Check, foundIn(library.SecretInTitle))
	mustOK(t, f.Library.Rename(ctx, f.owner, id, "Plan"))
	want := foundIn(library.SecretInText)
	want.Version, want.Number = 1, 1
	wantCheck(t, f.firstShare(t, id).Check, want)
	mustOK(t, f.Library.Rename(ctx, f.owner, id, madeUpSecret))
	copied, err := f.Library.Snapshot(ctx, f.owner, id, 0)
	mustOK(t, err)
	if copied.Version != 2 || copied.Title != madeUpSecret {
		t.Errorf("a copy of version %d is called %q", copied.Version, copied.Title)
	}
}

func TestASecretInAReply(t *testing.T) {
	for name, c := range map[string]struct {
		reply library.ReplyInput
		agent string
		kind  string
	}{
		"its text":                {library.ReplyInput{Kind: librarydomain.ReplyNote, Text: madeUpSecret}, "", "assignment"},
		"what the agent replied":  {library.ReplyInput{Kind: librarydomain.ReplyNote, Text: "how?"}, madeUpSecret, "assignment"},
		"the words it points at":  {library.ReplyInput{Kind: librarydomain.ReplyComment, Text: "this", Spot: &library.Spot{Quote: madeUpSecret}}, "", "assignment"},
		"the labels of a sketch":  {library.ReplyInput{Kind: librarydomain.ReplySketch, Extra: json.RawMessage(`{"labels":["` + madeUpSecret + `"]}`)}, "", "assignment"},
		"a file":                  {library.ReplyInput{Kind: librarydomain.ReplyNote, Text: "log"}, "", "assignment"},
		"the name of a file kept": {library.ReplyInput{Kind: librarydomain.ReplyNote, Text: "log"}, "", "assignment"},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id := f.post(t, "Plan")
			c.reply.PostID = f.thread(t, id).Posts[0].ID
			switch {
			case name == "a file":
				c.reply.Files = []media.FileRef{f.sentFile("log.txt", madeUpSecret)}
			case strings.HasPrefix(name, "the name"):
				c.reply.Files = []media.FileRef{f.sentFile(madeUpSecret+".txt", "clean")}
			case c.reply.Kind == librarydomain.ReplySketch:
				c.reply.Files = []media.FileRef{f.Upload("sketch.webp", media.TypeWebP, []byte("sketch"))}
			}
			out, err := f.Library.AddReply(ctx, f.owner, c.reply)
			mustOK(t, err)
			if c.agent != "" {
				mustOK(t, f.Library.AgentReply(ctx, f.a, out.ReplyID, c.agent))
			}
			wantCheck(t, f.firstShare(t, id).Check, foundIn(library.SecretInReply))
		})
	}
}

func TestASecretInAQuestion(t *testing.T) {
	for name, c := range map[string]struct {
		ask    library.AskInput
		answer library.AnswerInput
	}{
		"its text":             {library.AskInput{Text: "Is " + madeUpSecret + " right?"}, library.AnswerInput{}},
		"a choice":             {library.AskInput{Text: "Which?", Choices: []string{"none", madeUpSecret}}, library.AnswerInput{}},
		"why it is advised":    {library.AskInput{Text: "Which?", Choices: []string{"a", "b"}, Recommend: "a", Reason: madeUpSecret}, library.AnswerInput{}},
		"what it proposes":     {library.AskInput{Text: "So?", Proposal: "Use " + madeUpSecret}, library.AnswerInput{}},
		"the answer":           {library.AskInput{Text: "Which?"}, library.AnswerInput{Text: madeUpSecret}},
		"a file of the answer": {library.AskInput{Text: "Which?"}, library.AnswerInput{Text: "this"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id := f.post(t, "Plan")
			c.ask.PostID, c.ask.RetryID = f.thread(t, id).Posts[0].ID, "q1"
			asked, err := f.Library.Ask(ctx, f.a, c.ask)
			mustOK(t, err)
			if name == "a file of the answer" {
				c.answer.Files = []media.FileRef{f.sentFile("log.txt", madeUpSecret)}
			}
			if c.answer.Text != "" {
				_, err := f.Library.Answer(ctx, f.owner, asked.QuestionID, c.answer)
				mustOK(t, err)
			}
			wantCheck(t, f.firstShare(t, id).Check, foundIn(library.SecretInQuestion))
		})
	}
}

// What an invited person doesn't get is not named: the title a notification
// had, another artifact that was attached, and a reply that was taken back.
func TestWhatPeopleWontSeeIsNotNamed(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	post := f.thread(t, id).Posts[0].ID
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{PostID: post, Text: "OK?", Notify: madeUpSecret, RetryID: "q1"})
	mustOK(t, err)
	attached := f.canvas(t, "Login", madeUpSecret).ArtifactID
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: "see", Artifacts: []string{attached}})
	mustOK(t, err)
	back, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: madeUpSecret})
	mustOK(t, err)
	mustOK(t, f.Library.TakeBack(ctx, f.owner, back.ReplyID))

	wantCheck(t, f.firstShare(t, id).Check, library.SecretCheck{State: library.CheckClean})

	mai, _ := f.Person(t, "mai")
	mustOK(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.owner, ArtifactID: id, Person: mai, Role: librarydomain.RoleEdit,
		State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: f.Clock.Now(), AcceptedAt: f.Clock.Now()}))
	x, err := f.Library.Resolve(ctx, library.Caller{Account: mai}, id, librarydomain.RoleView)
	mustOK(t, err)
	seen, err := f.Library.OpenShared(ctx, x)
	mustOK(t, err)
	raw, err := json.Marshal(seen)
	mustOK(t, err)
	if len(seen.Questions) != 1 || len(seen.Replies) != 1 || strings.Contains(string(raw), madeUpPassword) {
		t.Errorf("an invited person gets %s", raw)
	}
}

// With storage down the latest version is not known to be clean, so a reply is
// not named: its advice is a copy of that version. The title still is.
func TestWhatIsNamedWithoutStorage(t *testing.T) {
	f := setup(t)
	made, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{f.sentFile("plan.txt", "clean")}})
	mustOK(t, err)
	id := made.ArtifactID
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.thread(t, id).Posts[0].ID, Kind: librarydomain.ReplyNote, Text: madeUpSecret})
	mustOK(t, err)
	down := f.reading(func(context.Context) error { return kernel.Unavailable("storage is down") })
	check := func(id string, want library.SecretCheck) {
		t.Helper()
		got, err := down.FirstShare(ctx, library.Caller{Account: f.owner}, id)
		mustOK(t, err)
		wantCheck(t, got.Check, want)
	}
	check(id, library.SecretCheck{State: library.CheckUnfinished, Version: 1, Number: 1})
	mustOK(t, f.Library.Rename(ctx, f.owner, id, madeUpSecret))
	check(id, foundIn(library.SecretInTitle))
	// Nobody can change the title of an agent's artifact, so it is not named.
	agents := f.post(t, madeUpSecret)
	f.postTo(t, agents, "Plan")
	check(agents, library.SecretCheck{State: library.CheckUnfinished, Version: 2, Number: 2})
}

// A reply's file that can't be read in the time leaves the look unfinished, in
// no version.
func TestTheFilesOfRepliesAreInTheTimeToo(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "text").ArtifactID
	_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.thread(t, id).Posts[0].ID, Kind: librarydomain.ReplyNote, Text: "log",
		Files: []media.FileRef{f.sentFile("log.txt", "clean")}})
	mustOK(t, err)
	hangs := f.reading(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		got, err := hangs.FirstShare(t.Context(), library.Caller{Account: f.owner}, id)
		mustOK(t, err)
		if took := time.Since(start); took != 3*time.Second || got.Files != 1 {
			t.Errorf("%s, %+v", took, got)
		}
		wantCheck(t, got.Check, library.SecretCheck{State: library.CheckUnfinished})
	})
}
