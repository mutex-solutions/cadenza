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
	fresh []bool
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
