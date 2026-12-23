package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A sweep that wants to forget a file while a draft that uses it is being
// saved waits for the save, and only then looks for uses: looking first, it
// would find none and forget the file once the save commits.
func TestForgettingAFileWaitsForTheSaveThatUsesIt(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s := openForTest(t, url)
	const owner = kernel.OwnerID("o_1")
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	ref := media.FileRef{SHA256: strings.Repeat("a", 64), Size: 3, Type: media.TypePNG, Name: "a.png"}
	must(t, s.Files().SaveFile(ctx, &files.Record{Owner: owner, SHA256: ref.SHA256, Size: ref.Size, Type: ref.Type, Name: ref.Name, CreatedAt: t0}))
	lib := s.Library()

	forgot := make(chan error, 1)
	must(t, lib.InTx(ctx, func(r library.Repo) error {
		if err := r.HoldFiles(ctx, owner, []string{ref.SHA256}); err != nil {
			return err
		}
		go func() {
			forgot <- lib.InTx(ctx, func(r library.Repo) error {
				return r.ForgetUnused(ctx, library.OwnedFile{Owner: owner, SHA256: ref.SHA256})
			})
		}()
		waitForLockWait(ctx, t, s)
		return r.CreateDraft(ctx, &library.Draft{ID: "d_1", Owner: owner, Title: "x", Files: []media.FileRef{ref}, CreatedAt: t0, UpdatedAt: t0})
	}))
	must(t, <-forgot)
	if _, err := s.Files().GetFile(ctx, owner, ref.SHA256); err != nil {
		t.Fatalf("a draft was saved and its file forgotten: %v", err)
	}
}
