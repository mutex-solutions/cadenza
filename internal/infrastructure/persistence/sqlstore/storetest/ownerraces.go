package storetest

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// storedFiles is library.Files for races on files that are all stored.
type storedFiles struct{ library.Files }

func (storedFiles) Confirm(context.Context, kernel.OwnerID, []media.FileRef) error { return nil }
func (storedFiles) ConfirmWith(_ context.Context, _ kernel.OwnerID, _ []media.FileRef, store func(files.RecordFiles) error) error {
	return store(func(context.Context, files.Recorder) error { return nil })
}
func (f storedFiles) ConfirmFor(ctx context.Context, _, owner kernel.OwnerID, refs []media.FileRef, store func(files.RecordFiles) error) error {
	return f.ConfirmWith(ctx, owner, refs, store)
}
func (storedFiles) DownloadURL(context.Context, kernel.OwnerID, string, string) (files.FileURL, error) {
	return files.FileURL{}, nil
}
func (storedFiles) Open(context.Context, kernel.OwnerID, string) (io.ReadCloser, error) {
	return nil, kernel.NotFound("no bytes")
}
func (storedFiles) RowURLs(_ context.Context, _ kernel.OwnerID, rows [][]media.FileRef) ([]string, error) {
	return make([]string, len(rows)), nil
}
func (storedFiles) PrepareAgentUpload(context.Context, kernel.OwnerID, string, []media.FileRef) (files.UploadResponse, error) {
	return files.UploadResponse{}, nil
}
func (storedFiles) FileUse(context.Context, kernel.OwnerID, string, string) (files.Use, error) {
	return files.Use{}, nil
}
func (storedFiles) Reuploaded(context.Context, kernel.OwnerID, string, media.FileRef) (bool, error) {
	return false, nil
}
func (storedFiles) ConfirmAgent(context.Context, kernel.OwnerID, string, []media.FileRef) error {
	return nil
}

func (storedFiles) DropEach(context.Context, []string, func(string, error) bool) error { return nil }

// plainText renders Markdown as itself.
type plainText struct{}

func (plainText) Render(md string) string { return md }

// ownerRace is two changes the owner makes to one artifact at the same
// moment, and what must hold once both are done, whichever came first.
type ownerRace struct {
	name     string
	act, end func(lib *library.Service, id string) error
	check    func(t *library.Thread) error
}

// testOwnerChangeRaces runs changes the owner makes to an artifact against
// each other. Each loads the artifact and writes it back; on Postgres they
// really run side by side, so without the row lock one would write back
// what it read and undo the other.
func testOwnerChangeRaces(t *testing.T, s Store) {
	haveAccount(s, owner)
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	unpublish := func(lib *library.Service, id string) error { return lib.SetPublished(ctx, owner, id, false) }
	rename := func(lib *library.Service, id string) error { return lib.Rename(ctx, owner, id, "Renamed "+id) }
	for _, r := range []ownerRace{
		{"mark read, unpublish", func(lib *library.Service, id string) error { return lib.MarkRead(ctx, owner, id) }, unpublish, stillUnpublished},
		{"rename, unpublish", rename, unpublish, func(th *library.Thread) error {
			return firstErr(stillUnpublished(th), renamed(th))
		}},
		{"archive, rename", func(lib *library.Service, id string) error {
			return lib.SetThreadStatus(ctx, owner, id, library.ThreadStatusInput{Status: librarydomain.ThreadArchived})
		}, rename, func(th *library.Thread) error {
			if th.Status != librarydomain.ThreadArchived {
				return fmt.Errorf("status %q", th.Status)
			}
			return renamed(th)
		}},
		{"publish a version, unpublish", publishDraft, unpublish, func(th *library.Thread) error {
			if th.NextSeq != 3 {
				return fmt.Errorf("next_seq %d after two versions", th.NextSeq)
			}
			return nil
		}},
		{"publish a version, rename", publishDraft, rename, func(th *library.Thread) error {
			if th.NextSeq != 3 {
				return fmt.Errorf("next_seq %d after two versions", th.NextSeq)
			}
			return nil
		}},
	} {
		t.Run(r.name, func(t *testing.T) { runOwnerRace(t, s, lib, r) })
	}
}

// testNothingOutlivesADelete: requests, grants and rules for an artifact
// that was deleted after the caller looked it up are refused, through the
// real store on both engines.
func testNothingOutlivesADelete(t *testing.T, s Store) {
	mID, sID := seed(t, s)
	c := ownerCanvas(t, s, "Gone soon")
	stale := c.Artifact()
	must(t, s.Library().RemoveArtifact(ctx, c, t0))
	perms := permission.NewService(permission.Deps{Store: s.Permission(), Artifacts: anyArtifact{}, Clock: kernel.NewFakeClock(t0),
		Publisher: eventlog.NewBus(0)})
	v := permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}
	if _, err := perms.Request(ctx, v, stale, "stale", false); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("request: %v", err)
	}
	if _, err := perms.AddGrant(ctx, owner, permission.GrantInput{ArtifactID: c.ID, Scope: permissiondomain.ScopeMachine, SubjectID: mID}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("grant: %v", err)
	}
	if rs, _ := s.Permission().ListOpenRequests(ctx, owner, t0); len(rs) != 0 {
		t.Fatalf("an orphan request: %+v", rs)
	}
}

// testUploadDoubleSubmit sends the same upload many times at once, as a
// double click or a phone's retry does: every call returns the first
// upload, and there is one artifact.
func testUploadDoubleSubmit(t *testing.T, s Store) {
	haveAccount(s, owner)
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	ref := media.FileRef{SHA256: sha('e'), Size: 3, Type: media.TypePDF, Name: "plan.pdf"}
	must(t, s.Files().SaveFile(ctx, fileRecord(ref.SHA256, ref.Size)))
	outs := make([]library.PublishOutput, raceCalls)
	errs := make([]error, raceCalls)
	parallel(func(i int) {
		outs[i], errs[i] = lib.Upload(ctx, owner, library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "twice"})
	})
	for i := range outs {
		if errs[i] != nil || outs[i] != outs[0] {
			t.Fatalf("call %d: %+v %v, want %+v", i, outs[i], errs[i], outs[0])
		}
	}
	rows, err := s.Library().ListThreads(ctx, owner, true, raceCalls)
	must(t, err)
	if len(rows) != 1 {
		t.Fatalf("%d artifacts, want one", len(rows))
	}
}

// runOwnerRace races r on racePairs fresh canvases and checks each.
func runOwnerRace(t *testing.T, s Store, lib *library.Service, r ownerRace) {
	ids := make([]string, racePairs)
	for i := range ids {
		ids[i] = ownerCanvas(t, s, fmt.Sprintf("Canvas %d", i)).ID
	}
	errs := make([]error, raceCalls)
	raceSides(func(p int) { errs[2*p] = r.act(lib, ids[p]) }, func(p int) { errs[2*p+1] = r.end(lib, ids[p]) })
	for i, err := range errs {
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	for _, id := range ids {
		th, err := s.Library().GetThread(ctx, owner, id)
		must(t, err)
		if err := r.check(th); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
}

// publishDraft saves a draft of the canvas, as the app does, and publishes
// it as the canvas's next version.
func publishDraft(lib *library.Service, id string) error {
	d, err := lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: id, Title: "Next", Body: "v2"})
	if err != nil {
		return err
	}
	_, err = lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
	return err
}

func stillUnpublished(th *library.Thread) error {
	if !th.Unpublished {
		return fmt.Errorf("the unpublish was undone")
	}
	return nil
}

func renamed(th *library.Thread) error {
	if th.Title != "Renamed "+th.ID {
		return fmt.Errorf("the rename was undone: %q", th.Title)
	}
	return nil
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
