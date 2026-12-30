package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// setupMarkdown is setup with the server's own Markdown.
func setupMarkdown(t *testing.T) *fixture {
	t.Helper()
	f := setup(t)
	md := markdown.New()
	f.Library = library.NewService(library.Deps{Store: f.Store.Library(), Files: f.Files, Templates: catalog.NewService(f.Store.Catalog(), md, f.Clock),
		Renderer: md, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	return f
}

// The words an agent finishes with stand above the artifact for everybody who
// is let in, and are in no copy.
func TestASecretInTheClosingWords(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	_, err := f.Library.Done(ctx, f.a, id, "The login is "+madeUpSecret)
	mustOK(t, err)
	wantCheck(t, f.firstShare(t, id).Check, foundIn(library.SecretInReply))
	_, err = f.Library.Done(ctx, f.a, id, "All done")
	mustOK(t, err)
	wantCheck(t, f.firstShare(t, id).Check, library.SecretCheck{State: library.CheckClean})
}

// People read the rendered text: marks inside a word and characters written
// as codes hide nothing in a version, a filled template or a note's draft.
func TestTextIsReadAsItIsShown(t *testing.T) {
	inVersion := foundIn(library.SecretInText)
	inVersion.Version, inVersion.Number = 1, 1
	for name, c := range map[string]struct {
		body string
		want bool
	}{
		"a character as a code": {"&#112;assword=" + madeUpPassword, true},
		"a mark in the name":    {"pass**word**=" + madeUpPassword, true},
		"a mark at the value":   {"**Password:** " + madeUpPassword, true},
		"nothing":               {"**Plan:** ship on *Friday* &amp; rest", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := setupMarkdown(t)
			version, draft := inVersion, foundIn(library.SecretInDraft)
			if !c.want {
				version = library.SecretCheck{State: library.CheckClean}
				draft = version
			}
			wantCheck(t, f.firstShare(t, f.canvas(t, "Plan", c.body).ArtifactID).Check, version)
			filled, err := f.Library.Show(ctx, f.a, library.ShowInput{NewThread: true, Title: "Plan", RetryID: "t1", Attachments: note(c.body)})
			mustOK(t, err)
			wantCheck(t, f.firstShare(t, filled.ThreadID).Check, version)
			summed, err := f.Library.Show(ctx, f.a, library.ShowInput{NewThread: true, Title: "Plan", Summary: c.body, RetryID: "t2", Attachments: note("clean")})
			mustOK(t, err)
			wantCheck(t, f.firstShare(t, summed.ThreadID).Check, version)
			id := f.canvas(t, "Plan", "first").ArtifactID
			_, err = f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: id, Title: "Plan", Live: true, BaseVersion: 1, Body: c.body})
			mustOK(t, err)
			wantCheck(t, f.firstShare(t, id).Check, draft)
		})
	}
}

// A question's key goes to everybody who sees the question.
func TestASecretInAQuestionsKey(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	_, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "OK?", PostID: f.thread(t, id).Posts[0].ID, RetryID: "q1", Key: "ghp_" + strings.Repeat("A", 36)})
	mustOK(t, err)
	want := foundIn(library.SecretInQuestion)
	want.Kind = "github-token"
	wantCheck(t, f.firstShare(t, id).Check, want)
}
