package library_test

import (
	"context"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// freshReads notes how each drawing an agent posts was asked for.
type freshReads struct {
	*files.Service
	fresh     []bool
	confirmed int
}

func (r *freshReads) ReadAgentUpload(ctx context.Context, owner kernel.OwnerID, session string, ref media.FileRef, fresh bool, limit int64) ([]byte, error) {
	r.fresh = append(r.fresh, fresh)
	return r.Service.ReadAgentUpload(ctx, owner, session, ref, fresh, limit)
}

// A drawing nobody posted yet is read as fresh, so its record isn't looked up
// a second time. One that has a record is read as before.
func TestAnAgentsDrawingIsReadAsFreshOnlyWithoutARecord(t *testing.T) {
	f := setup(t)
	reads := &freshReads{Service: f.Files}
	lib := library.NewService(library.Deps{Store: f.Store.Library(), Files: reads, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	scene := f.UploadAs(t, f.a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Plan"}]}`))
	for _, retry := range []string{"first", "again"} {
		in := library.ShowInput{Title: "Plan", NewThread: true, RetryID: retry, Attachments: []library.AttachmentInput{{File: &scene}}}
		if _, err := lib.Show(ctx, f.a, in); err != nil {
			t.Fatalf("%s: %v", retry, err)
		}
	}
	if want := []bool{true, false}; !slices.Equal(reads.fresh, want) {
		t.Errorf("read as fresh %v, want %v", reads.fresh, want)
	}
}

func TestDrawingPostChecksVersionBeforeReading(t *testing.T) {
	f := setup(t)
	reads := &freshReads{Service: f.Files}
	lib := library.NewService(library.Deps{Store: f.Store.Library(), Files: reads, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	scene := f.UploadAs(t, f.a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Plan"}]}`))
	in := library.ShowInput{Title: "Plan", RetryID: "first", Attachments: []library.AttachmentInput{{File: &scene}}}
	first, err := lib.Show(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	in.ThreadID, in.RetryID, in.BaseVersion = first.ThreadID, "second", 1
	if _, err = lib.Show(ctx, f.a, in); err != nil {
		t.Fatal(err)
	}
	in.RetryID = "stale"
	if _, err = lib.Show(ctx, f.a, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("stale: %v", err)
	}
	if len(reads.fresh) != 2 {
		t.Errorf("read the scene %d times, want 2", len(reads.fresh))
	}
}

func (r *freshReads) ReadConfirmed(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error) {
	r.confirmed++
	return r.Service.ReadConfirmed(ctx, ref, limit)
}

func TestMixedPostChecksVersionBeforeReading(t *testing.T) {
	f := setup(t)
	reads := &freshReads{Service: f.Files}
	lib := library.NewService(library.Deps{Store: f.Store.Library(), Files: reads, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	scene := f.UploadAs(t, f.a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Plan"}]}`))
	photo := f.UploadAs(t, f.a, "plan.png", media.TypePNG, []byte("png"))
	in := library.ShowInput{Title: "Plan", RetryID: "start", Attachments: []library.AttachmentInput{{File: &photo}}}
	first, err := lib.Show(ctx, f.a, in)
	if err != nil {
		t.Fatal(err)
	}
	in.ThreadID, in.RetryID, in.BaseVersion = first.ThreadID, "future", 2
	in.Attachments = append(in.Attachments, library.AttachmentInput{File: &scene})
	if _, err := lib.Show(ctx, f.a, in); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("future version: %v", err)
	}
	if reads.confirmed != 0 {
		t.Errorf("read %d files before rejecting the version", reads.confirmed)
	}
}
