package httpapi_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// lostSend is a world whose first send to bao through the other server, under
// sendID, arrived there but lost its answer. send sends again under an id.
func lostSend(t *testing.T, sendID string) (w *world, home *sharing.Service, send func(sendID string) (sharing.SentCopy, error)) {
	t.Helper()
	w = newWorld(t)
	base, err := url.Parse(w.host.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	e := w.home.Env
	home = sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files,
		Remote:   hostclient.New(&http.Client{Transport: &losing{toServer: toServer{base}, lose: true}}, "test"),
		Renderer: testkit.Markdown{}, Accounts: e.Accounts, Clock: e.Clock, Publisher: e.Bus, BaseURL: e.BaseURL, AllowLoopback: true})
	send = func(sendID string) (sharing.SentCopy, error) {
		return home.Send(context.Background(), w.ownerID, w.thread, sharing.SendInput{To: "@bao", HostID: w.hostID, SendID: sendID})
	}
	if _, err := send(sendID); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a send whose answer was lost: %v", err)
	}
	w.wantCopyState(t, spec.CopyUnconfirmed)
	return w, home, send
}

// The other server's answer was lost: the same send id asks it again and
// finishes the copy, instead of returning one that was never confirmed.
func TestTheSameSendIDFinishesACopyThatWasNotConfirmed(t *testing.T) {
	w, _, send := lostSend(t, "s_0123456789")
	if _, err := send("s_0123456789"); err != nil {
		t.Fatal(err)
	}
	w.wantCopyState(t, spec.CopySent)
	if n := len(w.shared(t, w.bao)); n != 1 {
		t.Fatalf("bao has %d requests, want one", n)
	}
}

// A send that finishes the copy an earlier one left unconfirmed stands for that
// copy too: asked again it returns it, and doesn't send one that was taken back.
func TestASendThatFinishedAnEarlierOneIsAnsweredAgain(t *testing.T) {
	for _, first := range []string{"", "s_0123456789"} {
		w, home, send := lostSend(t, first)
		sent, err := send("s_9876543210")
		if err != nil {
			t.Fatal(err)
		}
		if again, err := send("s_9876543210"); err != nil || again.ID != sent.ID {
			t.Errorf("asked again: %q %v, want the copy %q", again.ID, err, sent.ID)
		}
		if err := home.RemoveCopy(context.Background(), w.ownerID, sent.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := send("s_9876543210"); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("asked again after it was taken back: %v, want not found", err)
		}
		if n := len(w.shared(t, w.bao)); n != 0 {
			t.Errorf("bao has %d requests after it was taken back, want none", n)
		}
	}
}
