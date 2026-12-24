package sharing_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const remoteLink = "https://far.test/p/x"

func (f *fixture) reviewDeleteService(remote *farSource, checker links, artifacts sharing.Artifacts, log *slog.Logger) *sharing.Service {
	return sharing.NewService(sharing.Deps{
		Store: f.Store.Sharing(), Artifacts: artifacts, Files: f.Files, Remote: remote, LinkChecker: checker,
		Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus,
		BaseURL: f.BaseURL, AllowLoopback: true, Log: log,
	})
}

func TestDeleteWithCopiesPreservesFailure(t *testing.T) {
	refused := &sharing.KeyRefused{Err: kernel.Forbidden("disconnected there")}
	rate := kernel.RateLimited(42 * time.Second)
	unreachable := kernel.Unavailable(`can't reach the source: Delete "https://far.test/api/v1/incoming-copies/c_x": connection refused`).WithFix("check the source is up and its address in Settings → Sharing")
	refusalFix := "open " + remoteLink + " signed in to the account that holds it, press Remove this page, then remove the link here again"
	for _, tc := range []struct {
		name        string
		cause       error
		forgotten   bool
		state       sharing.LinkState
		kind        kernel.Kind
		reason, fix string
	}{
		{"key refused", refused, false, sharing.LinkUnknown, kernel.KindConflict, "so it may still be public", refusalFix},
		{"forgotten source", nil, true, sharing.LinkUnknown, kernel.KindConflict, "far.test", refusalFix},
		{"admin takedown", refused, false, sharing.LinkTakenDown, kernel.KindConflict, "Nobody can open it now, but they can restore it", "keep it listed; if " + remoteLink + " works again, try to remove it again"},
		{"rate limit", rate, false, sharing.LinkUnknown, kernel.KindRateLimited, "too many attempts", "try again in 42 s"},
		{"unreachable", unreachable, false, sharing.LinkUnknown, kernel.KindUnavailable, "connection refused", unreachable.Fix},
		{"bad gateway", kernel.Unavailable("the source answered 502 Bad Gateway"), false, sharing.LinkUnknown, kernel.KindUnavailable, "502 Bad Gateway", "Try again when “Team site” answers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			_, remote, host := f.far(t)
			name := "Team site"
			_, err := f.Sharing.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{Name: &name})
			must(t, err)
			var log bytes.Buffer
			svc := f.reviewDeleteService(remote, links{state: tc.state}, f.Library, slog.New(slog.NewTextHandler(&log, nil)))
			_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			must(t, err)
			if tc.forgotten {
				must(t, svc.RemoveHost(ctx, f.ana, host))
			}
			f.Clock.Advance(time.Minute)
			f.send(t, "@bao")
			remote.removeErr = tc.cause
			n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
			wantKind(t, err, tc.kind, tc.name)
			problem, _ := errors.AsType[*kernel.Error](err)
			if n != 1 || !strings.Contains(problem.Msg, tc.reason) || !strings.Contains(problem.Msg, "Already removed: the copy sent to @bao on this server.") ||
				!strings.Contains(problem.Fix, tc.fix) || strings.Contains(problem.Msg+problem.Fix, "/api/v1/") {
				t.Errorf("removed %d; message %q, fix %q", n, problem.Msg, problem.Fix)
			}
			if tc.cause != nil && (!errors.Is(err, tc.cause) || !strings.Contains(log.String(), "a copy could not be removed")) {
				t.Errorf("cause was not wrapped and logged: %v, %s", err, log.String())
			}
			if tc.cause == rate && problem.RetryAfter != 42*time.Second {
				t.Errorf("retry-after = %v", problem.RetryAfter)
			}
			f.wantDeleted(t, false)
		})
	}
}

func TestDeleteWithCopiesDistinguishesSourceNames(t *testing.T) {
	f := setup(t)
	svc, remote, far := f.far(t)
	name := "Team"
	_, err := svc.SetHost(ctx, f.ana, far, sharing.ShareHostSettings{Name: &name})
	must(t, err)
	_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: far})
	must(t, err)
	f.Clock.Advance(time.Minute)
	_, local, _ := f.link(t)
	_, err = svc.SetHost(ctx, f.ana, local.ID, sharing.ShareHostSettings{Name: &name})
	must(t, err)
	remote.removeErr = kernel.Unavailable("the source answered 502 Bad Gateway")
	_, err = svc.DeleteWithCopies(ctx, f.ana, f.artifact)
	problem, ok := errors.AsType[*kernel.Error](err)
	if !ok || !strings.Contains(problem.Msg, "“Team” (127.0.0.1)") || !strings.Contains(problem.Msg, "the public link on “Team” (cadenza.test)") {
		t.Fatalf("the two sources were not distinguished: %v", err)
	}
}

type concurrentCopies struct {
	sharing.Artifacts
	makeCopy func() error
}

func (a concurrentCopies) DeleteUncopied(context.Context, kernel.OwnerID, string) (bool, error) {
	return false, a.makeCopy()
}

func TestDeleteWithCopiesReportsProgressWhenCopiesKeepAppearing(t *testing.T) {
	f := setup(t)
	_, remote, host := f.far(t)
	var svc *sharing.Service
	makeCopy := func() error {
		_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
		return err
	}
	svc = f.reviewDeleteService(remote, links{}, concurrentCopies{f.Library, makeCopy}, nil)
	must(t, makeCopy())
	n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
	wantKind(t, err, kernel.KindConflict, "copies keep appearing")
	if n != 5 || !strings.Contains(err.Error(), "Already removed: the public link on") {
		t.Fatalf("removed %d: %v", n, err)
	}
	if f.activeCopies(t) != 1 {
		t.Fatal("the latest concurrent copy should still be active")
	}
	f.wantDeleted(t, false)
}

func TestDeleteWithCopiesRecognizesCancellation(t *testing.T) {
	f := setup(t)
	_, remote, host := f.far(t)
	var log bytes.Buffer
	svc := f.reviewDeleteService(remote, links{}, f.Library, slog.New(slog.NewTextHandler(&log, nil)))
	_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	request, cancel := context.WithCancel(ctx)
	defer cancel()
	remote.onRemove = cancel
	remote.removeErr = kernel.Unavailable("can't reach the source: %v", context.Canceled)
	_, err = svc.DeleteWithCopies(request, f.ana, f.artifact)
	if !errors.Is(err, context.Canceled) || log.Len() != 0 {
		t.Fatalf("cancel = %v; log = %s", err, log.String())
	}
}

func TestDeleteWithCopiesBoundsTheSummary(t *testing.T) {
	f := setup(t)
	svc, remote, host := f.far(t)
	_, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
	must(t, err)
	for i := range 17 {
		f.Clock.Advance(time.Minute)
		sent := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1},
			sharingdomain.AudiencePerson, false, f.Clock.Now())
		sent.To = fmt.Sprintf("@person%d", i)
		must(t, f.Store.Sharing().CreateSent(ctx, sent))
	}
	remote.removeErr = kernel.Unavailable("the source answered 502 Bad Gateway")
	n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
	if n != 17 || !strings.Contains(err.Error(), "; and 12 more.") || strings.Contains(err.Error(), "@person0 ") {
		t.Fatalf("removed %d: %v", n, err)
	}
}
