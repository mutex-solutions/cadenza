package storetest

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func testAccounts(t *testing.T, s Store) {
	r := s.Account()
	owner := &account.Account{ID: "o_1", Role: account.RoleOwner, CreatedAt: t0}
	mai := &account.Account{ID: "o_2", Email: "mai@acme.dev", Name: "Mai", Role: account.RoleMember, CreatedAt: t0.Add(time.Second)}
	must(t, r.CreateAccount(ctx, owner))
	must(t, r.CreateAccount(ctx, mai))
	if err := r.CreateAccount(ctx, &account.Account{ID: "o_3", Role: account.RoleOwner, CreatedAt: t0}); err == nil {
		t.Fatal("a second owner must be refused")
	}
	if err := r.CreateAccount(ctx, &account.Account{ID: "o_4", Email: "mai@acme.dev", Role: account.RoleMember, CreatedAt: t0}); err == nil {
		t.Fatal("two accounts with one address must be refused")
	}
	got, err := r.GetAccountByEmail(ctx, "mai@acme.dev")
	must(t, err)
	if got.ID != "o_2" || got.Name != "Mai" || got.Suspended() {
		t.Fatalf("by email = %+v", got)
	}
	_, err = r.GetAccountByEmail(ctx, "")
	wantNotFound(t, err)
	testRolesAndSuspension(t, r)
	testQuotasAndUsage(t, s)
}

// testCheckAccount: under its lock an account says whether anything may still be stored for it.
func testCheckAccount(t *testing.T, r account.Store) {
	t.Helper()
	for id, want := range map[kernel.OwnerID]kernel.Kind{"o_1": "", "o_2": kernel.KindForbidden, "o_gone": kernel.KindUnauthorized} {
		err := r.InTx(ctx, func(tx account.Repo) error {
			if err := tx.LockOwner(ctx, id); err != nil {
				return err
			}
			return tx.CheckAccount(ctx, id)
		})
		if want == "" && err != nil || want != "" && !kernel.Is(err, want) {
			t.Errorf("account %s: %v, want %s", id, err, want)
		}
	}
}

// testCheckAdmin: the owner o_1 is an admin who can act, and o_2 is one or is refused with want.
func testCheckAdmin(t *testing.T, r account.Store, want kernel.Kind) {
	t.Helper()
	svc := account.NewService(account.Deps{Store: r})
	if err := svc.CheckAdmin(ctx, "o_1"); err != nil {
		t.Errorf("the owner as an admin: %v", err)
	}
	if err := svc.CheckAdmin(ctx, "o_2"); want == "" && err != nil || want != "" && !kernel.Is(err, want) {
		t.Errorf("o_2 as an admin: %v, want %q", err, want)
	}
}

func testRolesAndSuspension(t *testing.T, r account.Store) {
	if ok, err := r.SetRole(ctx, "o_1", account.RoleMember); err != nil || ok {
		t.Fatalf("the owner's role must not change: %v %v", ok, err)
	}
	testCheckAdmin(t, r, kernel.KindForbidden)
	if ok, err := r.SetRole(ctx, "o_2", account.RoleAdmin); err != nil || !ok {
		t.Fatalf("set role: %v %v", ok, err)
	}
	if a, err := r.GetAccount(ctx, "o_2"); err != nil || a.Role != account.RoleAdmin {
		t.Fatalf("account role: %+v %v", a, err)
	}
	testCheckAdmin(t, r, "")
	at := t0.Add(time.Hour)
	if ok, _ := r.SetSuspended(ctx, "o_1", &at); ok {
		t.Fatal("the owner can't be suspended")
	}
	if ok, _ := r.SetSuspended(ctx, "o_2", &at); !ok {
		t.Fatal("suspend")
	}
	testCheckAdmin(t, r, kernel.KindForbidden)
	testCheckAccount(t, r)
	ids, err := r.SuspendedAccounts(ctx)
	must(t, err)
	all, err := r.ListAccounts(ctx)
	must(t, err)
	n, err := r.CountAccounts(ctx)
	must(t, err)
	if len(ids) != 1 || ids[0] != "o_2" || len(all) != 2 || all[1].Role != account.RoleAdmin || n != 2 {
		t.Fatalf("suspended %v, all %+v, count %d", ids, all, n)
	}
}

func testQuotasAndUsage(t *testing.T, s Store) {
	r := s.Account()
	seed(t, s)
	must(t, s.Files().SaveFile(ctx, fileRecord(sha('a'), 1000)))
	must(t, s.Files().SaveFile(ctx, fileRecord(sha('b'), 24)))
	u, err := r.Usage(ctx, owner)
	must(t, err)
	if u.Bytes != 1024 || u.Machines != 1 || u.Artifacts != 0 {
		t.Fatalf("usage = %+v", u)
	}
	must(t, s.Library().CreateDraft(ctx, &library.Draft{ID: "d_one", Owner: owner, Title: "Draft", CreatedAt: t0, UpdatedAt: t0}))
	u, err = r.Usage(ctx, owner)
	must(t, err)
	all, err := r.AllUsage(ctx)
	must(t, err)
	if u.Artifacts != 1 || all[owner].Artifacts != u.Artifacts {
		t.Errorf("draft slots: account=%d admin=%d", u.Artifacts, all[owner].Artifacts)
	}
	if all[owner].Bytes != 1024 || len(all) != 1 {
		t.Fatalf("all usage = %+v", all)
	}
	testOpenedTextTakesRoom(t, s)
	other := fileRecord(sha('a'), 1000)
	other.Owner = "o_2"
	must(t, s.Files().SaveFile(ctx, other))
	if n, err := r.StoredBytes(ctx); err != nil || n != 2024 {
		t.Fatalf("stored bytes of all accounts = %d %v, want 2024", n, err)
	}
	testDefinitionsCount(t, s)
	testQuotas(t, r)
}

// The text of an artifact opened from a file counts as stored, byte for byte;
// that of any other, and what belongs to another account, doesn't.
func testOpenedTextTakesRoom(t *testing.T, s Store) {
	t.Helper()
	lib := s.Library()
	usage := func() int64 {
		t.Helper()
		u, err := s.Account().Usage(ctx, owner)
		must(t, err)
		all, err := s.Account().AllUsage(ctx)
		must(t, err)
		if all[owner].Bytes != u.Bytes {
			t.Errorf("the account stores %d bytes, admins see %d", u.Bytes, all[owner].Bytes)
		}
		return u.Bytes
	}
	before := usage()
	var ids []string
	for _, title := range []string{"opened", "made"} {
		th, err := library.NewOwnerArtifact(owner, librarydomain.KindUpload, title, t0)
		must(t, err)
		ids = append(ids, th.ID)
		must(t, lib.CreateThread(ctx, th))
		must(t, lib.CreatePost(ctx, &library.Post{ID: "p_" + title, Owner: owner, ThreadID: th.ID, Seq: 1, RetryID: title, Summary: "cà", SummaryHTML: "<p>cà</p>", CreatedAt: t0,
			Attachments: []library.Attachment{{Template: "note", Version: 1, Data: json.RawMessage(`{"a":1}`), View: json.RawMessage(`{"b":22}`)},
				{Index: 1, Template: "note", Version: 1, Data: json.RawMessage(`{}`), View: json.RawMessage(`{}`)}}}))
	}
	must(t, s.Settings().SetSetting(ctx, "file_origin:o_2:"+ids[1], "{}"))
	if got := usage(); got != before {
		t.Errorf("what the account made takes %d bytes", got-before)
	}
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+ids[0], "{}"))
	if got := usage() - before; got != 3+10+7+8+2+2 {
		t.Errorf("the opened artifact takes %d bytes, want 32", got)
	}
	testDeletedTextTakesRoom(t, s, usage)
}

// A deleted artifact's text stays stored until the purge, and counts until then.
func testDeletedTextTakesRoom(t *testing.T, s Store, usage func() int64) {
	t.Helper()
	lib := s.Library()
	before := usage()
	th, err := library.NewOwnerArtifact(owner, librarydomain.KindUpload, "deleted", t0)
	must(t, err)
	must(t, lib.CreateThread(ctx, th))
	must(t, lib.CreatePost(ctx, &library.Post{ID: "p_deleted", Owner: owner, ThreadID: th.ID, Seq: 1, RetryID: "deleted", Summary: "cà", SummaryHTML: "<p>cà</p>", CreatedAt: t0}))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(owner)+":"+th.ID, "{}"))
	must(t, lib.RemoveArtifact(ctx, th, t0))
	if got := usage() - before; got != 3+10 {
		t.Errorf("deleted, the opened artifact takes %d bytes, want 13", got)
	}
	_, err = lib.PurgeArtifact(ctx, owner, th.ID, library.ContentFiles{})
	must(t, err)
	if got := usage(); got != before {
		t.Errorf("purged, the opened artifact takes %d bytes", got-before)
	}
}

// Every version of a template or block counts, by its bytes, beside the 1024
// of the owner's files and the 32 of the opened artifact.
func testDefinitionsCount(t *testing.T, s Store) {
	t.Helper()
	r := s.Account()
	must(t, s.Catalog().Change(ctx, owner, func(w catalogdomain.Writer) error {
		one := catalogdomain.Stored{Owner: owner, Name: "card", Version: 1, Source: "owner", Definition: json.RawMessage(`{"a":"é"}`), CreatedAt: t0}
		two := one
		two.Version, two.Definition = 2, json.RawMessage(`{"a":""}`)
		if err := errors.Join(w.CreateTemplate(ctx, &one), w.CreateTemplate(ctx, &two), w.CreateBlock(ctx, &one)); err != nil {
			return err
		}
		if n, err := w.AccountBytes(ctx, owner); err != nil || n != 1024+32+10+8+10 {
			t.Errorf("account bytes while saving = %d %v", n, err)
		}
		return nil
	}))
	u, err := r.Usage(ctx, owner)
	must(t, err)
	all, err := r.AllUsage(ctx)
	must(t, err)
	n, err := r.StoredBytes(ctx)
	must(t, err)
	if u.Definitions != 28 || u.Bytes != 1084 || all[owner].Bytes != 1084 || all["o_2"].Bytes != 1000 || n != 2052 {
		t.Errorf("usage %+v, admin %+v, all accounts %d", u, all, n)
	}
}

func testQuotas(t *testing.T, r account.Store) {
	t.Helper()
	must(t, r.SetQuota(ctx, owner, account.Quota{MaxArtifacts: 5, MaxBytes: 10}, t0))
	must(t, r.SetQuota(ctx, owner, account.Quota{MaxArtifacts: 6}, t0))
	qs, err := r.AllQuotas(ctx)
	must(t, err)
	if qs[owner] != (account.Quota{MaxArtifacts: 6}) {
		t.Fatalf("quotas = %+v", qs)
	}
	if q, err := r.QuotaFor(ctx, owner); err != nil || q != qs[owner] {
		t.Errorf("quota = %+v, %v", q, err)
	}
	if q, err := r.QuotaFor(ctx, "o_2"); err != nil || q != (account.Quota{}) {
		t.Errorf("other account's quota = %+v, %v", q, err)
	}
	must(t, r.DeleteQuota(ctx, owner))
	if qs, _ := r.AllQuotas(ctx); len(qs) != 0 {
		t.Fatal("quota not deleted")
	}
}

func testInvites(t *testing.T, s Store) {
	r := s.Account()
	must(t, r.CreateAccount(ctx, &account.Account{ID: owner, Role: account.RoleOwner, CreatedAt: t0}))
	open := &account.Invite{ID: "iv_1", TokenHash: "h1", Email: "a@x.dev", Role: account.RoleMember, InvitedBy: owner, CreatedAt: t0,
		ExpiresAt: t0.Add(account.InviteTTL)}
	old := &account.Invite{ID: "iv_2", TokenHash: "h2", Email: "b@x.dev", Role: account.RoleAdmin, InvitedBy: owner,
		CreatedAt: t0.Add(-15 * 24 * time.Hour), ExpiresAt: t0.Add(-time.Hour)}
	must(t, r.CreateInvite(ctx, open))
	must(t, r.CreateInvite(ctx, old))
	got, err := r.GetInviteByToken(ctx, "h1")
	must(t, err)
	if got.Email != "a@x.dev" || !got.Usable(t0) {
		t.Fatalf("invite = %+v", got)
	}
	list, err := r.OpenInvites(ctx, t0)
	must(t, err)
	if len(list) != 1 || list[0].ID != "iv_1" {
		t.Fatalf("open invites = %+v (expired ones are left out)", list)
	}
	if n, _ := r.CountInvitesSince(ctx, owner, t0.Add(-24*time.Hour)); n != 1 {
		t.Fatalf("invites today = %d", n)
	}
	if ok, _ := r.AcceptInvite(ctx, "iv_1", "o_9", t0); !ok {
		t.Fatal("accept")
	}
	if ok, _ := r.CloseInvite(ctx, "iv_1", t0); ok {
		t.Fatal("an invite closes once")
	}
	if got, _ := r.GetInviteByToken(ctx, "h1"); got.AcceptedBy != "o_9" || got.Usable(t0) {
		t.Fatalf("closed invite = %+v", got)
	}
	must(t, r.AddInviteStop(ctx, "b@x.dev", t0))
	must(t, r.AddInviteStop(ctx, "b@x.dev", t0))
	must(t, r.CloseInvitesTo(ctx, "b@x.dev", t0))
	if stopped, _ := r.InviteStopped(ctx, "b@x.dev"); !stopped {
		t.Fatal("stop not kept")
	}
	if stopped, _ := r.InviteStopped(ctx, "a@x.dev"); stopped {
		t.Fatal("only the stopped address")
	}
}

// Lifting a stop takes only that address's, and it can be stopped again.
func testInviteStopLifted(t *testing.T, s Store) {
	r := s.Account()
	must(t, r.AddInviteStop(ctx, "b@x.dev", t0))
	must(t, r.AddInviteStop(ctx, "c@x.dev", t0))
	must(t, r.RemoveInviteStop(ctx, "b@x.dev"))
	must(t, r.RemoveInviteStop(ctx, "b@x.dev"))
	for email, want := range map[string]bool{"b@x.dev": false, "c@x.dev": true} {
		if stopped, err := r.InviteStopped(ctx, email); err != nil || stopped != want {
			t.Fatalf("after b's stop is lifted, %s stopped = %v %v", email, stopped, err)
		}
	}
	must(t, r.AddInviteStop(ctx, "b@x.dev", t0))
	if stopped, _ := r.InviteStopped(ctx, "b@x.dev"); !stopped {
		t.Fatal("stopped again after it was lifted")
	}
}

// An open report's reason and the version seen can be replaced; a closed one
// keeps its own.
func testReportReason(t *testing.T, s Store) {
	r := s.Account()
	must(t, r.CreateAccountReport(ctx, &account.Report{ID: "rp_r", Kind: account.ReportCopy, AccountID: "o_2", TargetRef: "c_r",
		Title: "Airdrop", Reason: "scam", Reporter: "Chi", Snapshot: "s", Status: account.ReportOpen, CreatedAt: t0}))
	reason := func() string {
		t.Helper()
		got, err := r.GetAccountReport(ctx, "rp_r")
		must(t, err)
		return fmt.Sprintf("%s, seen %d", got.Reason, got.SeenVersion)
	}
	if ok, err := r.AddToAccountReport(ctx, "rp_r", "scam\n\nit asks for my bank password", 1); err != nil || !ok {
		t.Fatalf("set the reason: %v %v", ok, err)
	}
	if got := reason(); got != "scam\n\nit asks for my bank password, seen 1" {
		t.Fatalf("reason = %q", got)
	}
	if ok, err := r.CloseAccountReport(ctx, "rp_r", account.ReportDismissed, "", t0); err != nil || !ok {
		t.Fatalf("close: %v %v", ok, err)
	}
	if ok, err := r.AddToAccountReport(ctx, "rp_r", "later", 2); err != nil || ok {
		t.Fatalf("set a closed report's reason: %v %v, want false", ok, err)
	}
	if got := reason(); got != "scam\n\nit asks for my bank password, seen 1" {
		t.Fatal("a closed report's reason changed")
	}
}

func testReportsAndLog(t *testing.T, s Store) {
	r := s.Account()
	rep := &account.Report{ID: "rp_1", Kind: account.ReportCopy, AccountID: "o_2", TargetRef: "c_1", Title: "Airdrop", Reason: "scam",
		Reporter: "a visitor", Snapshot: "Connect your wallet", Status: account.ReportOpen, CreatedAt: t0,
		ShownAt: t0.Add(-time.Hour), SeenVersion: 2, ReporterID: "o_chi"}
	must(t, r.CreateAccountReport(ctx, rep))
	list, err := r.ListAccountReports(ctx)
	must(t, err)
	if len(list) != 1 || list[0].Snapshot != "" || list[0].Title != "Airdrop" {
		t.Fatalf("reports list = %+v (never the snapshot)", list)
	}
	if n, err := r.CountOpenAccountReports(ctx); err != nil || n != 1 {
		t.Fatalf("open reports = %d, %v", n, err)
	}
	testOpenReportOfOnePerson(t, r)
	must(t, r.ClaimAccountReport(ctx, "rp_1", "o_2")) // whom it is about: any other admin takes it over
	must(t, r.ClaimAccountReport(ctx, "rp_1", "o_admin"))
	must(t, r.ClaimAccountReport(ctx, "rp_1", "o_other"))
	got, err := r.GetAccountReport(ctx, "rp_1")
	must(t, err)
	if got.HandledBy != "o_admin" || got.Snapshot != "Connect your wallet" {
		t.Fatalf("report = %+v (the first admin keeps it)", got)
	}
	wantSeen(t, got, rep)
	if ok, _ := r.CloseAccountReport(ctx, "rp_1", account.ReportDismissed, "fine", t0); !ok {
		t.Fatal("close")
	}
	if ok, _ := r.CloseAccountReport(ctx, "rp_1", account.ReportSuspended, "", t0); ok {
		t.Fatal("a report closes once")
	}
	testClosedReportKeepsItsHandler(t, r)
	_, err = r.OpenAccountReportOn(ctx, "o_chi", account.ReportCopy, "c_1", "Connect your wallet")
	wantNotFound(t, err) // closed
	if n, err := r.CountOpenAccountReports(ctx); err != nil || n != 0 {
		t.Fatalf("open reports after closing = %d, %v", n, err)
	}
	testAdminLog(t, r, owner)
}

func testAdminLog(t *testing.T, r account.Repo, owner kernel.OwnerID) {
	t.Helper()
	must(t, r.AddAction(ctx, &account.Action{ID: "al_1", At: t0, Actor: owner, Action: "role", Target: "o_2", Detail: "admin"}))
	must(t, r.AddAction(ctx, &account.Action{ID: "al_2", At: t0.Add(time.Second), Actor: owner, Action: "mode", Detail: "public"}))
	for _, c := range []struct {
		action, target string
		since          time.Time
		want           bool
	}{
		{"role", "o_2", t0.Add(-time.Millisecond), true}, {"role", "o_2", t0, false}, {"role", "o_3", t0.Add(-time.Hour), false}, {"mode", "o_2", t0.Add(-time.Hour), false},
	} {
		if got, err := r.ActedSince(ctx, owner, c.action, c.target, c.since); err != nil || got != c.want {
			t.Errorf("%s of %s since %s: %v, %v", c.action, c.target, c.since, got, err)
		}
	}
	acts, err := r.ListActions(ctx)
	must(t, err)
	if len(acts) != 2 || acts[0].ID != "al_2" {
		t.Fatalf("log = %+v (newest first)", acts)
	}
}

// The open report of o_chi about c_1 is found only by the same person, kind,
// target and content.
func testOpenReportOfOnePerson(t *testing.T, r account.Repo) {
	t.Helper()
	id, err := r.OpenAccountReportOn(ctx, "o_chi", account.ReportCopy, "c_1", "Connect your wallet")
	must(t, err)
	if id != "rp_1" {
		t.Fatalf("open report about c_1 = %q", id)
	}
	_, err = r.OpenAccountReportOn(ctx, "o_chi", account.ReportAccount, "c_1", "Connect your wallet")
	wantNotFound(t, err) // another kind
	for _, by := range []kernel.OwnerID{"o_bao", ""} {
		_, err = r.OpenAccountReportOn(ctx, by, account.ReportCopy, "c_1", "Connect your wallet")
		wantNotFound(t, err) // another person, or a visitor
	}
	_, err = r.OpenAccountReportOn(ctx, "o_chi", account.ReportCopy, "c_1", "Something else")
	wantNotFound(t, err) // other content
}

// A closed report keeps who handled it, also when that is whom it is about.
func testClosedReportKeepsItsHandler(t *testing.T, r account.Repo) {
	t.Helper()
	must(t, r.CreateAccountReport(ctx, &account.Report{ID: "rp_own", Kind: account.ReportCopy, AccountID: "o_2", TargetRef: "c_own",
		Status: account.ReportOpen, CreatedAt: t0}))
	must(t, r.ClaimAccountReport(ctx, "rp_own", "o_2"))
	if ok, err := r.CloseAccountReport(ctx, "rp_own", account.ReportDismissed, "", t0); !ok || err != nil {
		t.Fatalf("close: %v %v", ok, err)
	}
	must(t, r.ClaimAccountReport(ctx, "rp_own", "o_admin"))
	if got, err := r.GetAccountReport(ctx, "rp_own"); err != nil || got.HandledBy != "o_2" {
		t.Fatalf("closed report = %+v, %v; want it still handled by o_2", got, err)
	}
}

func wantSeen(t *testing.T, got, want *account.Report) {
	t.Helper()
	if got.ReporterID != want.ReporterID {
		t.Fatalf("reported by %q, want %q", got.ReporterID, want.ReporterID)
	}
	if !got.ShownAt.Equal(want.ShownAt) || got.SeenVersion != want.SeenVersion {
		t.Fatalf("shown at %v, seen version %d; want %v, %d", got.ShownAt, got.SeenVersion, want.ShownAt, want.SeenVersion)
	}
}

// v0.1 owners without an account are found, so they get one.
func testOwnersWithoutAccount(t *testing.T, s Store) {
	must(t, s.Access().CreateOwner(ctx, ownerRecord("o_1")))
	list, err := s.Account().OwnersWithoutAccount(ctx)
	must(t, err)
	if len(list) != 1 || list[0].ID != "o_1" {
		t.Fatalf("owners without account = %+v", list)
	}
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_1", Role: account.RoleOwner, CreatedAt: t0}))
	if list, _ := s.Account().OwnersWithoutAccount(ctx); len(list) != 0 {
		t.Fatalf("still listed: %+v", list)
	}
	_, err = s.Account().GetAccount(ctx, kernel.OwnerID("o_none"))
	wantNotFound(t, err)
}

// InviteIndexes is the index each statement about an address's open
// invitations uses, by its file and name.
var InviteIndexes = map[[2]string]string{
	{"account.sql", "CloseInvitesTo"}:     "invites_open_email",
	{"sharing.sql", "CancelShareInvites"}: "share_invites_open_email",
}

func testInviteLinks(t *testing.T, s Store) {
	r := s.Account()
	must(t, r.CreateAccount(ctx, &account.Account{ID: owner, Role: account.RoleAdmin, CreatedAt: t0}))
	must(t, r.CreateAccount(ctx, &account.Account{ID: "first", Role: account.RoleMember, CreatedAt: t0}))
	l := account.InviteLink{ID: "il_1", InvitedBy: string(owner), People: 2, ExpiresAt: t0.Add(time.Hour).UnixMilli()}
	must(t, r.CreateInviteLink(ctx, l, "hash", t0))
	n, err := r.CountInvitesSince(ctx, owner, t0)
	must(t, err)
	if n != 2 {
		t.Fatal("places not counted")
	}
	a := s.Access()
	wantNotFound(t, a.UseInviteLink(ctx, "hash", "late", t0.Add(time.Hour)))
	wantNotFound(t, r.CheckInviteLink(ctx, "hash", t0.Add(time.Hour)))
	wantNotFound(t, r.CheckInviteLink(ctx, "another", t0))
	must(t, r.CheckInviteLink(ctx, "hash", t0))
	must(t, a.UseInviteLink(ctx, "hash", "first", t0))
	must(t, r.EndInviteLink(ctx, l.ID))
	wantNotFound(t, a.UseInviteLink(ctx, "hash", "second", t0))
	wantNotFound(t, r.CheckInviteLink(ctx, "hash", t0))
	links, err := r.InviteLinks(ctx)
	must(t, err)
	if len(links) != 1 || !links[0].Ended || links[0].Used != 1 || len(links[0].Joined) != 1 || links[0].Joined[0] != "first" {
		t.Fatalf("history: %+v", links)
	}
	remove := func(id kernel.OwnerID, role string) {
		_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: id, Role: role, Actor: id, Log: account.Action{ID: kernel.NewID("al"), At: t0}})
		must(t, err)
	}
	remove("first", account.RoleMember)
	links, err = r.InviteLinks(ctx)
	must(t, err)
	if len(links) != 1 || links[0].Used != 1 || len(links[0].Joined) != 0 {
		t.Fatal("deletion must erase the name without returning a place")
	}
	remove(owner, account.RoleAdmin)
	links, err = r.InviteLinks(ctx)
	must(t, err)
	if len(links) != 0 {
		t.Fatal("deleted admin still has links")
	}
}
