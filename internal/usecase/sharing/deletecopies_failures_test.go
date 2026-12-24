package sharing_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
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

type removalResponse func(*http.Request) (*http.Response, error)

func (respond removalResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	return respond(req)
}

func hostRemovalFailure(status int, body string) error {
	client := hostclient.New(&http.Client{Transport: removalResponse(func(*http.Request) (*http.Response, error) {
		if status == 0 {
			return nil, context.DeadlineExceeded
		}
		return &http.Response{StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}, "test")
	return client.Remove(ctx, sharing.Conn{URL: "https://far.test"}, "c_x")
}

func TestDeleteWithCopiesPreservesFailure(t *testing.T) {
	const refused = `{"error":{"kind":"unauthorized","message":"host key not accepted"}}`
	const missing = `{"error":{"kind":"not_found","message":"copy c_x not found"}}`
	const rate = `{"error":{"kind":"rate_limited","message":"too many attempts","fix":"try again in 42 s","retry_after":42}}`
	const internal = `{"error":{"kind":"internal","message":"something went wrong on the server"}}`
	const refusalFix = "open " + remoteLink + " signed in to the account that holds it, press Remove this page, then remove the link here again"
	const publicWarning = "the link was not removed: this server can't take the page down on Team site any more, so it may still be public."
	const retry = "Try again when “Team site” works again"
	const progress = " The artifact was not deleted. Already removed: the copy sent to @bao on this server."
	for _, tc := range []struct {
		name        string
		status      int
		body        string
		forgotten   bool
		state       sharing.LinkState
		kind        kernel.Kind
		reason, fix string
	}{
		{"key refused", 401, refused, false, sharing.LinkUnknown, kernel.KindConflict, publicWarning, refusalFix},
		{"copy unknown to source", 404, missing, false, sharing.LinkUnknown, kernel.KindConflict, publicWarning, refusalFix},
		{"forgotten source", 0, "", true, sharing.LinkUnknown, kernel.KindConflict, "the link was not removed: this server can't take the page down on far.test any more, so it may still be public.", refusalFix},
		{"admin takedown", 401, refused, false, sharing.LinkTakenDown, kernel.KindConflict, "the copy was not removed: an admin of Team site took it down after a report. Nobody can open it now, but they can restore it.", "keep it listed; if " + remoteLink + " works again, try to remove it again"},
		{"rate limit", 429, rate, false, sharing.LinkUnknown, kernel.KindRateLimited, "“Team site” says: too many attempts.", "try again in 42 s"},
		{"unreachable", 0, "", false, sharing.LinkUnknown, kernel.KindUnavailable, "Can't reach “Team site”.", "check the source is up and its address in Settings → Sharing"},
		{"bad gateway", 502, "Bad Gateway", false, sharing.LinkUnknown, kernel.KindUnavailable, "“Team site” answered 502 Bad Gateway.", retry},
		{"proxy not found", 404, "Not Found", false, sharing.LinkUnknown, kernel.KindUnavailable, "“Team site” answered 404 Not Found.", retry},
		{"source internal error", 500, internal, false, sharing.LinkUnknown, kernel.KindUnavailable, "“Team site” says: something went wrong on the server.", retry},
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
			if !tc.forgotten {
				remote.removeErr = hostRemovalFailure(tc.status, tc.body)
			}
			n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
			wantKind(t, err, tc.kind, tc.name)
			problem, _ := errors.AsType[*kernel.Error](err)
			if n != 1 || problem.Msg != tc.reason+progress || problem.Fix != tc.fix {
				t.Errorf("removed %d; message %q, fix %q", n, problem.Msg, problem.Fix)
			}
			if (remote.removeErr != nil && !errors.Is(err, remote.removeErr)) || !strings.Contains(log.String(), "a copy could not be removed") {
				t.Errorf("cause was not wrapped and logged: %v, %s", err, log.String())
			}
			if strings.Contains(log.String(), remoteLink) {
				t.Errorf("unexpected copy link in log: %s", log.String())
			}
			if tc.status == 429 && problem.RetryAfter != 42*time.Second {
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
	second, err := svc.AddHost(ctx, f.ana, sharing.ShareHostInput{Name: name, URL: "http://127.0.0.1:2", Key: sharingdomain.PrefixHostKey + "k"})
	must(t, err)
	_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: second.ID})
	must(t, err)
	remote.onRemove = func() {
		remote.onRemove = func() { remote.removeErr = kernel.Unavailable("the source answered 502 Bad Gateway") }
	}
	_, err = svc.DeleteWithCopies(ctx, f.ana, f.artifact)
	problem, ok := errors.AsType[*kernel.Error](err)
	if !ok || !strings.Contains(problem.Msg, "“Team” (127.0.0.1:1) answered") || !strings.Contains(problem.Msg, "the public link on “Team” (127.0.0.1:2)") {
		t.Fatalf("the two sources were not distinguished: %v", err)
	}
}

type failedSourceNames struct{ sharing.Store }

func (failedSourceNames) ListShareHosts(context.Context, kernel.OwnerID) ([]sharingdomain.Host, error) {
	return nil, errors.New("reading source names failed")
}

func TestDeleteWithCopiesHidesTimeoutDetails(t *testing.T) {
	for _, lookupFailed := range []bool{false, true} {
		t.Run(fmt.Sprintf("lookup failed=%v", lookupFailed), func(t *testing.T) {
			f := setup(t)
			_, remote, host := f.far(t)
			name := "Team site"
			_, err := f.Sharing.SetHost(ctx, f.ana, host, sharing.ShareHostSettings{Name: &name})
			must(t, err)
			store := f.Store.Sharing()
			label := "“Team site”"
			if lookupFailed {
				store, label = failedSourceNames{store}, "far.test"
			}
			var log bytes.Buffer
			svc := sharing.NewService(sharing.Deps{Store: store, Artifacts: f.Library, Files: f.Files, Remote: remote,
				Renderer: testkit.Markdown{}, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus, BaseURL: f.BaseURL, AllowLoopback: true,
				Log: slog.New(slog.NewTextHandler(&log, nil))})
			_, err = svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			must(t, err)
			f.Clock.Advance(time.Minute)
			_, local, _ := f.link(t)
			detail := "context deadline exceeded (Client.Timeout exceeded while awaiting headers)"
			const fix = "check the source is up and its address in Settings → Sharing"
			remote.removeErr = kernel.Unavailable(`can't reach the source: Delete "https://far.test/api/v1/incoming/copies/c_x": %s`, detail).WithFix(fix)
			n, err := svc.DeleteWithCopies(ctx, f.ana, f.artifact)
			problem, ok := errors.AsType[*kernel.Error](err)
			// The local link also has a usable hostname when the name lookup fails.
			where := "“" + local.Name + "”"
			if lookupFailed {
				where = "cadenza.test"
			}
			want := "Can't reach " + label + ". The artifact was not deleted. Already removed: the public link on " + where + "."
			if n != 1 || !ok || problem.Msg != want || problem.Fix != fix || !strings.Contains(log.String(), detail) {
				t.Fatalf("removed %d; safe message and logged cause wanted, got %v; log = %s", n, err, log.String())
			}
		})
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

func TestRemovalRecordsRemoteSuccessAfterRequestCancellation(t *testing.T) {
	for _, bulk := range []bool{false, true} {
		t.Run(fmt.Sprintf("delete with copies=%v", bulk), func(t *testing.T) {
			f := setup(t)
			svc, remote, host := f.far(t)
			published, err := svc.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host})
			must(t, err)
			sub := f.Bus.Subscribe(2)
			defer sub.Close()
			request, cancel := context.WithCancel(ctx)
			defer cancel()
			remote.onRemove = cancel
			if bulk {
				_, err = svc.DeleteWithCopies(request, f.ana, f.artifact)
				if !errors.Is(err, context.Canceled) {
					t.Errorf("delete should stop on cancellation: %v", err)
				}
			} else if err := svc.RemoveCopy(request, f.ana, published.ID); err != nil {
				t.Errorf("recording a successful removal: %v", err)
			}
			f.wantDeleted(t, false)
			f.wantRemoved(t, published.ID)
			select {
			case event := <-sub.C:
				if event.Kind != sharingdomain.EventCopyChanged || event.ThreadID != f.artifact || event.RefID != published.ID {
					t.Fatalf("wrong removal event: %+v", event)
				}
			default:
				t.Fatal("no copy removal event was published")
			}
		})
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
