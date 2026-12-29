package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const family = "👨\u200d👩\u200d👧\u200d👦"

// A title may have 200 characters as people see them, however many of
// Unicode's each is made of.
func TestANoteTitledWithJoinedEmojiIsSaved(t *testing.T) {
	f := setup(t)
	for _, title := range []string{strings.Repeat(family, 29), strings.Repeat("🇻🇳", 200), strings.Repeat("a", 200)} {
		d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: title, Body: "text"})
		mustOK(t, err)
		if got, err := f.Library.Draft(ctx, f.owner, d.ID); err != nil || got.Title != title {
			t.Errorf("kept %.40q, %v", got.Title, err)
		}
	}
	// Joiners between so many accents, which composing puts there, are counted too.
	for title, want := range map[string]string{
		strings.Repeat("🇻🇳", 201):            "title is too long (201 characters; the limit is 200)",
		"a" + strings.Repeat("\u0302", 2000): "title is too long (4132 bytes; the limit is 3200)",
	} {
		_, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: title})
		if !kernel.Is(err, kernel.KindInvalid) || err.Error() != want {
			t.Errorf("said %v, want %s", err, want)
		}
	}
}

func TestATitleFromAQuestionEndsAfterAWholeCharacter(t *testing.T) {
	for last, text := range map[string]string{family: family + " what?", "🇻🇳": "🇻🇳 what?", "x\u0301": "x\u0301 what?"} {
		f := setup(t)
		want := strings.Repeat("a", 199) + last
		out, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: strings.Repeat("a", 199) + text, RetryID: last})
		mustOK(t, err)
		th, err := f.Store.Library().GetThread(ctx, f.owner, out.ThreadID)
		mustOK(t, err)
		if th.Title != want {
			t.Errorf("titled …%+q, want …%+q", th.Title[190:], want[190:])
		}
	}
}

// Every title a person or an agent gives an artifact has the same limit.
func TestEveryTitleIsCountedAsPeopleSeeIt(t *testing.T) {
	full := strings.Repeat("🇻🇳", library.MaxTitle)
	try := map[string]func(title string) error{
		"a new artifact": func(title string) error {
			_, err := library.NewOwnerArtifact("o1", librarydomain.KindCanvas, title, testkit.Start)
			return err
		},
		"a new name": func(title string) error {
			a, err := library.NewOwnerArtifact("o1", librarydomain.KindCanvas, "Plan", testkit.Start)
			mustOK(t, err)
			return a.Rename(title, testkit.Start)
		},
		"a version": func(title string) error {
			a, err := library.NewOwnerArtifact("o1", librarydomain.KindCanvas, "Plan", testkit.Start)
			mustOK(t, err)
			_, err = a.PublishVersion(title, testkit.Start)
			return err
		},
		"an agent's post": func(title string) error {
			f := setup(t)
			_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: title, RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
			return err
		},
	}
	for what, give := range try {
		if err := give(full); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		if err := give(full + "a"); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s with one more: %v", what, err)
		}
	}
}

func TestATitleTakenFromTextIsCountedAsPeopleSeeIt(t *testing.T) {
	f := setup(t)
	full := strings.Repeat("🇻🇳", library.MaxTitle)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Body: full + "🇻🇳\n\ntext"})
	mustOK(t, err)
	list, err := f.Library.Drafts(ctx, f.owner)
	mustOK(t, err)
	if len(list.Drafts) != 1 || list.Drafts[0].ID != d.ID || list.Drafts[0].FirstLine != full {
		t.Errorf("a note's first line: %+v", list)
	}
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Plan", Text: "Ship?", Notify: full + "🇻🇳", RetryID: "q1"})
	mustOK(t, err)
	q, err := f.Store.Library().GetQuestion(ctx, f.owner, ask.QuestionID)
	mustOK(t, err)
	if q.NotifyTitle != full {
		t.Errorf("a notification's title: %+q", q.NotifyTitle)
	}
}
