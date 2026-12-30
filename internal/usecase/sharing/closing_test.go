package sharing_test

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type closingSource struct {
	*across
	removed, taken, set int
}

func (r *closingSource) Remove(context.Context, sharing.Conn, string) error { r.removed++; return nil }
func (r *closingSource) TakeOut(context.Context, sharing.Conn, string, string) error {
	r.taken++
	return nil
}
func (r *closingSource) SetPage(_ context.Context, _ sharing.Conn, id string, in sharing.IncomingCopySet) (sharing.IncomingCopyOutput, error) {
	r.set++
	out := sharing.IncomingCopyOutput{ID: id, Link: "https://team.test/p/page"}
	if in.On != nil && !*in.On {
		out.OffAt = 1
	}
	if in.EndsAt != nil {
		out.EndsAt = *in.EndsAt
	}
	return out, nil
}

func TestClosingHasRoomWhenOrdinaryPlacesAndMinuteAreFull(t *testing.T) {
	f, _, w, h := twoServers(t)
	f.canvas(t)
	r := &closingSource{across: w}
	s := testService(f, f.Store.Sharing(), r)
	add := func(audience string) string {
		c := sharingdomain.NewSent(sharingdomain.Original{Owner: f.ana, ArtifactID: f.artifact, Title: "Plan", Version: 1}, audience, false, f.Clock.Now())
		c.HostID, c.RemoteID, c.Link = h.ID, kernel.NewID("c"), "https://team.test/p/page"
		if audience == sharingdomain.AudiencePerson {
			c.To, c.Recipient = "@bao", f.bao
		}
		must(t, f.Store.Sharing().CreateSent(ctx, c))
		return c.ID
	}
	sharing.HoldOrdinaryPlaces(t, s, f.ana)
	page := add(sharingdomain.AudiencePublic)
	link := add(sharingdomain.AudienceLink)
	add(sharingdomain.AudiencePerson)
	t.Run("take out", func(t *testing.T) { must(t, s.TakeOutReader(ctx, f.ana, link, string(f.bao))) })
	t.Run("take back", func(t *testing.T) { must(t, s.TakeBackFrom(ctx, f.ana, string(f.bao))) })
	t.Run("remove", func(t *testing.T) { must(t, s.RemoveCopy(ctx, f.ana, link)) })
	t.Run("earlier end", func(t *testing.T) {
		_, err := s.SetPage(ctx, f.ana, page, sharing.CopySetInput{EndsInDays: new(2)})
		must(t, err)
		_, err = s.SetPage(ctx, f.ana, page, sharing.CopySetInput{EndsAt: new(f.Clock.Now().Add(time.Hour).UnixMilli())})
		must(t, err)
	})
	for _, in := range []sharing.CopySetInput{{}, {On: new(true)}, {EndsInDays: new(0)}, {EndsInDays: new(3), On: new(false)}, {EndsInDays: new(3)}} {
		_, err := s.SetPage(ctx, f.ana, page, in)
		wantKind(t, err, kernel.KindRateLimited, "not just closing")
	}
	t.Run("unpublish", func(t *testing.T) { _, err := s.Unpublish(ctx, f.ana, f.artifact, false); must(t, err) })
	t.Run("delete", func(t *testing.T) { _, err := s.DeleteWithCopies(ctx, f.ana, f.artifact); must(t, err) })
	if r.removed != 3 || r.taken != 1 || r.set != 3 {
		t.Errorf("source got %d removes, %d readers, %d settings; want 3, 1, 3", r.removed, r.taken, r.set)
	}
}

func TestDenyHasRoomToTakeBackAnUnconfirmedCopy(t *testing.T) {
	f, home, w, host := twoServers(t)
	req := lostAllow(t, f, home, w, sharing.AgentShareInput{ToPerson: "@bao", Host: host.ID})
	f.Clock.Advance(time.Minute)
	sharing.HoldOrdinaryPlaces(t, home, f.ana)
	_, err := home.DecidePublish(ctx, f.ana, req, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny})
	must(t, err)
	if n := len(f.shared(t, f.bao)); n != 0 {
		t.Fatalf("bao has %d requests after the no", n)
	}
}

func TestAgentsLeaveTwentyQuestionsForPeople(t *testing.T) {
	a := sentAway(t)
	pages := &countedPages{state: sharing.LinkUp}
	a.through(a.w, pages)
	for range 41 {
		_, err := a.share()
		must(t, err)
	}
	if n := pages.asked.Load(); n != 40 {
		t.Fatalf("agent asked %d times, want 40", n)
	}
	rows, err := a.Store.Sharing().ListActiveSent(ctx, a.ana, a.artifact)
	must(t, err)
	for range 20 {
		_, err = a.home.HostCan(ctx, a.ana, rows[0].HostID)
		must(t, err)
	}
	_, err = a.home.HostCan(ctx, a.ana, rows[0].HostID)
	wantKind(t, err, kernel.KindRateLimited, "shared minute")
}
