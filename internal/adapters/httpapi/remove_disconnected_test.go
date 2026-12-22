package httpapi_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// toServer sends every request to one test server, whatever host the link names.
type toServer struct{ base *url.URL }

func (s toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = s.base.Scheme, s.base.Host
	return http.DefaultTransport.RoundTrip(r)
}

// homeSharing is Home's sharing over the same storage, reading links on Mutex.
func (w *world) homeSharing(t *testing.T) *sharing.Service {
	t.Helper()
	base, err := url.Parse(w.host.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	hc := hostclient.New(&http.Client{Transport: toServer{base}}, "test")
	e := w.home.Env
	return sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files, Remote: hc, LinkChecker: hc,
		Renderer: testkit.Markdown{}, Accounts: e.Accounts, Clock: e.Clock, Publisher: e.Bus, BaseURL: e.BaseURL, AllowLoopback: true})
}

// Remove link on a page held by another server that no longer listens to
// this one: the link stays listed while the page is online, and leaves once
// its owner removed the page there.
func TestRemoveLinkOnASourceThatDisconnected(t *testing.T) {
	for name, disconnect := range map[string]func(t *testing.T, w *world){
		"disconnected there": func(t *testing.T, w *world) {
			var keys spec.HostKeyList
			w.host.mustCall(t, "GET", "/api/v1/host-keys", w.ana, nil, &keys)
			w.host.mustCall(t, "DELETE", "/api/v1/host-keys/"+keys.Keys[0].ID, w.ana, nil, nil)
		},
		"removed here": func(t *testing.T, w *world) {
			w.home.mustCall(t, "DELETE", "/api/v1/share-hosts/"+w.hostID, w.owner, nil, nil)
		},
		"connected again with another key": func(t *testing.T, w *world) {
			var key spec.HostKeyOutput
			w.host.mustCall(t, "POST", "/api/v1/host-keys", w.ana, spec.HostKeyInput{Label: "Home again"}, &key)
			w.home.mustCall(t, "POST", "/api/v1/share-hosts/"+w.hostID, w.owner, spec.ShareHostSettings{Key: &key.Key}, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			pub := w.publishChecked(t)
			disconnect(t, w)
			home := w.homeSharing(t)
			err := home.RemoveCopy(context.Background(), w.ownerID, pub.ID)
			if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "may still be public") || !strings.Contains(err.Error(), pub.Link) {
				t.Errorf("removing a page that stays online: %v", err)
			}
			if code, _ := w.page(t, pub.Link, ""); code != http.StatusOK {
				t.Fatalf("the page answers %d", code)
			}
			w.wantCopyState(t, spec.CopyPublic)

			slug := pub.Link[strings.LastIndex(pub.Link, "/")+1:]
			if err := w.host.Sharing.RemovePublic(context.Background(), w.anaID, slug); err != nil {
				t.Fatal(err)
			}
			if err := home.RemoveCopy(context.Background(), w.ownerID, pub.ID); err != nil {
				t.Fatalf("removing the link once its page is gone: %v", err)
			}
			w.wantCopyState(t, spec.CopyRemoved)
		})
	}
}

// wantCopyState checks how the artifact's one copy is listed on Home.
func (w *world) wantCopyState(t *testing.T, state string) {
	t.Helper()
	var list spec.SentCopyList
	w.home.mustCall(t, "GET", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, nil, &list)
	if len(list.Copies) != 1 || list.Copies[0].State != state {
		t.Errorf("copies %+v, want one %s", list.Copies, state)
	}
}
