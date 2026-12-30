package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// discarded is the error alone of a DiscardDraft.
func discarded(_ string, err error) error { return err }

// An app from before 0.3.2 names no revision, and the server remembers what
// it saved last. Another account's draft with the same id does not change
// that: the app goes on in its one draft and publishes it.
func TestSameDraftIDOfAnotherAccountLeavesAnOlderAppAlone(t *testing.T) {
	const other = kernel.OwnerID("o_other")
	for name, meddle := range map[string]func(*fixture, string) error{
		"saved": func(f *fixture, id string) error {
			_, err := f.Library.SaveDraft(ctx, other, library.DraftInput{NewID: id, Title: "Theirs", Body: "x"})
			return err
		},
		"saved and discarded": func(f *fixture, id string) error {
			none := int64(0)
			if _, err := f.Library.SaveDraft(ctx, other, library.DraftInput{NewID: id, Title: "Theirs", Body: "x", Revision: &none}); err != nil {
				return err
			}
			return discarded(f.Library.DiscardDraft(ctx, other, id, 0))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			testkit.AddAccounts(t, f.Store, other)
			d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "one"})
			mustOK(t, err)
			mustOK(t, meddle(f, d.ID))
			for _, body := range []string{"one two", "one two three"} {
				out, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ID: d.ID, Title: "Plan", Body: body})
				mustOK(t, err)
				if out.OtherDraft != "" {
					t.Errorf("the save of %q put the text before it aside as %s", body, out.OtherDraft)
				}
			}
			if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID}); err != nil {
				t.Errorf("publish: %v", err)
			}
		})
	}
}
