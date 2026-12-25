package storetest

import (
	"database/sql"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// testAgentLinks: the public links agents made are listed and counted per
// computer, and an agent turns Keep up to date on only while the owner made
// no choice for the link.
func testAgentLinks(t *testing.T, s Store) {
	st := sharingOf(t, s)
	link := func(id, by, machine, audience string, made time.Time) {
		t.Helper()
		x := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: "t_1", Title: "T", Version: 1}, audience, false, made)
		x.ID, x.SentBy, x.MachineID = id, by, machine
		must(t, st.CreateSent(ctx, x))
	}
	link("sc_old", "Codex", "m_1", sharingdomain.AudiencePublic, t0)
	link("sc_new", "Codex", "m_1", sharingdomain.AudiencePublic, t0.Add(time.Minute))
	link("sc_gone", "Codex", "m_1", sharingdomain.AudiencePublic, t0.Add(time.Minute))
	link("sc_else", "Codex", "m_2", sharingdomain.AudiencePublic, t0.Add(-time.Minute))
	link("sc_mine", "", "", sharingdomain.AudiencePublic, t0)
	link("sc_sent", "Codex", "m_1", sharingdomain.AudiencePerson, t0)
	must(t, st.RemoveSent(ctx, owner, "sc_gone", t0.Add(time.Hour)))
	wantLinks(t, st, "sc_new", "sc_old", "sc_else")
	for since, want := range map[time.Time]int{t0: 3, t0.Add(time.Second): 2} {
		if n, err := st.CountAgentLinksSince(ctx, owner, "m_1", since); err != nil || n != want {
			t.Fatalf("links since %v: %d %v, want %d", since, n, err, want)
		}
	}
	must(t, st.SetSentSync(ctx, owner, "sc_new", sharingdomain.SyncManual, t0))
	for id, want := range map[string]bool{"sc_old": true, "sc_new": false, "sc_gone": false, "sc_mine": false} {
		if ok, err := st.SyncAgentLink(ctx, owner, id, t0); err != nil || ok != want {
			t.Fatalf("an agent keeps %s up to date: %v %v, want %v", id, ok, err, want)
		}
	}
	got, err := st.GetSent(ctx, owner, "sc_old")
	must(t, err)
	if got.Sync != sharingdomain.SyncAuto || got.SyncSet || got.MachineID != "m_1" {
		t.Fatalf("after an agent's choice: %+v", got)
	}
	if got, err = st.GetSent(ctx, owner, "sc_new"); err != nil || !got.SyncSet {
		t.Fatalf("after the owner's choice: %+v %v", got, err)
	}
}

func wantLinks(t *testing.T, st sharing.Store, ids ...string) {
	t.Helper()
	links, err := st.ListAgentLinks(ctx, owner)
	must(t, err)
	if len(links) != len(ids) {
		t.Fatalf("links %+v, want %v", links, ids)
	}
	for i := range links {
		if links[i].ID != ids[i] {
			t.Fatalf("link %d is %s, want %v", i, links[i].ID, ids)
		}
	}
}

// beforeAgentLinks is the last schema version where agents published only their own work.
const beforeAgentLinks = 39

// noticesWait gives two accounts a source agents could publish to before the
// upgrade, which leaves each a notice.
func noticesWait(t *testing.T, d *sql.DB, engine string) {
	t.Helper()
	must(t, sqlstore.MigrateTo(ctx, d, engine, beforeAgentLinks))
	if _, err := d.ExecContext(ctx, `INSERT INTO share_hosts (id, owner_id, name, url, host_key, agents_may_publish, publishes, created_at)
		VALUES ('h_1', 'o_1', 'one', 'https://a.test', 'hk', 1, 1, 1), ('h_2', 'o_1', 'two', 'https://b.test', 'hk', 1, 1, 2),
		('h_3', 'o_2', 'theirs', 'https://a.test', 'hk', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
}

// noticeSeen: the notice waits after the upgrade, and seeing it ends it for
// all of that account's sources and for nobody else.
func noticeSeen(t *testing.T, s Store) {
	t.Helper()
	st := sharingOf(t, s)
	want := func(o kernel.OwnerID, waits bool) {
		t.Helper()
		hosts, err := st.ListShareHosts(ctx, o)
		must(t, err)
		if len(hosts) == 0 {
			t.Fatalf("%s has no sources", o)
		}
		for _, h := range hosts {
			if h.PublishNotice != waits {
				t.Errorf("%s of %s: notice waits %v, want %v", h.ID, o, h.PublishNotice, waits)
			}
		}
	}
	want(owner, true)
	want("o_2", true)
	must(t, st.ClearPublishNotice(ctx, owner))
	want(owner, false)
	want("o_2", true)
}
