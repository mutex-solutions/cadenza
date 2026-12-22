package library_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func refusedAsSecret(t *testing.T, what string, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), "looks like a secrets file") {
		t.Fatalf("%s: not refused as a secrets file: %v", what, err)
	}
}

// A file uploaded under a harmless name cannot be attached to a reply under
// a secret one: the name the reply gives is the one that would be stored.
func TestReplyRefusesSecretFileNames(t *testing.T) {
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	file := f.Upload("notes.webp", media.TypeWebP, []byte("KEY=1"))
	for _, name := range []string{".env", "id_rsa", "prod.env.txt"} {
		renamed := file
		renamed.Name = name
		_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote,
			Text: "see this", Files: []media.FileRef{renamed}})
		refusedAsSecret(t, name, err)
	}
	if _, err := f.Store.Files().GetFile(ctx, f.owner, file.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the refused file was recorded: %v", err)
	}
	replies, err := f.Store.Library().ListReplies(ctx, f.owner, show.ThreadID)
	mustOK(t, err)
	if len(replies) != 0 {
		t.Fatalf("a refused reply was added: %+v", replies)
	}
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: show.PostID, Kind: librarydomain.ReplyNote,
		Text: "see this", Files: []media.FileRef{file}})
	mustOK(t, err)
}

// The same holds for an agent's post, for a single file and for a file
// inside a template.
func TestAgentPostRefusesSecretFileNames(t *testing.T) {
	f := setup(t)
	file := f.UploadAs(t, f.a, "notes.webp", media.TypeWebP, []byte("KEY=1"))
	renamed := file
	renamed.Name = ".env"
	data, _ := json.Marshal(map[string]any{
		"summary": "One step instead of two.",
		"before":  map[string]any{"file": renamed},
		"after":   map[string]any{"file": f.UploadAs(t, f.a, "after.webp", media.TypeWebP, []byte("after-bytes"))},
		"changes": []string{"Step 2 removed"},
	})
	for what, att := range map[string]library.AttachmentInput{
		"a file":            {File: &renamed},
		"a template's file": {Template: "ui-change", Data: data},
	} {
		_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: kernel.NewID("r"),
			Attachments: []library.AttachmentInput{att}})
		refusedAsSecret(t, what, err)
	}
	if _, err := f.Store.Files().GetFile(ctx, f.owner, file.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the refused file was recorded: %v", err)
	}
	if p := f.page(t, library.Query{}); len(p.Items) != 0 {
		t.Fatalf("a refused post made an artifact: %+v", p.Items)
	}
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "x", RetryID: kernel.NewID("r"),
		Attachments: []library.AttachmentInput{{File: &file}}})
	mustOK(t, err)
}
