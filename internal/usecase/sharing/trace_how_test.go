package sharing_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// hows are the newest n lines of the artifact's trace, oldest first: what was
// done, how, and to whom.
func (p published) hows(t *testing.T, n int) []string {
	t.Helper()
	out, err := p.svc.Trace(ctx, library.Caller{Account: p.ana}, p.artifact, 0, n)
	must(t, err)
	var did []string
	for _, l := range out.Lines {
		line := strings.TrimSpace(l.Action + " " + l.Change)
		if l.About != nil {
			line += " @" + l.About.Handle + l.About.Name
		}
		did = append(did, line)
	}
	slices.Reverse(did)
	return did
}

// The trace says what became of a page, and nothing when it stayed as it was.
func TestTheTraceSaysHowAPageChanged(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{Name: "V"})
		soon := kernel.Millis(p.Clock.Now().Add(24 * time.Hour))
		later := soon + 60_000
		for _, in := range []sharing.CopySetInput{{On: new(false)}, {On: new(false)}, {On: new(true)}, {Name: new("Team")}, {}, {EndsAt: &soon},
			{EndsAt: &soon}, {Name: new("Class"), EndsAt: &later}, {Name: new("Press"), On: new(false)}} {
			p.Clock.Advance(1000)
			p.set(t, c.ID, in)
		}
		for range 2 { // asked again after a lost answer, it is reset once
			_, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
			must(t, err)
		}
		want := []string{"page_made", "page_changed off", "page_changed on", "page_changed renamed", "page_changed ends", "page_changed",
			"page_changed off", "page_changed reset"}
		if did := p.hows(t, len(want)); !slices.Equal(did, want) {
			t.Errorf("the trace: %q, want %q", did, want)
		}
	})
}

func TestTheTraceSaysHowALinkChanged(t *testing.T) {
	p := hereOnly(t)
	l := p.opening(t, sharing.ShareLinkInput{})
	soon := kernel.Millis(p.Clock.Now().Add(time.Hour))
	for _, in := range []sharing.ShareLinkSet{{On: new(false)}, {On: new(false)}, {On: new(true)}, {Name: new("Team")}, {EndsAt: &soon}, {EndsAt: &soon}} {
		_, err := p.svc.SetShareLink(ctx, p.ana, l.ID, in)
		must(t, err)
	}
	for range 2 {
		_, err := p.svc.RenewShareLink(ctx, p.ana, l.ID, l.Address)
		must(t, err)
	}
	want := []string{"link_made", "link_changed off", "link_changed on", "link_changed renamed", "link_changed ends", "link_changed reset"}
	if did := p.hows(t, len(want)); !slices.Equal(did, want) {
		t.Errorf("the trace: %q, want %q", did, want)
	}
}

// Whom the owner told is in the trace as they named them: a handle without the
// name behind it, and an address as "email", with an account or without one. A
// page on another server has nobody of this one.
func TestTheTraceSaysWhoWasToldAboutAPage(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		if p.people(t, p.bao).Name == "" {
			t.Fatal("Bao needs a name for this test")
		}
		c := p.make(t, sharing.PublishInput{})
		for _, to := range []string{"@bao", "bao@example.com", "new@acme.dev"} {
			p.tell(t, c.ID, to)
		}
		want := []string{"page_told @bao", "page_told email", "page_told email"}
		if p.w != nil {
			want[0] = "page_told"
		}
		if did := p.hows(t, 3); !slices.Equal(did, want) {
			t.Errorf("the trace: %q, want %q", did, want)
		}
		out, err := p.svc.Trace(ctx, library.Caller{Account: p.ana}, p.artifact, 0, 3)
		must(t, err)
		for _, l := range out.Lines {
			if page := l.SubjectID + l.LinkID; !strings.Contains(page, c.ID) || l.Change == librarydomain.HowEmail && l.SubjectID != c.ID {
				t.Errorf("about which page? %+v", l)
			}
		}
		// Nobody is told when the host refuses, and no line says so.
		if _, err := p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: "@nobodyhere"}); err == nil {
			t.Fatal("told nobody")
		}
		if did := p.hows(t, 3); !slices.Equal(did, want) {
			t.Errorf("after a refusal: %q", did)
		}
	})
}

// An agent reads what was done, and not whom the owner told: they are not in the artifact.
func TestAnAgentIsNotToldWhoWasTold(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.set(t, c.ID, sharing.CopySetInput{On: new(false)})
	p.set(t, c.ID, sharing.CopySetInput{On: new(true)})
	p.tell(t, c.ID, "@bao")
	out, err := p.Sharing.AgentTrace(ctx, p.agent, p.artifact, 0, 3)
	must(t, err)
	var did []string
	for _, l := range out.Lines {
		did = append(did, strings.TrimSpace(l.Action+" "+l.Change))
		if l.About != nil || l.SubjectID+l.LinkID != "" {
			t.Errorf("the agent learns of whom or which: %+v", l)
		}
	}
	if want := []string{"page_told", "page_changed on", "page_changed off"}; !slices.Equal(did, want) {
		t.Errorf("the agent's trace: %q, want %q", did, want)
	}
}
