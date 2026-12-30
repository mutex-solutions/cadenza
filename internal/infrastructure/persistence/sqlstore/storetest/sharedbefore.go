package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// v038Schema is the last schema version before public pages had settings.
const v038Schema = 68

// sharingTables hold everything people shared.
var sharingTables = []string{"share_hosts", "host_keys", "sent_copies", "copies", "copy_heads", "copy_recipients", "share_profiles",
	"share_contacts", "share_blocks", "share_invites", "invite_stops", "publish_requests", "threads", "posts"}

// sharedNow is when the upgraded server is used.
var sharedNow = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

// sharedBefore is one of each thing people shared on the last version: ana
// sends, thu receives, bob gets nothing.
func sharedBefore() []string {
	q := []string{
		`INSERT INTO accounts (id, email, name, role, created_at) VALUES ('ana', 'ana@example.com', '', 'member', 1), ('thu', 'thu@example.com', '', 'member', 1),
			('bob', 'bob@example.com', '', 'member', 1)`,
		`INSERT INTO machines (id, owner_id, name, key_hash, created_at, last_seen_at) VALUES ('m_1', 'ana', 'laptop', 'mk', 1, 1)`,
		// The artifact all of it is about, and one Ana made by Save a copy (17).
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, author, kind) VALUES
			('t_1', 'ana', 's_1', 'm_1', 'Plan', 'active', 2, 1, 1, 'agent', 'post'), ('t_saved', 'ana', '', '', 'Saved', 'active', 2, 1, 1, 'owner', 'upload')`,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at) VALUES
			('p_1', 'ana', 't_1', 1, 'Plan', 'text', '', 's_1', 'r1', 1), ('p_saved', 'ana', 't_saved', 1, 'Saved', 'from another server', '', '', 'r2', 1)`,
		`INSERT INTO share_hosts (id, owner_id, name, url, host_key, agents_may_publish, publishes, created_at) VALUES
			('h_here', 'ana', 'Here', 'https://here.test', 'k1', 1, 1, 1), ('h_team', 'ana', 'Team', 'https://team.test', 'k2', 0, 1, 1)`,
		`INSERT INTO host_keys (id, owner_id, label, key_hash, created_at, last_used_at) VALUES ('k_here', 'ana', 'here', 'hash', 1, 0)`,
		`INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send) VALUES
			('ana', 'ana', 'Ana', 'ana@example.com', 'anyone'), ('thu', 'thu', 'Thu', 'thu@example.com', 'anyone'), ('bob', 'bob', 'Bob', '', 'contacts')`,
		`INSERT INTO share_contacts (owner_id, person_id, created_at) VALUES ('thu', 'ana', 5)`,
		`INSERT INTO share_blocks (owner_id, person_id, created_at) VALUES ('bob', 'ana', 5)`,
		`INSERT INTO invite_stops (email, created_at) VALUES ('stopped@example.com', 5)`,
		`INSERT INTO publish_requests (id, owner_id, session_id, machine_id, agent, artifact_id, dest, host_id, to_person, sync, status, created_at, decided_at, reason, version)
			VALUES ('pr_1', 'ana', 's_1', 'm_1', 'codex', 't_1', 'public', 'h_team', '', 1, 'open', 5, 0, 'the client asks', 2)`,
	}
	copyRow := func(id, audience, key, artifact, removed string) {
		q = append(q, fmt.Sprintf(`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at, removed_at)
			VALUES ('%s', 'ana', 'slug-%s', '%s', '{"title":"Title %s","kind":"post","version":3,"post":{}}',
			'{"source":"https://here.test","artifact_id":"%s","version":3,"at":1}', '', '%s', 10, 20, %s)`, id, id, audience, id, artifact, key, removed))
	}
	sentRow := func(id, audience, host, copyID, to, recipient, sync, by, removed string, down int) {
		remote, here := "", copyID
		if host != "" {
			remote, here = copyID, ""
		}
		link := ""
		if copyID != "" {
			link = "https://" + map[string]string{"h_team": "team", "h_here": "here", "": "here"}[host] + ".test/" + audience[:1] + "/slug-" + copyID
		}
		q = append(q, fmt.Sprintf(`INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link, to_person, recipient_id,
			version, sync, sync_set, sent_by, machine_id, taken_down, created_at, updated_at, removed_at)
			VALUES ('%s', 'ana', 't_1', 'Plan', '%s', '%s', '%s', '%s', '%s', '%s', '%s', 3, '%s', 0, '%s', '', %d, 10, 20, %s)`,
			id, audience, host, remote, here, link, to, recipient, sync, by, down, removed))
	}
	// Two public links of one artifact here (1), one kept up to date by an
	// agent (3, 13), one on a host (2), one removed and one taken down (14, 15).
	copyRow("c_page", "public", "k_here", "t_1", "NULL")
	copyRow("c_auto", "public", "k_here", "t_1", "NULL")
	copyRow("c_gone", "public", "k_here", "t_1", "15")
	sentRow("sc_page", "public", "h_here", "c_page", "", "", "off", "", "NULL", 0)
	sentRow("sc_auto", "public", "h_here", "c_auto", "", "", "auto", "Codex", "NULL", 0)
	sentRow("sc_gone", "public", "h_here", "c_gone", "", "", "off", "", "15", 0)
	sentRow("sc_team", "public", "h_team", "c_team", "", "", "off", "", "NULL", 0)
	sentRow("sc_down", "public", "h_team", "c_down", "", "", "off", "", "NULL", 1)
	// Copies to thu in every state (5 to 7), through a host, and one the host never answered, which it has (8, 9).
	for i, state := range []string{"accepted", "request", "declined", "removed", "blocked"} {
		copyRow("c_"+state, "person", "", "t_"+state, "NULL")
		sentRow("sc_"+state, "person", "", "c_"+state, "@thu", "thu", "off", "", "NULL", 0)
		prev, opened := "", 0
		if state == "declined" || state == "removed" {
			prev = "request"
		}
		if state == "accepted" {
			opened = 12
		}
		q = append(q, fmt.Sprintf(`INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, delivered, created_at, updated_at)
			VALUES ('c_%s', 'thu', '%s', '%s', %d, 1, %d, 12)`, state, state, prev, opened, 10+i))
	}
	sentRow("sc_far", "person", "h_team", "c_far", "@lan", "", "off", "", "NULL", 0)
	sentRow("sc_unsure", "person", "h_team", "", "@mai", "", "off", "", "NULL", 0)
	// An invite nobody claimed (10).
	copyRow("c_invited", "person", "", "t_9", "NULL")
	sentRow("sc_invited", "person", "", "c_invited", "new@acme.dev", "", "off", "", "NULL", 0)
	return append(q, `INSERT INTO share_invites (id, sender_id, email, copy_id, token_hash, created_at, expires_at)
		VALUES ('in_1', 'ana', 'new@acme.dev', 'c_invited', '`+kernel.HashSecret("inv_before")+`', 10, 4102444800000)`)
}

// SharedBefore upgrades a database with everything people could share before
// public pages had settings. No row changes, what was open is open for the
// same people, and what was closed stays closed. db is empty; open opens the
// store on it after the migration.
func SharedBefore(t *testing.T, db *sql.DB, engine string, open func(t *testing.T) Store) {
	must(t, sqlstore.MigrateTo(ctx, db, engine, v038Schema))
	for _, q := range sharedBefore() {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("data from before: %v\n%s", err, q)
		}
	}
	was := map[string][]map[string]string{}
	for _, name := range sharingTables {
		if was[name] = allRows(t, db, name, "before"); len(was[name]) == 0 {
			t.Fatalf("nothing in %s: the test proves nothing about it", name)
		}
	}
	must(t, sqlstore.Migrate(ctx, db, engine))
	for _, name := range sharingTables {
		keptRows(t, name, was[name], allRows(t, db, name, "after"))
	}
	if told := allRows(t, db, "shared_pages", "after"); len(told) != 0 {
		t.Errorf("the upgrade told people about pages: %v", told)
	}

	s := open(t)
	host := &sourceBefore{holds: map[string]string{"sc_unsure": "c_unsure"}}
	people := fakePeople{email: map[kernel.OwnerID]string{"thu": "thu@example.com", "bob": "bob@example.com"}}
	svc := sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: planOnly{}, Remote: host, Accounts: people, Clock: fixedClock{}, Publisher: eventlog.NewBus(0), BaseURL: "https://here.test"})
	sentBefore(t, s)
	unfinishedBefore(t, s, svc, host)
	requestBefore(t, svc)
	savedBefore(t, s, svc)
	pagesBefore(t, svc)
	receivedBefore(t, svc)
	invitedBefore(t, s, svc)
	expiredInvite(t, s, svc)
}

// allRows are the rows of a table as text, sorted. when makes it another
// query after the upgrade: PostgreSQL refuses a prepared one whose columns changed.
func allRows(t *testing.T, db *sql.DB, name, when string) []map[string]string {
	t.Helper()
	rows, err := db.QueryContext(ctx, "SELECT * FROM "+name+" /* "+when+" */") //nolint:gosec // one of the names above
	must(t, err)
	defer rows.Close()
	names, err := rows.Columns()
	must(t, err)
	var out []map[string]string
	for rows.Next() {
		cells := make([]any, len(names))
		for i := range cells {
			cells[i] = new(any)
		}
		must(t, rows.Scan(cells...))
		row := map[string]string{}
		for i, c := range cells {
			v := *c.(*any)
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			row[names[i]] = fmt.Sprint(v)
		}
		out = append(out, row)
	}
	must(t, rows.Err())
	key := func(row map[string]string) string {
		return row["id"] + "/" + row["copy_id"] + "/" + row["owner_id"] + "/" + row["person_id"] + "/" + row["email"]
	}
	slices.SortFunc(out, func(a, b map[string]string) int { return strings.Compare(key(a), key(b)) })
	return out
}

// filledIn is what the upgrade puts in a new column, by "table.column": a block
// keeps how the one who made it is known, a person is found by their handle and
// name, and an invitation keeps its sender's name.
var filledIn = map[string]func(row map[string]string) string{
	"share_blocks.handle":         func(map[string]string) string { return "bob" },
	"share_blocks.name":           func(map[string]string) string { return "Bob" },
	"share_invites.sender_name":   func(map[string]string) string { return "Ana" },
	"share_profiles.search_words": func(row map[string]string) string { return sqlstore.PeopleWords(row["handle"], row["name"]) },
}

// keptRows checks that the upgrade changed no value, and gave new columns
// nothing but what is filledIn.
func keptRows(t *testing.T, name string, was, is []map[string]string) {
	t.Helper()
	if len(was) != len(is) {
		t.Fatalf("%s: %d rows before, %d after", name, len(was), len(is))
	}
	for i, row := range is {
		for _, col := range slices.Sorted(maps.Keys(row)) {
			before, had := was[i][col]
			if had && row[col] != before {
				t.Errorf("%s.%s: %q became %q in %v", name, col, before, row[col], was[i])
			}
			if fill := filledIn[name+"."+col]; fill != nil {
				if want := fill(row); row[col] != want {
					t.Errorf("%s: the new %s says %q, want %q", name, col, row[col], want)
				}
				continue
			}
			if !had && row[col] != "0" && row[col] != "false" && row[col] != "" {
				t.Errorf("%s: the new %s says %q for a row from before", name, col, row[col])
			}
		}
	}
}

// sentBefore checks what the sender's list shows.
func sentBefore(t *testing.T, s Store) {
	t.Helper()
	sent, err := s.Sharing().ListSent(ctx, "ana", "t_1")
	must(t, err)
	unfinished := 0
	for i := range sent {
		c := &sent[i]
		if c.Name != "" || c.Page != (sharingdomain.Page{}) {
			t.Errorf("%s got settings: %+v", c.ID, c)
		}
		if (c.Sync == sharingdomain.SyncAuto) != (c.ID == "sc_auto") || c.TakenDown != (c.ID == "sc_down") || c.Removed() != (c.ID == "sc_gone") {
			t.Errorf("%s: %+v", c.ID, c)
		}
		if c.Unfinished() {
			unfinished++
		}
	}
	if len(sent) != 13 || unfinished != 1 {
		t.Errorf("%d copies are listed and %d can go on, want 13 and 1", len(sent), unfinished)
	}
	waiting, err := s.Sharing().ListOpenPublishRequests(ctx, "ana")
	if err != nil || len(waiting) != 1 || waiting[0].ID != "pr_1" || waiting[0].Version != 2 || !waiting[0].Sync {
		t.Errorf("an agent's request that waited: %+v %v", waiting, err)
	}
}

// unfinishedBefore: a send its host never answered ends as the copy the host
// has, under the same id, and nobody is sent a second one.
func unfinishedBefore(t *testing.T, s Store, svc *sharing.Service, host *sourceBefore) {
	t.Helper()
	c, err := svc.Send(ctx, "ana", "t_1", sharing.SendInput{HostID: "h_team", To: "@mai", SendID: "send-0001"})
	if err != nil || c.ID != "sc_unsure" || len(host.holds) != 1 {
		t.Fatalf("sent again: %+v %v, the host holds %v", c, err, host.holds)
	}
	if got, err := s.Sharing().GetSent(ctx, "ana", "sc_unsure"); err != nil || got.RemoteID != "c_unsure" || got.Unfinished() {
		t.Errorf("finished: %+v %v", got, err)
	}
	if _, err := svc.Send(ctx, "ana", "t_1", sharing.SendInput{HostID: "h_team", To: "@lan"}); !kernel.Is(err, kernel.KindConflict) || len(host.holds) != 1 {
		t.Errorf("a copy that had arrived, sent again: %v, the host holds %v", err, host.holds)
	}
}

// requestBefore: an agent's request that waited is refused, and Undo has it
// wait again under the same id.
func requestBefore(t *testing.T, svc *sharing.Service) {
	t.Helper()
	out, err := svc.DecidePublish(ctx, "ana", "pr_1", sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 2})
	if err != nil || out.Status != sharingdomain.ShareDenied {
		t.Fatalf("refused: %+v %v", out, err)
	}
	must(t, svc.UndoPublishDecision(ctx, "ana", "pr_1"))
	if list, err := svc.PublishRequests(ctx, "ana"); err != nil || len(list.Requests) != 1 || list.Requests[0].ID != "pr_1" {
		t.Errorf("after Undo: %+v %v", list, err)
	}
}

// savedBefore: what Save a copy made is the owner's own artifact, in no list
// of what is shared.
func savedBefore(t *testing.T, s Store, svc *sharing.Service) {
	t.Helper()
	if sent, err := s.Sharing().ListSent(ctx, "ana", "t_saved"); err != nil || len(sent) != 0 {
		t.Errorf("Save a copy is listed as sent: %+v %v", sent, err)
	}
	if got, err := svc.SharedWithPages(ctx, "ana", ""); err != nil || len(got.Items) != 0 {
		t.Errorf("Save a copy is under Shared with you: %+v %v", got, err)
	}
}

// pagesBefore: a public address opens what it opened, and a closed one stays closed.
func pagesBefore(t *testing.T, svc *sharing.Service) {
	t.Helper()
	for id, opens := range map[string]bool{"c_page": true, "c_auto": true, "c_gone": false, "c_accepted": false} {
		c, err := svc.PublicCopy(ctx, "slug-"+id)
		if opens && (err != nil || c.Content.Title != "Title "+id || !c.Page.EndsAt.IsZero()) {
			t.Errorf("the public link %s: %+v %v", id, c, err)
		}
		if !opens && !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s is open: %+v %v", id, c, err)
		}
	}
}

// receivedBefore: thu has the copies they had, under the same ids and states,
// and answers a request as before.
func receivedBefore(t *testing.T, svc *sharing.Service) {
	t.Helper()
	for who, want := range map[kernel.OwnerID]string{"thu": "copy c_request request|copy c_accepted accepted Title c_accepted", "bob": ""} {
		list, err := svc.SharedWithPages(ctx, who, "")
		must(t, err)
		var got []string
		for _, it := range list.Items {
			got = append(got, strings.TrimSpace(it.What+" "+it.ID+" "+it.State+" "+it.Title))
		}
		if strings.Join(got, "|") != want {
			t.Errorf("%s has %q, want %q", who, got, want)
		}
	}
	for _, closed := range []string{"c_request", "c_declined", "c_removed", "c_blocked"} {
		if _, err := svc.SharedCopy(ctx, "thu", closed); !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindForbidden) && !kernel.Is(err, kernel.KindConflict) {
			t.Errorf("%s opens for thu: %v", closed, err)
		}
	}
	item, err := svc.Decide(ctx, "thu", "c_request", sharingdomain.ShareAcceptOnce)
	if err != nil || item.State != sharingdomain.ShareAccepted || item.Title != "Title c_request" {
		t.Errorf("a request from before, accepted: %+v %v", item, err)
	}
}

// invitedBefore: an invite from before is for whoever has its link, a new one
// for its address only.
func invitedBefore(t *testing.T, s Store, svc *sharing.Service) {
	t.Helper()
	inv, token := sharingdomain.NewInvite("ana", "new@acme.dev", "c_invited", sharedNow)
	must(t, s.Sharing().CreateShareInvite(ctx, inv))
	if _, err := svc.ClaimInvite(ctx, "thu", token); !kernel.HasReason(err, kernel.ReasonOtherAddress) {
		t.Errorf("a new invite for another account: %v", err)
	}
	list, err := svc.ClaimInvite(ctx, "thu", "inv_before")
	if err != nil || !slices.ContainsFunc(list.Items, func(it sharing.SharedItem) bool { return it.ID == "c_invited" }) {
		t.Errorf("an invite from before: %+v %v", list, err)
	}
}

// expiredInvite: whoever has the link of an invite that ran out hears so. A
// stop link, an invite that was used and a wrong link are no invite at all.
func expiredInvite(t *testing.T, s Store, svc *sharing.Service) {
	t.Helper()
	long := sharedNow.Add(-2 * sharingdomain.InviteTTL)
	inv, expired := sharingdomain.NewInvite("ana", "late@acme.dev", "c_invited", long)
	must(t, s.Sharing().CreateShareInvite(ctx, inv))
	inv, used := sharingdomain.NewInvite("ana", "late@acme.dev", "c_invited", long)
	inv.ClaimedAt = &long
	must(t, s.Sharing().CreateShareInvite(ctx, inv))
	inv, stop := sharingdomain.NewStopLink("ana", "late@acme.dev", "c_invited", long)
	must(t, s.Sharing().CreateShareInvite(ctx, inv))
	inv, stopped := sharingdomain.NewInvite("ana", "stopped@acme.dev", "c_invited", long)
	must(t, s.Sharing().CreateShareInvite(ctx, inv))
	inv, open := sharingdomain.NewInvite("ana", "late@acme.dev", "c_invited", sharedNow)
	must(t, s.Sharing().CreateShareInvite(ctx, inv))
	if look, err := svc.LookInvite(ctx, "", open); err != nil || look.From.ID != "ana" || !look.Expires.Equal(inv.ExpiresAt) {
		t.Errorf("an open invite: %+v %v", look, err)
	}
	if _, err := svc.LookInvite(ctx, "", expired); !kernel.Is(err, kernel.KindNotFound) || !kernel.HasReason(err, kernel.ReasonExpired) {
		t.Errorf("an invite that ran out: %v", err)
	}
	if _, err := svc.ClaimInvite(ctx, "thu", expired); !kernel.Is(err, kernel.KindNotFound) || !kernel.HasReason(err, kernel.ReasonExpired) {
		t.Errorf("collecting an invite that ran out: %v", err)
	}
	for what, token := range map[string]string{"a used one": used, "a stop link": stop, "one to an address that stopped them": stopped, "a wrong link": "cz_in_wrong"} {
		if _, err := svc.LookInvite(ctx, "", token); !kernel.Is(err, kernel.KindNotFound) || kernel.HasReason(err, kernel.ReasonExpired) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// fakePeople answers what sharing asks about accounts here; the rest is not used.
type fakePeople struct {
	sharing.Accounts
	email map[kernel.OwnerID]string
}

func (f fakePeople) Get(_ context.Context, id kernel.OwnerID) (*account.Account, error) {
	return &account.Account{ID: id, Email: f.email[id]}, nil
}
func (f fakePeople) ByEmail(_ context.Context, email string) (*account.Account, error) {
	for id, theirs := range f.email {
		if theirs == email {
			return &account.Account{ID: id, Email: email}, nil
		}
	}
	return nil, kernel.NotFound("nobody has this address")
}
func (fakePeople) InvitesStopped(_ context.Context, email string) (bool, error) {
	return email == "stopped@acme.dev", nil
}
func (fakePeople) Suspended(kernel.OwnerID) bool { return false }
func (fakePeople) Public() bool                  { return true }

type fixedClock struct{}

func (fixedClock) Now() time.Time { return sharedNow }

// planOnly is the artifact t_1 as sharing reads it.
type planOnly struct{ sharing.Artifacts }

func (planOnly) Snapshot(_ context.Context, _ kernel.OwnerID, id string, _ int) (library.Snapshot, error) {
	if id != "t_1" {
		return library.Snapshot{}, kernel.NotFound("artifact not found")
	}
	return library.Snapshot{Title: "Plan", Kind: "post", Version: 3, Number: 3}, nil
}

func (planOnly) LatestVersion(context.Context, kernel.OwnerID, string) (int, error) { return 3, nil }

// sourceBefore is the other server: holds has its copies by the sender's id,
// and a repeated id is answered with the copy it has.
type sourceBefore struct {
	sharing.Remote
	holds map[string]string
}

func (*sourceBefore) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	return true, nil
}

func (h *sourceBefore) Create(_ context.Context, _ sharing.Conn, in sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	if h.holds[in.ID] == "" {
		h.holds[in.ID] = "c_new"
	}
	return sharing.IncomingCopyOutput{ID: h.holds[in.ID], Link: "https://team.test/s/slug-" + h.holds[in.ID], State: sharingdomain.CopySent}, nil
}
