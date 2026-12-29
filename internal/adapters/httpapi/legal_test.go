package httpapi_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func phishing() spec.ReportInput {
	return spec.ReportInput{URL: "https://cadenza.test/p/abc", Reason: spec.ReasonPhishing, Name: "Ana",
		Email: "ana@example.com", Details: "asks for bank passwords"}
}

func TestReportMustNameExistingContent(t *testing.T) {
	h := newHarness(t)
	for _, path := range []string{"/p/missing", "/nope"} {
		in := phishing()
		in.URL = "https://cadenza.test" + path
		if code, _ := h.call(t, "POST", "/api/v1/reports", "", in, nil); code != 400 {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// Signed out, a private link looks the same whether it exists or not, also to
// somebody who reports it and then answers the report.
func TestReportsDontTellWhetherAPrivateLinkExists(t *testing.T) {
	h := newHarness(t)
	id, _ := h.Public(t)
	c, err := sharing.NewCopy(id, "person", sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, testkit.Start)
	if err != nil {
		t.Fatal(err)
	}
	c.Slug = "abc"
	if err := h.Store.Sharing().CreateCopy(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	ask := func(path string) (answers [2]string) {
		in := phishing()
		in.URL = "https://cadenza.test" + path
		var rep spec.ReportOutput
		h.mustCall(t, "POST", "/api/v1/reports", "", in, &rep)
		code, body := h.call(t, "POST", "/api/v1/reports/"+rep.ID+"/counter", "", spec.CounterInput{}, nil)
		return [2]string{rep.Status, fmt.Sprint(code, strings.ReplaceAll(fmt.Sprint(body), rep.ID, "rp"))}
	}
	live := ask("/s/abc")
	for _, path := range []string{"/s/missing", "/s/abc/files/missing", "/s/abc/other"} {
		if got := ask(path); got != live {
			t.Errorf("%s answers %q, a live link %q", path, got, live)
		}
	}
}

func TestAnyoneReportsAndOnlyTheOwnerDecides(t *testing.T) {
	h := newHarness(t)
	id, owner := h.Public(t)
	c, err := sharing.NewCopy(id, "public", sharing.CopyContent{Title: "Plan", Summary: "Log in here", Version: 3}, sharing.CopyOrigin{}, testkit.Start)
	if err != nil {
		t.Fatal(err)
	}
	c.Slug = "abc"
	if err := h.Store.Sharing().CreateCopy(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	agent, _ := h.Session(t, h.Machine(t, "vm0"), "a1")
	var rep spec.ReportOutput
	in := phishing()
	in.Version = 2
	h.mustCall(t, "POST", "/api/v1/reports", "", in, &rep)
	if rep.Status != spec.ReportReceived {
		t.Fatalf("report = %+v", rep)
	}
	refuseWithoutOwner(t, h, rep.ID, agent)
	var list spec.ReportList
	h.mustCall(t, "GET", "/api/v1/reports", owner, nil, &list)
	if len(list.Reports) != 1 || list.Reports[0].Path != "/p/abc" || list.Reports[0].Email != "ana@example.com" {
		t.Fatalf("list = %+v", list)
	}
	want := spec.ShownPage{Title: "Plan", Summary: "Log in here", Version: 3, At: kernel.Millis(testkit.Start), SeenVersion: 2}
	if got := list.Reports[0].Shown; got == nil || *got != want {
		t.Fatalf("shown = %+v, want %+v", got, want)
	}
	var one spec.Report
	h.mustCall(t, "GET", "/api/v1/reports/"+rep.ID, owner, nil, &one)
	if one.Shown == nil || *one.Shown != want || one.Email != "ana@example.com" {
		t.Fatalf("one report = %+v", one)
	}
	takeDownAndCounter(t, h, rep.ID, owner)
}

// refuseWithoutOwner checks nobody but the owner lists or decides reports.
func refuseWithoutOwner(t *testing.T, h *harness, id, agent string) {
	t.Helper()
	for _, token := range []string{"", agent} {
		if code, _ := h.call(t, "GET", "/api/v1/reports", token, nil, nil); code != 401 && code != 403 {
			t.Errorf("list without the owner (%q): %d", token, code)
		}
		if code, _ := h.call(t, "POST", "/api/v1/reports/"+id+"/decide", token, spec.DecideReportInput{Action: spec.ActionDisable}, nil); code != 401 && code != 403 {
			t.Errorf("decide without the owner (%q): %d", token, code)
		}
	}
}

// takeDownAndCounter disables report id's content, counters it, and checks
// it can't come back before the waiting period ends.
func takeDownAndCounter(t *testing.T, h *harness, id, owner string) {
	t.Helper()
	rep := spec.ReportOutput{ID: id}
	var decided spec.Report
	h.mustCall(t, "POST", "/api/v1/reports/"+rep.ID+"/decide", owner, spec.DecideReportInput{Action: spec.ActionDisable, Note: "phishing kit"}, &decided)
	if decided.Status != spec.ReportDisabled || decided.Note != "phishing kit" {
		t.Fatalf("decided = %+v", decided)
	}
	if _, down := h.Legal.Disabled("/p/abc"); !down {
		t.Fatal("the content is not down")
	}
	var counter spec.CounterOutput
	h.mustCall(t, "POST", "/api/v1/reports/"+rep.ID+"/counter", "", spec.CounterInput{Name: "Bo", Email: "bo@example.com",
		Address: "1 Road", Details: "it is a login demo", GoodFaithMistake: true, ConsentJurisdiction: true, Signature: "Bo"}, &counter)
	if counter.Status != spec.ReportCountered || counter.RestoreAfter <= kernel.Millis(testkit.Start) {
		t.Fatalf("counter = %+v", counter)
	}
	code, e := h.call(t, "POST", "/api/v1/reports/"+rep.ID+"/decide", owner, spec.DecideReportInput{Action: spec.ActionRestore}, nil)
	if code != 409 || e.Fix == "" {
		t.Fatalf("early restore: %d %+v", code, e)
	}
}

func TestReportFormRefusesOtherServersAndBadInput(t *testing.T) {
	h := newHarness(t)
	in := phishing()
	in.URL = "https://elsewhere.example/p/abc"
	if code, e := h.call(t, "POST", "/api/v1/reports", "", in, nil); code != 400 || e.Fix == "" {
		t.Fatalf("other server: %d %+v", code, e)
	}
	if code, _ := h.call(t, "POST", "/api/v1/reports/"+kernel.NewID("rp")+"/counter", "", spec.CounterInput{}, nil); code != 404 {
		t.Fatalf("counter to nothing: %d", code)
	}
}

func TestReportsAreRateLimited(t *testing.T) {
	h := newHarness(t)
	in := phishing()
	in.Reason = "nope"
	last := 0
	for range 10 {
		last, _ = h.call(t, "POST", "/api/v1/reports", "", in, nil)
	}
	if last != 429 {
		t.Fatalf("the 10th report in a minute: %d", last)
	}
}

func TestSetupNeedsTheCurrentTermsWhenTheServerHasThem(t *testing.T) {
	e := testkit.New(t)
	svc, err := legal.NewService(context.Background(), legal.Deps{Store: e.Store.Legal(), Clock: e.Clock,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Hosts: []string{"cadenza.test"}, TermsVersion: "2026-12"})
	if err != nil {
		t.Fatal(err)
	}
	links := spec.Legal{TermsURL: "https://example.com/terms", TermsVersion: "2026-12", SupportURL: "mailto:help@example.com"}
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Legal: svc, LegalLinks: links,
		Files: e.Files, Catalog: e.Catalog, Notify: e.Notify, Permission: e.Permission, Events: e.Store.Events(), Bus: e.Bus,
		Clock: kernel.SystemClock{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test"}))
	t.Cleanup(srv.Close)
	h := &harness{Env: e, srv: srv}
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if v.Legal != links {
		t.Fatalf("version legal = %+v", v.Legal)
	}
	for _, accepted := range []string{"", "2026-01"} {
		code, e := h.call(t, "POST", "/api/v1/auth/setup", "", spec.SetupInput{Password: "correct horse battery", AcceptTerms: accepted}, nil)
		if code != 400 || e.Fix == "" {
			t.Fatalf("setup accepting %q: %d %+v", accepted, code, e)
		}
	}
	h.mustCall(t, "POST", "/api/v1/auth/setup", "", spec.SetupInput{Password: "correct horse battery", AcceptTerms: "2026-12"}, nil)
	if got, _, _ := svc.AcceptedTerms(context.Background(), legal.OwnerSubject); got != "2026-12" {
		t.Fatalf("accepted terms = %q", got)
	}
}

// A report about an admin's own page is decided by another admin.
func TestAnAdminDoesNotDecideAboutTheirOwnPage(t *testing.T) {
	h := newHarness(t)
	id, owner := h.Public(t)
	c, err := sharing.NewCopy(id, "public", sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, testkit.Start)
	if err != nil {
		t.Fatal(err)
	}
	c.Slug = "abc"
	if err := h.Store.Sharing().CreateCopy(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	var rep spec.ReportOutput
	h.mustCall(t, "POST", "/api/v1/reports", "", phishing(), &rep)
	_, admin := h.Member(t, "mai@acme.dev", account.RoleAdmin)
	decide := "/api/v1/reports/" + rep.ID + "/decide"
	if code, e := h.call(t, "POST", decide, owner, spec.DecideReportInput{Action: spec.ActionReject}, nil); code != 403 || e.Fix == "" {
		t.Fatalf("the page's own admin decided: %d %+v", code, e)
	}
	h.mustCall(t, "POST", decide, admin, spec.DecideReportInput{Action: spec.ActionDisable}, nil)
}

// A decision can arrive while its sender is still an admin and be read after
// they no longer are: what counts is the account when the report is decided.
func TestAFormerAdminReadsAndDecidesNoReport(t *testing.T) {
	h := newHarness(t)
	id, owner := h.Public(t)
	c, err := sharing.NewCopy(id, "public", sharing.CopyContent{Title: "Plan", Version: 1}, sharing.CopyOrigin{}, testkit.Start)
	if err != nil {
		t.Fatal(err)
	}
	c.Slug = "abc"
	if err := h.Store.Sharing().CreateCopy(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	var rep spec.ReportOutput
	h.mustCall(t, "POST", "/api/v1/reports", "", phishing(), &rep)
	admin, _ := h.Member(t, "mai@acme.dev", account.RoleAdmin)
	if err := h.Accounts.SetRole(t.Context(), id, admin, account.RoleMember); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Legal.DecideAs(t.Context(), admin, rep.ID, legal.DecideReportInput{Action: legal.ActionDisable}); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a former admin decided: %v", err)
	}
	suspended, _ := h.Member(t, "duc@acme.dev", account.RoleAdmin)
	if list, err := h.Legal.ListAs(t.Context(), suspended, legal.ReportsQuery{}); err != nil || len(list.Reports) != 1 {
		t.Fatalf("an admin's list: %+v %v", list, err)
	}
	if err := h.Accounts.Suspend(t.Context(), id, suspended, account.SuspendInput{Suspended: true}); err != nil {
		t.Fatal(err)
	}
	for who, account := range map[string]kernel.OwnerID{"a former admin": admin, "a suspended admin": suspended} {
		if _, err := h.Legal.ListAs(t.Context(), account, legal.ReportsQuery{}); !kernel.Is(err, kernel.KindForbidden) {
			t.Errorf("%s listed the reports: %v", who, err)
		}
		if _, err := h.Legal.ViewAs(t.Context(), account, rep.ID); !kernel.Is(err, kernel.KindForbidden) {
			t.Errorf("%s read a report: %v", who, err)
		}
		if err := h.Sharing.RemovePublic(t.Context(), account, "abc"); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s removed a page: %v", who, err)
		}
	}
	h.mustCall(t, "POST", "/api/v1/reports/"+rep.ID+"/decide", owner, spec.DecideReportInput{Action: spec.ActionDisable}, nil)
}

// Old undecided reports stay in reach however many came after them, page by
// page, also for a caller that knows no pages.
func TestReportsComeInPagesUndecidedFirst(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	add := func(minute int, status string) string {
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/s/x", Name: "Ana", Email: "ana@example.com",
			Details: "d", Status: status, CreatedAt: testkit.Start.Add(time.Duration(minute) * time.Minute)}
		must(t, h.Store.Legal().CreateReport(t.Context(), r))
		return r.ID
	}
	first := add(0, legal.ReportReceived)
	for i := range 3 {
		add(i+1, legal.ReportRejected)
	}
	second := add(9, legal.ReportReceived)
	var all, page, rest spec.ReportList
	h.mustCall(t, "GET", "/api/v1/reports", owner, nil, &all)
	if len(all.Reports) != 5 || all.Reports[0].ID != second || all.Reports[1].ID != first || all.Next != "" || all.Pending != 2 || all.Decided != 3 {
		t.Fatalf("all = %+v", all)
	}
	h.mustCall(t, "GET", "/api/v1/reports?limit=1", owner, nil, &page)
	if len(page.Reports) != 1 || page.Reports[0].ID != second || page.Next == "" {
		t.Fatalf("the first page = %+v", page)
	}
	h.mustCall(t, "GET", "/api/v1/reports?limit=4&cursor="+page.Next, owner, nil, &rest)
	if len(rest.Reports) != 4 || rest.Reports[0].ID != first || rest.Next != "" {
		t.Fatalf("the rest = %+v", rest)
	}
}

func TestReportsRefuseABadPage(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	for _, bad := range []string{"limit=x", "limit=501", "cursor=zz"} {
		if code, _ := h.call(t, "GET", "/api/v1/reports?"+bad, owner, nil, nil); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
}
