package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The suspension has committed but the service has not refreshed its cache yet.
func TestInvitationsStopWhenSuspensionCommits(t *testing.T) {
	p, home, _, _ := twoServers(t)
	h, err := p.Sharing.PublishHere(ctx, p.chi)
	must(t, err)
	d, err := p.Library.SaveDraft(ctx, p.chi, library.DraftInput{Title: "Trip", Body: "one"})
	must(t, err)
	note, err := p.Library.PublishDraft(ctx, p.chi, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	page, err := p.Sharing.Publish(ctx, p.chi, note.ArtifactID, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	key, err := p.Sharing.AddHostKey(ctx, p.ana, "Second")
	must(t, err)
	remote, err := home.AddHost(ctx, p.chi, sharing.ShareHostInput{Name: "Team", URL: p.BaseURL, Key: key.Key})
	must(t, err)
	_, err = home.SetHost(ctx, p.chi, remote.ID, sharing.ShareHostSettings{Publishes: new(true)})
	must(t, err)
	hosted, err := home.Publish(ctx, p.chi, note.ArtifactID, sharing.PublishInput{HostID: remote.ID})
	must(t, err)
	now := p.Clock.Now()
	ok, err := p.Store.Account().SetSuspended(ctx, p.chi, &now)
	must(t, err)
	if !ok {
		t.Fatal("owner not suspended")
	}
	_, err = home.TellPage(ctx, p.chi, hosted.ID, sharing.PageTellInput{To: "@bao"})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("tell through a host: %v, want forbidden", err)
	}
	// The same host key can also be used from this server itself.
	_, err = p.Sharing.TellPage(ctx, p.chi, hosted.ID, sharing.PageTellInput{To: "@bao"})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("tell through another local key: %v, want forbidden", err)
	}
	for _, to := range []string{"@bao", "new@example.com"} {
		_, err = p.Sharing.Give(ctx, library.Caller{Account: p.chi}, note.ArtifactID, sharing.GiveInput{To: to, Role: librarydomain.RoleView})
		if !kernel.Is(err, kernel.KindForbidden) {
			t.Errorf("give to %s: %v, want forbidden", to, err)
		}
		_, err = p.Sharing.TellPage(ctx, p.chi, page.ID, sharing.PageTellInput{To: to})
		if !kernel.Is(err, kernel.KindForbidden) {
			t.Errorf("tell %s: %v, want forbidden", to, err)
		}
	}
}
