package library_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// wrappedStore exposes only the library store port. The updates pager must
// work through the interface, not a type assertion to a concrete method.
type wrappedStore struct{ library.Store }

// More than one page of rows filtered out (the session's own work) must not
// hide a readable artifact's update behind them.
func TestInboxUpdatesPagePastFilteredRows(t *testing.T) {
	f := setup(t)
	lib := library.NewService(library.Deps{
		Store: wrappedStore{f.Store.Library()}, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
	_, reader := f.Session(t, f.mk, "session-2")
	shared, err := lib.Show(ctx, f.a, library.ShowInput{Title: "Shared plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := lib.ReadArtifact(ctx, reader, shared.ThreadID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{
		ArtifactID: shared.ThreadID, Version: c.Version}}}); err != nil {
		t.Fatal(err)
	}
	// One readable update, older than the filtered own work below.
	f.postVersions(t, shared.ThreadID, "r2")

	// 50 newer rows that the reader owns (so the policy is not even asked):
	// they fill the first ArtifactUpdates page and must be skipped.
	for i := range 50 {
		f.Clock.Advance(time.Second)
		th := library.NewThread(reader, fmt.Sprintf("Own work %d", i), f.Clock.Now())
		th.NextSeq = 3 // two versions; the session knows version 1
		if err := f.Store.Library().CreateThread(ctx, th); err != nil {
			t.Fatal(err)
		}
		if err := f.Store.Library().RecordRead(ctx, f.owner, reader.SessionID,
			library.ReadVersion{ArtifactID: th.ID, Version: 1}, f.Clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	resp, err := lib.Responses(ctx, reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Updates) != 1 || resp.Updates[0].ArtifactID != shared.ThreadID || resp.Updates[0].Version != 2 {
		t.Fatalf("readable update behind filtered rows: %+v", resp.Updates)
	}
}

// receipts notes the versions a session's receipts stored: those written in a
// transaction, and those written on their own.
type receipts struct {
	library.Store
	inTx, alone *[]library.ReadVersion
	txs         *int
}

func (s receipts) RecordRead(ctx context.Context, owner kernel.OwnerID, session string, v library.ReadVersion, at time.Time) error {
	*s.alone = append(*s.alone, v)
	return s.Store.RecordRead(ctx, owner, session, v, at)
}

func (s receipts) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error {
		before := len(*s.inTx)
		err := fn(receiptsTx{r, s.inTx})
		if len(*s.inTx) > before {
			*s.txs++
		}
		return err
	})
}

type receiptsTx struct {
	library.Repo
	inTx *[]library.ReadVersion
}

func (r receiptsTx) RecordRead(ctx context.Context, owner kernel.OwnerID, session string, v library.ReadVersion, at time.Time) error {
	*r.inTx = append(*r.inTx, v)
	return r.Repo.RecordRead(ctx, owner, session, v, at)
}

// A receipt is kept only for artifacts the session can read, all of one call
// together; for any other name the answer is the same, and nothing is stored.
func TestReceiptsAreKeptOnlyForWhatTheSessionReads(t *testing.T) {
	f := setup(t)
	store := receipts{f.Store.Library(), &[]library.ReadVersion{}, &[]library.ReadVersion{}, new(int)}
	lib := library.NewService(library.Deps{
		Store: store, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
	_, reader := f.Session(t, f.mk, "session-2")
	readable, second, hidden := f.post(t, "Plan"), f.post(t, "Second plan"), f.post(t, "Hidden plan")
	mustOK(t, f.Permission.SetArtifactAccess(ctx, f.owner, hidden, permission.ArtifactAccessInput{Hidden: true}))
	ack := func(versions ...library.ArtifactVersion) error {
		return lib.Acknowledge(ctx, reader, library.AckInput{Versions: versions})
	}
	mustOK(t, ack(
		library.ArtifactVersion{ArtifactID: "t_does_not_exist", Version: 1},
		library.ArtifactVersion{ArtifactID: strings.Repeat("x", 19_000), Version: 1},
		library.ArtifactVersion{ArtifactID: readable, Version: 1},
		library.ArtifactVersion{ArtifactID: hidden, Version: 1},
		library.ArtifactVersion{ArtifactID: second, Version: 1}))
	want := []library.ReadVersion{{ArtifactID: readable, Version: 1}, {ArtifactID: second, Version: 1}}
	if !slices.Equal(*store.inTx, want) || len(*store.alone) != 0 || *store.txs != 1 {
		t.Fatalf("stored %d receipts together in %d transactions and %d alone, want only %v in one", len(*store.inTx), *store.txs, len(*store.alone), want)
	}
	// A call that is refused stores nothing at all.
	if err := ack(library.ArtifactVersion{ArtifactID: readable, Version: 2}, library.ArtifactVersion{ArtifactID: second}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a version without a number: %v", err)
	}
	if len(*store.inTx) != 2 || len(*store.alone) != 0 {
		t.Fatalf("a refused call stored receipts: %v, %v", *store.inTx, *store.alone)
	}
}
