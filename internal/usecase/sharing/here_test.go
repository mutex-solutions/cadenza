package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestLocalRefusesExistingSelfHost(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	_, agent := e.Session(t, e.Machine(t, "vm"), "s1")
	f := fixture{Env: e, ana: owner, agent: agent, file: e.UploadAs(t, agent, "a.png", "image/png", []byte("pixels"))}
	id := f.publish(t, "")
	h, err := e.Sharing.PublishHere(ctx, owner)
	must(t, err)
	in := sharing.PublishInput{HostID: h.ID}
	c, err := e.Sharing.Publish(ctx, owner, id, in)
	must(t, err)
	_, slug, _ := strings.Cut(c.Link, "/p/")
	_, err = e.Accounts.SetMode(ctx, owner, account.ModeLocal)
	must(t, err)
	if _, err = e.Sharing.PublicCopy(ctx, slug); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("old link: %v", err)
	}
	if _, err = e.Sharing.Publish(ctx, owner, f.publish(t, ""), in); err == nil {
		t.Error("published locally")
	}
	f.publish(t, id)
	if _, err = e.Sharing.UpdateCopy(ctx, owner, c.ID); err == nil {
		t.Error("updated locally")
	}
	must(t, e.Sharing.RemoveCopy(ctx, owner, c.ID))
}

func TestReportTargetsFollowLiveLinks(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	public := strings.TrimPrefix(sent.Link, f.BaseURL)
	person := strings.TrimPrefix(f.send(t, "@bao").Link, f.BaseURL)
	for path, title := range map[string]string{public: "Plan", person: ""} { // every admin reads these reports, so never a person's title
		for _, at := range []string{path, path + "/files/" + f.file.SHA256} {
			shown, err := f.Sharing.CheckReportTarget(ctx, at)
			must(t, err)
			if shown.Title != title || (shown.Summary != "") != (title != "") || shown.Version != 1 || !shown.At.Equal(f.Clock.Now()) {
				t.Errorf("a report about %s keeps %+v", at, shown)
			}
		}
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	for _, path := range []string{public, person + "/files/missing", "/p/" + strings.TrimPrefix(person, "/s/"), person + "/other/" + f.file.SHA256} {
		if _, err := f.Sharing.CheckReportTarget(ctx, path); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("report target %q: %v", path, err)
		}
	}
}

// A Public server's own person publishes a public link on it, updates the
// copy and removes it, with no network between: the server is its own host.
func TestPublishHereMakesAPublicLinkOnThisServer(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	if !h.Here {
		t.Fatal("PublishHere did not identify this source")
	}
	list, err := f.Sharing.Hosts(ctx, f.ana)
	must(t, err)
	for _, host := range list.Hosts {
		if host.Here != (host.ID == h.ID) {
			t.Fatalf("wrong source for host %q: here = %t", host.Name, host.Here)
		}
	}
	if h.Name != "cadenza.test" {
		t.Fatalf("host %q, want it named after this server's address", h.Name)
	}
	c, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	if !strings.HasPrefix(c.Link, f.BaseURL+"/p/") {
		t.Fatalf("link %q, want one on this server", c.Link)
	}
	f.publish(t, f.artifact)
	if _, err := f.Sharing.UpdateCopy(ctx, f.ana, c.ID); err != nil {
		t.Fatalf("update: %v", err)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID))
}

// The word on screen is "public page" (internal/kernel/words.md), so the
// Local-mode fix tells a person to make public pages, not public links.
func TestPublishHereSaysPublicPages(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, err := e.Sharing.PublishHere(ctx, owner)
	if err == nil {
		t.Fatal("PublishHere on a Local server should refuse")
	}
	if !strings.Contains(err.Error(), "make public pages") {
		t.Fatalf("the fix should say public pages: %v", err)
	}
	if strings.Contains(err.Error(), "public link") {
		t.Fatalf("the fix uses the old word public link: %v", err)
	}
}

// A server that publishes on itself is not listed among the servers that
// publish to it: its own key is not another server's.
func TestPublishHereIsNotAServerThatPublishesHere(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	other, err := f.Sharing.AddHostKey(ctx, f.ana, "Laptop")
	must(t, err)
	list, err := f.Sharing.HostKeys(ctx, f.ana)
	must(t, err)
	if len(list.Keys) != 1 || list.Keys[0].ID != other.ID {
		t.Fatalf("keys %+v, want only the other server's", list.Keys)
	}
}
