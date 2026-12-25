package sharing_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// activeCopies is what Settings still lists as out there.
func (f *fixture) activeCopies(t *testing.T) int {
	t.Helper()
	sent, err := f.Store.Sharing().ListActiveSent(ctx, f.ana, f.artifact)
	must(t, err)
	return len(sent)
}

func (f *fixture) wantDeleted(t *testing.T, want bool) {
	t.Helper()
	_, err := f.Library.ThreadView(ctx, f.ana, f.artifact)
	if kernel.Is(err, kernel.KindNotFound) != want {
		t.Fatalf("the artifact: %v, want deleted %v", err, want)
	}
}

// A link older than the 1,000 rows the history shows is still found.
func TestDeleteWithCopiesFindsOneBehindALongHistory(t *testing.T) {
	f := setup(t)
	_, host, slug := f.link(t)
	f.send(t, "@bao")
	f.Clock.Advance(time.Minute)
	must(t, f.Store.Sharing().InTx(ctx, func(r sharing.Repo) error {
		for range 1001 {
			s := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Old", Version: 1},
				sharingdomain.AudiencePublic, false, f.Clock.Now())
			s.HostID, s.RemoteID = host.ID, kernel.NewID("c")
			s.Remove(f.Clock.Now())
			if err := r.CreateSent(ctx, s); err != nil {
				return err
			}
		}
		return nil
	}))
	n, err := f.Sharing.DeleteWithCopies(ctx, f.ana, f.artifact)
	must(t, err)
	f.wantDeleted(t, true)
	if left := f.activeCopies(t); n != 2 || left != 0 {
		t.Fatalf("removed %d, %d left", n, left)
	}
	_, err = f.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "the public page")
	if got := f.shared(t, f.bao); len(got) != 0 {
		t.Fatalf("the person still has %+v", got)
	}
	_, err = f.Sharing.DeleteWithCopies(ctx, f.ana, f.artifact)
	wantKind(t, err, kernel.KindNotFound, "deleting it again")
}

// farSource is a source on another server that takes everything; a test
// runs a step while it answers, as another tab would.
type farSource struct {
	onCreate, onRemove func()
	removeErr          error
}

func (*farSource) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	return false, nil
}

func (*farSource) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, nil
}

func (r *farSource) Create(context.Context, sharing.Conn, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	once(&r.onCreate)
	return sharing.IncomingCopyOutput{ID: kernel.NewID("c"), Link: "https://far.test/p/x", State: sharingdomain.CopyPublic}, nil
}

func (r *farSource) Remove(context.Context, sharing.Conn, string) error {
	once(&r.onRemove)
	return r.removeErr
}

func once(step *func()) {
	if do := *step; do != nil {
		*step = nil
		do()
	}
}

// far gives Ana a source on another server, and a service that reaches it.
func (f *fixture) far(t *testing.T) (*sharing.Service, *farSource, string) {
	t.Helper()
	h, err := f.Sharing.AddHost(ctx, f.ana, sharing.ShareHostInput{URL: "http://127.0.0.1:1", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	r := &farSource{}
	return testService(f, f.Store.Sharing(), r), r, h.ID
}

func TestDeleteWithCopiesTakesACopyMadeMeanwhile(t *testing.T) {
	f := setup(t)
	svc, remote, host := f.far(t)
	_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	remote.onRemove = func() { f.send(t, "@bao") }
	n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
	must(t, err)
	f.wantDeleted(t, true)
	if left := f.activeCopies(t); n != 2 || left != 0 {
		t.Fatalf("removed %d, %d left", n, left)
	}
}

func TestDeleteWithCopiesKeepsTheArtifactWhenACopyStays(t *testing.T) {
	f := setup(t)
	svc, remote, host := f.far(t)
	_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	remote.removeErr = kernel.Unavailable("the source is down")
	_, err = svc.DeleteWithCopies(ctx, f.ana, f.artifact)
	wantKind(t, err, kernel.KindUnavailable, "a source that is down")
	f.wantDeleted(t, false)
	if left := f.activeCopies(t); left != 1 {
		t.Fatalf("%d copies listed, want 1", left)
	}
}

func TestDeleteWithCopiesReportsPartialRemoval(t *testing.T) {
	for _, many := range []bool{false, true} {
		name := "one removal"
		if many {
			name = "multiple removals"
		}
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			svc, remote, host := f.far(t)
			source := "Team site"
			_, err := svc.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{Name: &source})
			must(t, err)
			_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			must(t, err)
			f.Clock.Advance(time.Minute)
			link, local, slug := f.link(t)
			want := "Already removed: the public link on “" + local.Name + "”."
			count := 1
			if many {
				f.Clock.Advance(time.Minute)
				f.send(t, "@bao")
				want = "Already removed: the copy sent to @bao on this server; the public link on “" + local.Name + "”."
				count++
			}

			remote.removeErr = kernel.Unavailable(`can't reach the source: Delete "https://far.test/api/v1/incoming-copies/c_x"`)
			n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
			wantKind(t, err, kernel.KindUnavailable, "partial removal")
			f.wantDeleted(t, false)
			if n != count || f.activeCopies(t) != 1 {
				t.Fatalf("removed %d, want %d with one left", n, count)
			}
			f.wantRemoved(t, link.ID)
			_, pageErr := f.Sharing.PublicCopy(ctx, slug)
			wantKind(t, pageErr, kernel.KindNotFound, "removed public page")
			var problem *kernel.Error
			if !errors.As(err, &problem) || !strings.Contains(problem.Msg, "Can't reach “Team site”. The artifact was not deleted.") ||
				!strings.Contains(problem.Msg, want) || strings.Contains(problem.Msg+problem.Fix, "https://") ||
				problem.Fix != "Try again when “Team site” works again" {
				t.Errorf("partial removal didn't explain what happened: %v", err)
			}

			remote.removeErr = nil
			n, err = svc.DeleteWithCopies(ctx, f.ana, f.artifact)
			must(t, err)
			f.wantDeleted(t, true)
			if n != 1 || f.activeCopies(t) != 0 {
				t.Fatalf("retry removed %d copies, want only the one left", n)
			}
		})
	}
}

// A copy that reaches its source after the original was deleted goes too; if
// it can't, it stays listed.
func TestCopyMadeWhileItsOriginalIsDeleted(t *testing.T) {
	for _, tc := range []struct {
		name      string
		removeErr error
		kind      kernel.Kind
		left      int
	}{
		{"goes too", nil, kernel.KindNotFound, 0},
		{"stays listed", kernel.Unavailable("the source is down"), kernel.KindConflict, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			svc, remote, host := f.far(t)
			remote.onCreate = func() {
				if _, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact); err != nil {
					t.Error(err)
				}
			}
			remote.removeErr = tc.removeErr
			_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			wantKind(t, err, tc.kind, "publishing")
			if left := f.activeCopies(t); left != tc.left {
				t.Fatalf("%d copies listed, want %d", left, tc.left)
			}
		})
	}
}
