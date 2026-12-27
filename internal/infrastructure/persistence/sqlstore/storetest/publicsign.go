package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// signOf is what a library row and the filter Public say of the artifact id
// at a time, which must be the same.
func signOf(t *testing.T, s Store, id, why string, now time.Time) library.RowFacts {
	t.Helper()
	all, err := s.Library().LibraryRowFacts(ctx, owner, []string{id}, now)
	must(t, err)
	if listed := filtered(t, s, "public", now); all[id].Public != listed {
		t.Errorf("%s: the row says public %v, the filter %v", why, all[id].Public, listed)
	}
	return all[id]
}

func filtered(t *testing.T, s Store, also string, now time.Time) bool {
	t.Helper()
	rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Also: []string{also}, Now: kernel.Millis(now)}, Limit: 10})
	must(t, err)
	return len(rows) > 0
}

// An artifact is public, and published by an agent, only while anybody can
// open one of its pages.
func testOnlyAnOpenPageIsPublic(t *testing.T, s Store) {
	th := library.NewThread(library.Actor{Owner: owner}, "Plan", t0)
	must(t, s.Library().CreateThread(ctx, th))
	send := func(audience string, at time.Time, by string) *sharingdomain.Sent {
		c := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: th.ID, Title: "Plan", Version: 1}, audience, false, at)
		c.HostID, c.RemoteID, c.SentBy = "h_1", "c_there", by
		must(t, s.Sharing().CreateSent(ctx, c))
		return c
	}
	set := func(c *sharingdomain.Sent, p sharingdomain.Page) {
		t.Helper()
		c.Page = p
		must(t, s.Sharing().SetSentPage(ctx, c))
	}
	want := func(why string, now time.Time, public bool, until time.Time, by string) {
		t.Helper()
		if f := signOf(t, s, th.ID, why, now); f.Public != public || !f.PublicUntil.Equal(until) || f.PublishedBy != by {
			t.Errorf("%s: public %v until %v by %q, want %v until %v by %q", why, f.Public, f.PublicUntil, f.PublishedBy, public, until, by)
		}
	}
	none, hour, day := time.Time{}, t0.Add(time.Hour), t0.Add(24*time.Hour)
	send(sharingdomain.AudiencePerson, t0, "Codex")
	send(sharingdomain.AudienceLink, t0, "Codex")
	want("only copies", t0, false, none, "")
	one := send(sharingdomain.AudiencePublic, t0, "Codex")
	two := send(sharingdomain.AudiencePublic, t0.Add(time.Minute), "Hermes")
	want("two pages", t0, true, none, "Hermes")
	set(two, sharingdomain.Page{OffAt: t0})
	want("the later one off", t0, true, none, "Codex")
	set(one, sharingdomain.Page{EndsAt: hour})
	want("the other has an end", t0, true, hour, "Codex")
	want("it has ended", hour, false, none, "")
	set(two, sharingdomain.Page{EndsAt: day})
	want("two ends", t0, true, day, "Hermes")
	set(two, sharingdomain.Page{})
	want("one has no end", t0, true, none, "Hermes")
	must(t, s.Sharing().SetSentTakenDown(ctx, owner, two.ID, true))
	want("taken down", hour, false, none, "")
	must(t, s.Sharing().SetSentTakenDown(ctx, owner, two.ID, false))
	set(one, sharingdomain.Page{OffAt: t0})
	set(two, sharingdomain.Page{OffAt: t0, EndsAt: day})
	want("both off", t0, false, none, "")
}

// The filter for what agents can read leaves out what is unpublished, and has
// it again once it is published.
func testUnpublishedIsNotReadable(t *testing.T, s Store) {
	th := library.NewThread(library.Actor{Owner: owner}, "Plan", t0)
	must(t, s.Library().CreateThread(ctx, th))
	all, err := permissiondomain.NewRule(permissiondomain.RuleAllAgents, "")
	must(t, err)
	must(t, s.Permission().SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: th.ID, Rule: all, UpdatedAt: t0}))
	for _, off := range []bool{false, true, false} {
		th.Unpublished = off
		must(t, s.Library().UpdateThread(ctx, th))
		if got := filtered(t, s, "readable", t0); got == off {
			t.Errorf("unpublished %v, listed as readable %v", off, got)
		}
	}
}
