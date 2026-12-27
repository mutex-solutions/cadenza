package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// limitedOwner is a member who may have n artifacts.
func limitedOwner(t *testing.T, f *fixture, n int64) kernel.OwnerID {
	t.Helper()
	f.Public(t)
	bob, _ := f.Member(t, "bob@example.com", account.RoleMember)
	if err := f.Accounts.SetQuota(ctx, f.owner, bob, account.QuotaInput{MaxArtifacts: n}); err != nil {
		t.Fatal(err)
	}
	return bob
}

func wantArtifactLimit(t *testing.T, err error, what string) {
	t.Helper()
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "artifact limit reached: 2 of 2 used") {
		t.Fatalf("%s over the limit: %v", what, err)
	}
}

// The artifact limit holds for what a person makes, not only for agents: new
// notes and uploads. A note that was begun is kept, whatever the limit.
func TestTheArtifactLimitHoldsForThePersonToo(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 2)
	file := media.FileRef{SHA256: strings.Repeat("a", 64), Size: 4, Type: media.TypePNG, Name: "a.png"}
	if _, err := f.Files.PrepareUpload(ctx, bob, []media.FileRef{file}); err != nil {
		t.Fatal(err)
	}
	f.Blobs.Put(file.SHA256, []byte("plan"))
	upload := func() (library.PublishOutput, error) {
		return f.Library.Upload(ctx, bob, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{file}})
	}
	first, err := upload()
	if err != nil {
		t.Fatal(err)
	}
	note, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "Note", Body: "words"})
	if err != nil {
		t.Fatalf("a note within the limit: %v", err)
	}
	_, err = f.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "One more", Body: "words"})
	wantArtifactLimit(t, err, "a new note")
	saved, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{ID: note.ID, Title: "Note", Body: "more words", Revision: &note.Revision})
	if err != nil {
		t.Fatalf("writing on in a note that was begun: %v", err)
	}
	if _, err := f.Library.PublishDraft(ctx, bob, library.PublishDraftInput{ID: note.ID, Revision: saved.Revision}); err != nil {
		t.Fatalf("publishing a note that was begun: %v", err)
	}
	_, err = upload()
	wantArtifactLimit(t, err, "an upload")
	_, err = f.Library.Import(ctx, bob, library.Imported{Title: "Opened", Body: "words"})
	wantArtifactLimit(t, err, "a .cadenza file")

	// Deleting makes room, and undoing that delete needs room again.
	if err := f.Library.Delete(ctx, bob, first.ArtifactID); err != nil {
		t.Fatal(err)
	}
	if _, err := upload(); err != nil {
		t.Fatalf("an upload after a delete: %v", err)
	}
	wantArtifactLimit(t, f.Library.Restore(ctx, bob, first.ArtifactID), "undoing a delete")
}

func TestUsageCountsReservedDraftAndExplainsRefusals(t *testing.T) {
	f := setup(t)
	bob := limitedOwner(t, f, 1)
	file := uploaded(t, f, bob, "a", "plan")
	d, err := f.Library.SaveDraft(ctx, bob, library.DraftInput{Body: "keep", Title: "Plan", Files: []media.FileRef{file}})
	mustOK(t, err)
	u, err := f.Accounts.Usage(ctx, bob)
	mustOK(t, err)
	if u.Artifacts != 1 || u.Bytes != 4 {
		t.Errorf("reserved draft: %+v", u)
	}
	_, err = f.Library.SaveDraft(ctx, bob, library.DraftInput{Title: "More", Body: "more"})
	if err == nil || !strings.Contains(err.Error(), "1 of 1") || !strings.Contains(err.Error(), "delete artifacts") {
		t.Errorf("artifact refusal: %v", err)
	}
	mustOK(t, f.Accounts.SetQuota(ctx, f.owner, bob, account.QuotaInput{MaxBytes: 4}))
	_, err = f.Files.PrepareUpload(ctx, bob, []media.FileRef{{SHA256: strings.Repeat("b", 64), Name: "more.png", Type: media.TypePNG, Size: 1}})
	if err == nil || !strings.Contains(err.Error(), "4 of 4 bytes") || !strings.Contains(err.Error(), "delete artifacts") {
		t.Errorf("file refusal: %v", err)
	}
	if data, ok := f.Blobs.Get(file.SHA256); !ok || string(data) != "plan" {
		t.Fatal("lost stored bytes")
	}
	kept, err := f.Library.Draft(ctx, bob, d.ID)
	mustOK(t, err)
	if kept.Body != "keep" || len(kept.Files) != 1 || kept.Files[0].SHA256 != file.SHA256 {
		t.Fatal("lost draft or file")
	}
}
