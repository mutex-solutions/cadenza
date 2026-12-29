package harness

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A page should fetch its data in batches, even with a different owner on every row.
// Count each request separately from fixture writes and last-use bookkeeping.
func TestSharedReadsBatchTheirQueries(t *testing.T) {
	for _, n := range []int{1, 50, 500} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel() // each has a server, a database and a count of its own
			measureSharing(t, n, "sqlite:"+t.TempDir()+"/sharing.db")
		})
	}
}

func measureSharing(t *testing.T, n int, path string) {
	dir := t.TempDir()
	people, agent, machine := readAccounts(t, path, n)
	counter := sqlcount.New(time.Second)
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_PUBLIC_URL": "https://bench.example.com", "CADENZA_MODE": "public", "CADENZA_DATABASE": path}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(t.Context(), cfg, "bench", slog.New(slog.DiscardHandler), app.WithDriverWrapper(countPrepared(counter)))
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	h := s.Handler()
	probe := readProbe{t, h, counter}
	post := probe.post
	for _, p := range people {
		probe.newNotesFollowLevel(p.token)
	}
	ids := make([]string, len(people))
	publish := func(p sharingAccount) string {
		var d spec.DraftOutput
		post(p.token, "drafts", spec.DraftInput{Title: "Reading list", Body: canvasBody}, &d)
		var pub spec.PublishOutput
		post(p.token, "drafts/"+d.ID+"/publish", nil, &pub)
		return pub.ArtifactID
	}
	var owned []string
	for range n - 1 {
		owned = append(owned, publish(people[0]))
	}
	for i, p := range people {
		ids[i] = publish(p)
	}
	owned = append(owned, ids[0])
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = nil
	seedOriginals(t, path, people, ids)
	t.Run("summary", func(t *testing.T) { checkSummary(t, path, people[0], ids) })
	s, err = app.New(t.Context(), cfg, "bench", slog.New(slog.DiscardHandler), app.WithDriverWrapper(countPrepared(counter)))
	if err != nil {
		t.Fatal(err)
	}
	h = s.Handler()
	if err := s.CatchUpSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	probe = readProbe{t, h, counter}
	probe.run(people, agent, machine, ids, owned, !strings.HasPrefix(path, "sqlite:"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = nil
	t.Run("sent-profiles", func(t *testing.T) { checkSentProfiles(t, people, path) })
}

type readProbe struct {
	t       *testing.T
	h       http.Handler
	counter *sqlcount.Counter
}

func (p readProbe) check(label, token, path string, body any) {
	t, h, counter := p.t, p.h, p.counter
	t.Helper()

	method := "GET"
	if body != nil {
		method = "POST"
	}
	call := traceCall()
	counter.StartTrace()
	err := serveDirect(sqlcount.WithCall(t.Context(), &call.Call), h, Call{Method: method, Token: token, Path: "/api/v1/" + path, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if repeats := logSQL(t, label, call); repeats > 0 && (label != "copy-readers" || !allowedRepeats(label, call, false)) {
		t.Errorf("%s: %d repeated statements", label, repeats)
	}
	profiles := 0
	for _, q := range counter.EndTrace() {
		if strings.Contains(q.SQL, "name: GetProfile ") {
			profiles += q.Count
		} else if q.Count > 4 {
			t.Errorf("%s: %dx %.75s", label, q.Count, q.SQL)
		}
	}
	t.Logf("%s statements=%d profiles=%d", label, call.Statements(), profiles)
	checkReadLimit(t, label, call.Statements())
	if profiles > 4 {
		t.Errorf("%s: %d profile lookups; batch the people on this page", label, profiles)
	}
}

// The same bound applies with one owner or a full page of different owners.
func checkReadLimit(t *testing.T, label string, statements int64) {
	t.Helper()
	var limit int64
	switch {
	case strings.HasPrefix(label, "library?") && strings.Contains(label, "originals=true"):
		limit = 9 // one of them the agents that have work here
		if strings.Contains(label, "&q=") {
			limit += 3
		}
	case label == "shared?pages=true&what=copy,page,original":
		limit = 9
	case label == "inbox-updates":
		limit = 7
	default:
		return
	}
	if statements > limit {
		t.Errorf("%s: %d statements, want at most %d", label, statements, limit)
	}
}

func (p readProbe) post(token, path string, body, out any) {
	p.t.Helper()
	sharingCall(p.t, p.h, Call{Method: "POST", Token: token, Path: "/api/v1/" + path, Body: body}, out)
}

func (p readProbe) run(people []sharingAccount, agent, machine string, ids, owned []string, postgres bool) {
	check := func(label, token, path string, body any) {
		p.t.Run(label, func(t *testing.T) { readProbe{t, p.h, p.counter}.check(label, token, path, body) })
	}
	post := p.post
	owner, member := people[0].token, people[1].token
	a := "artifacts/" + ids[0] + "/"
	thread := "threads/" + ids[0]
	check("rename", owner, a+"rename", spec.RenameArtifactInput{Title: "Reading today"})
	for _, path := range []string{"version", "me", "library?sessions=true&limit=50", "shared?pages=true", "library", "library?q=reading", "library?who=shared",
		"people", "people/find", "people/find?q=reader", "shared", "events?after=0"} {
		check(path, owner, path, nil)
	}
	check("person", owner, "people/"+people[1].id, nil)
	check("thread", owner, thread, nil)
	check("access", owner, a+"access", nil)
	check("copies", owner, a+"copies", nil)
	post(owner, "access/level", spec.AccessLevelInput{Level: 4}, nil)
	check("agent-list", agent, "artifacts", nil)
	check("agent-own", agent, "artifacts/"+ids[0], nil)
	check("inbox", agent, "responses", nil)
	// Original reads
	for _, path := range []string{"library?originals=true&sessions=true&limit=50", "library?originals=true", "library?originals=true&who=shared",
		"library?who=shared&originals=true&archived=true&limit=200", "library?originals=true&q=reading", "shared?pages=true&what=copy,page,original"} {
		check(path, owner, path, nil)
	}
	for _, suffix := range []string{"first-share", "sharing", "trace", "trace?limit=200", "note"} {
		check(suffix, owner, a+suffix, nil)
	}
	check("member-sharing", member, a+"sharing", nil)
	check("member-thread", member, thread, nil)
	check("member-note", member, a+"note", nil)
	check("member-events", member, "events?after=0", nil)
	check("agent-list-shared", agent, "artifacts?originals=true", nil)
	check("agent-shared", agent, "artifacts/"+ids[1]+"?originals=true", nil)
	// The agent has seen version one. An update from the owner needs no member name.
	for batch := range slices.Chunk(owned, 50) {
		var ack spec.AckInput
		for _, id := range batch {
			ack.Versions = append(ack.Versions, spec.ArtifactVersion{ArtifactID: id, Version: 1})
			var draft spec.DraftOutput
			post(owner, "drafts", spec.DraftInput{ArtifactID: id, BaseVersion: 1, Title: "Reading list", Body: canvasBody + "More"}, &draft)
			post(owner, "drafts/"+draft.ID+"/publish", nil, nil)
		}
		post(agent, "responses/ack", ack, nil)
	}
	check("inbox-updates", agent, "responses", nil)

	var host spec.ShareHost
	post(owner, "share-hosts/here", nil, &host)
	var link spec.SentCopy
	post(owner, a+"copy-links", spec.CopyLinkInput{HostID: host.ID, SendID: "readers-001"}, &link)
	var item spec.SharedItem
	for _, p := range people[1:] {
		post(p.token, "copy-links/accept", spec.CopyLinkAcceptInput{Slug: link.Link}, &item)
	}
	check("copy-readers", owner, "copies/"+link.ID+"/readers", nil)
	check("shared-copy", member, "shared/"+item.ID, nil)
	check("host-can", owner, "share-hosts/"+host.ID+"/can", nil)
	p.t.Run("routes", func(t *testing.T) {
		p.probeRoutes(t, people, routeKeys{agent, machine, ids[0], link.ID, item.ID, host.ID}, postgres)
	})
}

func readAccounts(t testing.TB, path string, n int) ([]sharingAccount, string, string) {
	t.Helper()
	ctx := t.Context()
	if file, ok := strings.CutPrefix(path, "sqlite:"); ok {
		migrated.File(t, file)
	}
	st, err := openSharingStore(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clock := kernel.SystemClock{}
	accounts := account.NewService(account.Deps{Store: st.Account(), Settings: st.Settings(), Clock: clock, Config: account.Config{DefaultMode: account.ModePublic}})
	signin := access.NewSignin(access.SigninDeps{Store: st.Access(), Clock: clock, Pub: eventlog.NewBus(0)})
	var people []sharingAccount
	for i := 0; i <= n; i++ {
		name := fmt.Sprintf("reader%d", i)
		a, err := accounts.Create(ctx, account.NewAccount{Email: name + "@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		g, err := signin.Open(ctx, access.Client{}, a.ID, access.MethodEmail)
		if err != nil {
			t.Fatal(err)
		}
		p := sharingdomain.DefaultProfile(a.ID)
		p.GoLive(name, time.Unix(1700000000, 0))
		if err := st.Sharing().SaveProfile(ctx, p); err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			if err := st.Sharing().AddContact(ctx, kernel.OwnerID(people[0].id), a.ID, time.Unix(1700000000, 0)); err != nil {
				t.Fatal(err)
			}
		}
		people = append(people, sharingAccount{name, string(a.ID), g.Token})
	}
	svc := access.NewService(st.Access(), clock, eventlog.NewBus(0))
	start, err := svc.PairStart(ctx, "desk", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PairApprove(ctx, kernel.OwnerID(people[0].id), start.Code, "desk"); err != nil {
		t.Fatal(err)
	}
	poll, err := svc.PairPoll(ctx, start.PairID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	principal, err := svc.Authenticate(ctx, poll.MachineKey)
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.MintSessionKey(ctx, principal, access.SessionKeyInput{Agent: "codex", AgentSessionID: "reader"})
	if err != nil {
		t.Fatal(err)
	}
	return people, session.SessionKey, poll.MachineKey
}

// Each reader shares a note back, giving the list as many authors as notes.
// 500 on one note is a synthetic stress case beyond the normal cap of 50.
func seedOriginals(t *testing.T, path string, people []sharingAccount, ids []string) {
	ctx := t.Context()
	st, err := openSharingStore(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = st.Sharing().InTx(ctx, func(r sharing.Repo) error {
		at := time.Unix(1700000000, 0)
		for i := 1; i < len(people); i++ {
			for _, pair := range [][2]int{{0, i}, {i, 0}} {
				from, to := pair[0], pair[1]
				p := sharing.SharePerson{Owner: kernel.OwnerID(people[from].id), ArtifactID: ids[from], Person: kernel.OwnerID(people[to].id),
					Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: at, AcceptedAt: at}
				if from == 0 {
					if err := seedCopyAndLink(ctx, r, &p, ids[i]); err != nil {
						return err
					}
				}
				if err := r.SaveSharePerson(ctx, p); err != nil {
					return err
				}
				if err := r.AddTrace(ctx, librarydomain.TraceLine{Owner: p.Owner, ArtifactID: p.ArtifactID, By: librarydomain.ByPerson(p.Person), Action: librarydomain.TracePersonJoined, At: at}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Include senders on older clients and the names on used one-person links.
func seedCopyAndLink(ctx context.Context, r sharing.Repo, p *sharing.SharePerson, theirs string) error {
	owner, person, at := p.Owner, p.Person, p.CreatedAt
	c, err := sharing.NewCopy(person, sharingdomain.AudiencePerson, sharing.CopyContent{Title: "Reading", Kind: "post", Version: 1}, sharing.CopyOrigin{ArtifactID: theirs, Version: 1}, at)
	if err != nil {
		return err
	}
	if err := r.CreateCopy(ctx, c); err != nil {
		return err
	}
	if err := r.CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, owner, sharingdomain.AsRequest, false, at)); err != nil {
		return err
	}
	link := &sharingdomain.ShareLink{ID: kernel.NewID("l"), Owner: owner, ArtifactID: p.ArtifactID, Role: librarydomain.RoleView, OnePerson: true, TokenHash: kernel.NewID("h"), CreatedAt: at}
	if err := r.CreateShareLink(ctx, link); err != nil {
		return err
	}
	used, err := r.UseShareLink(ctx, link, person, at)
	if err == nil && !used {
		return fmt.Errorf("link not used: %s", link.ID)
	}
	return err
}

// One person has notifications from several other owners when quiet hours end.
func checkSummary(t *testing.T, path string, person sharingAccount, ids []string) {
	ctx := t.Context()
	counter := sqlcount.New(time.Second)
	st, err := openSharingStore(ctx, path, counter.Wrap)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	repo := st.Notify()
	owner := kernel.OwnerID(person.id)
	probeJobs(t, st, owner, ids[0], len(ids)-1)
	ids = ids[1:]
	for _, id := range ids {
		e := notifydomain.Entry{ID: kernel.NewID("n"), Owner: owner, Kind: notifydomain.KindShared, ThreadID: id, Status: notifydomain.StatusHeld, CreatedAt: time.Unix(1700000000, 0)}
		if err := repo.CreateNotification(ctx, &e); err != nil {
			t.Fatal(err)
		}
	}
	clock := kernel.SystemClock{}
	lib := library.NewService(library.Deps{Store: st.Library(), Clock: clock})
	svc := notify.NewService(notify.Deps{Repo: repo, Clock: clock, Describe: lib})
	call := traceCall()
	if err := svc.Tick(sqlcount.WithCall(ctx, &call.Call)); err != nil {
		t.Fatal(err)
	}
	logSQL(t, "summary", call)
	t.Logf("summary statements=%d", call.Statements())
	if call.Statements() > 20 {
		t.Errorf("one summary made %d statements for %d artifacts", call.Statements(), len(ids))
	}
}
