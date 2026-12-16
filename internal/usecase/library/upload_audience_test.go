package library_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// uploadWith creates an owner upload of ref with in's audience.
func uploadWith(t *testing.T, f *fixture, ref media.FileRef, in library.UploadArtifactInput) library.PublishOutput {
	t.Helper()
	in.Files = []media.FileRef{ref}
	out, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Upload stores "Only you" in the upload's transaction: at level 4 an agent
// never reads it.
func TestUploadOnlyYouWithTheArtifact(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	up := uploadWith(t, f, ref, library.UploadArtifactInput{Rule: permissiondomain.RuleOwnerOnly})
	acc, err := f.Permission.ArtifactAccess(ctx, f.owner, up.ArtifactID)
	if err != nil || acc.Rule != permissiondomain.RuleOwnerOnly || acc.Hidden {
		t.Fatalf("access %+v %v", acc, err)
	}
	if up.Rule != permissiondomain.RuleOwnerOnly || up.Hidden {
		t.Fatalf("upload output does not echo its audience: %+v", up)
	}
	if readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("Only you lets an agent read the upload")
	}
}

// Upload stores a machine rule and Hidden in its transaction too.
func TestUploadMachineAndHiddenAudience(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	other := f.Machine(t, "vm-04")
	_, b := f.Session(t, other, "session-2")
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))

	mine := uploadWith(t, f, ref, library.UploadArtifactInput{Rule: permissiondomain.RuleMachine, MachineID: f.a.MachineID})
	acc, err := f.Permission.ArtifactAccess(ctx, f.owner, mine.ArtifactID)
	if err != nil || acc.Rule != permissiondomain.RuleMachine || acc.MachineID != f.a.MachineID {
		t.Fatalf("machine access %+v %v", acc, err)
	}
	if !readable(t, f, f.a, mine.ArtifactID, kernel.KindForbidden) {
		t.Fatal("the chosen machine cannot read the upload")
	}
	if readable(t, f, b, mine.ArtifactID, kernel.KindForbidden) {
		t.Fatal("another machine reads the upload")
	}

	hidden := uploadWith(t, f, ref, library.UploadArtifactInput{Rule: permissiondomain.RuleFollow, Hidden: true})
	acc, err = f.Permission.ArtifactAccess(ctx, f.owner, hidden.ArtifactID)
	if err != nil || !acc.Hidden {
		t.Fatalf("hidden access %+v %v", acc, err)
	}
	if hidden.Rule != permissiondomain.RuleFollow || !hidden.Hidden {
		t.Fatalf("hidden upload output does not echo its audience: %+v", hidden)
	}
	if readable(t, f, f.a, hidden.ArtifactID, kernel.KindNotFound) {
		t.Fatal("a hidden upload looks present to agents")
	}
}

// Repeating a retry id with the same audience returns the first result;
// asking for a different audience is refused and leaves the artifact as it
// was.
func TestUploadRetryChecksAudience(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	in := library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "same", Rule: permissiondomain.RuleOwnerOnly}
	first, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil || again != first {
		t.Fatalf("same audience replay: %+v %v, want %+v", again, err, first)
	}
	in.Rule = permissiondomain.RuleAllAgents
	if _, err := f.Library.Upload(ctx, f.owner, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("changed audience replay: %v, want conflict", err)
	}
	acc, err := f.Permission.ArtifactAccess(ctx, f.owner, first.ArtifactID)
	if err != nil || acc.Rule != permissiondomain.RuleOwnerOnly {
		t.Fatalf("replay changed the audience: %+v %v", acc, err)
	}
}

// A retry that omits the audience against a stored non-default audience
// asks for a different audience and is refused too.
func TestUploadRetryOmittedAudienceConflicts(t *testing.T) {
	f := setup(t)
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	in := library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "omit", Rule: permissiondomain.RuleOwnerOnly}
	first, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	omitted := in
	omitted.Rule, omitted.MachineID, omitted.Hidden = "", "", false
	if _, err := f.Library.Upload(ctx, f.owner, omitted); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("omitted audience replay: %v, want conflict", err)
	}
	acc, err := f.Permission.ArtifactAccess(ctx, f.owner, first.ArtifactID)
	if err != nil || acc.Rule != permissiondomain.RuleOwnerOnly {
		t.Fatalf("omitted replay changed the audience: %+v %v", acc, err)
	}
}

// A late retry after the owner changed Who can read returns the first result
// and leaves the owner's newer setting in place.
func TestUploadRetryAfterOwnerChangeReturnsFirst(t *testing.T) {
	f := setup(t)
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	in := library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "late", Rule: permissiondomain.RuleOwnerOnly}
	first, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Permission.SetArtifactAccess(ctx, f.owner, first.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}); err != nil {
		t.Fatal(err)
	}
	again, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil || again != first {
		t.Fatalf("late retry: %+v %v, want %+v", again, err, first)
	}
	acc, err := f.Permission.ArtifactAccess(ctx, f.owner, first.ArtifactID)
	if err != nil || acc.Rule != permissiondomain.RuleAllAgents {
		t.Fatalf("late retry changed the owner's setting: %+v %v", acc, err)
	}
}

// A replay conflict is final: the transaction is not run a second time as
// if it had lost the insert.
func TestUploadReplayConflictRunsOnce(t *testing.T) {
	f := setup(t)
	calls := 0
	lib := library.NewService(library.Deps{Store: countingStore{Store: f.Store.Library(), calls: &calls}, Files: f.Files,
		Templates: f.Catalog, Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus,
		Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	in := library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "once", Rule: permissiondomain.RuleOwnerOnly}
	if _, err := lib.Upload(ctx, f.owner, in); err != nil {
		t.Fatal(err)
	}
	calls = 0
	in.Rule = permissiondomain.RuleAllAgents
	if _, err := lib.Upload(ctx, f.owner, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("changed audience replay: %v", err)
	}
	if calls != 1 {
		t.Fatalf("replay conflict ran %d transactions, want 1", calls)
	}
}

type countingStore struct {
	library.Store
	calls *int
}

func (s countingStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	(*s.calls)++
	return s.Store.InTx(ctx, fn)
}

// An unknown rule or missing machine refuses the upload without making an
// artifact.
func TestUploadRefusesBadAudience(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	before := len(f.page(t, library.Query{}).Items)
	bad := map[string]struct {
		in   library.UploadArtifactInput
		kind kernel.Kind
	}{
		"unknown rule":    {library.UploadArtifactInput{Rule: "anyone"}, kernel.KindInvalid},
		"missing machine": {library.UploadArtifactInput{Rule: permissiondomain.RuleMachine, MachineID: "m_missing"}, kernel.KindNotFound},
	}
	for name, c := range bad {
		c.in.Files = []media.FileRef{ref}
		if _, err := f.Library.Upload(ctx, f.owner, c.in); !kernel.Is(err, c.kind) {
			t.Errorf("%s: %v, want %s", name, err, c.kind)
		}
	}
	if after := len(f.page(t, library.Query{}).Items); after != before {
		t.Fatalf("a refused audience still made an artifact: %d, want %d", after, before)
	}
}

// failingAudienceRepo refuses the audience write after the artifact is
// created in its transaction.
type failingAudienceRepo struct {
	library.Repo
}

func (r *failingAudienceRepo) SaveArtifactSetting(context.Context, kernel.OwnerID, permissiondomain.Setting) error {
	return errors.New("audience write failed")
}

// failingAudienceStore hands each transaction the failing repo.
type failingAudienceStore struct {
	library.Store
}

func (s failingAudienceStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error {
		return fn(&failingAudienceRepo{Repo: r})
	})
}

// A failed audience write rolls back the upload with it: no artifact exists
// without the audience it was created with.
func TestUploadAudienceRollsBackWithUpload(t *testing.T) {
	f := setup(t)
	lib := library.NewService(library.Deps{Store: failingAudienceStore{Store: f.Store.Library()}, Files: f.Files,
		Templates: f.Catalog, Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus,
		Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	_, err := lib.Upload(ctx, f.owner, library.UploadArtifactInput{Files: []media.FileRef{ref}, Rule: permissiondomain.RuleOwnerOnly})
	if err == nil {
		t.Fatal("the failed audience write did not fail the upload")
	}
	p, err := f.Library.Library(ctx, f.owner, library.Query{})
	if err != nil || len(p.Items) != 0 || p.Counts.Total != 0 {
		t.Fatalf("the upload outlived its audience: %+v %v", p, err)
	}
}
