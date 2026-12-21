package main

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Seeds the default world into a throwaway server in this process, through
// the real API and CLI, and checks the counts through the API. It starts a
// real server, so it runs only with CADENZA_MOCKDATA_E2E=1:
//
//	CADENZA_MOCKDATA_E2E=1 go test ./tools/mockdata -run TestSeedDefaultWorld -v
func TestSeedDefaultWorld(t *testing.T) {
	if os.Getenv("CADENZA_MOCKDATA_E2E") != "1" {
		t.Skip("starts a real server: set CADENZA_MOCKDATA_E2E=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	w, err := loadWorld("default")
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	srv, err := startThrowaway(ctx, serveOptions{Dir: t.TempDir(), Log: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.close()
	res, err := seed(ctx, w, seedOptions{Server: srv.URL, Work: srv.Dir, Mail: srv.mail, Log: &log})
	if err != nil {
		t.Fatalf("seed: %v\n%s", err, log.String())
	}
	if len(res.Skipped) > 0 {
		t.Errorf("skipped: %v", res.Skipped)
	}
	owner := newAPI(srv.URL, "")
	var login spec.LoginOutput
	if err := owner.do(ctx, request{"POST", "/auth/login", spec.LoginInput{Password: res.Password}}, &login); err != nil {
		t.Fatal(err)
	}
	owner.token = login.Token
	checkDefaultCounts(ctx, t, owner, w)
	checkQuestionsAndReports(ctx, t, owner, res)
}

// The open, answered and reviewed questions, and both kinds of report.
func checkQuestionsAndReports(ctx context.Context, t *testing.T, owner *api, res *Result) {
	t.Helper()
	status := func(art, q string) string {
		var v spec.ThreadView
		must(t, owner.do(ctx, request{"GET", "/threads/" + res.Artifacts[art], nil}, &v))
		for _, x := range v.Questions {
			if x.ID == res.Questions[q] {
				return x.Status
			}
		}
		return "missing"
	}
	for _, c := range []struct{ art, q, want string }{
		{"a1", "a1", spec.QuestionOpen}, {"c1", "c1", spec.QuestionAnswered},
		{"a2", "a2.review", spec.QuestionOpen}, {"a4", "a4.review", spec.QuestionAnswered},
	} {
		if got := status(c.art, c.q); got != c.want {
			t.Errorf("%s question %s is %s, want %s", c.art, c.q, got, c.want)
		}
	}
	var legal spec.ReportList
	must(t, owner.do(ctx, request{"GET", "/reports", nil}, &legal))
	var abuse spec.AccountReportList
	must(t, owner.do(ctx, request{"GET", "/admin/reports", nil}, &abuse))
	if len(legal.Reports) != 1 || len(abuse.Reports) != 1 {
		t.Errorf("%d reports and %d account reports, want 1 and 1", len(legal.Reports), len(abuse.Reports))
	}
}

func checkDefaultCounts(ctx context.Context, t *testing.T, owner *api, w *World) {
	t.Helper()
	var lib spec.LibraryPage
	if err := owner.do(ctx, request{"GET", "/library?archived=true&limit=100", nil}, &lib); err != nil {
		t.Fatal(err)
	}
	wantArts := len(w.Artifacts) + len(w.Uploads) + len(w.Canvases)
	if lib.Counts == nil || lib.Counts.Total < wantArts-1 { // the archived one may be left out
		t.Errorf("library counts %+v, want about %d artifacts", lib.Counts, wantArts)
	}
	if lib.Counts != nil && (lib.Counts.Starred != 2 || lib.Counts.NeedsYou == 0) {
		t.Errorf("starred %d (want 2), needs you %d", lib.Counts.Starred, lib.Counts.NeedsYou)
	}
	groups := map[string]bool{}
	for _, g := range lib.Counts.Clients {
		groups[g.Name] = true
	}
	for _, name := range []string{"Firefox on Linux", "Chrome on macOS", "Pixel 9 (Cadenza app)", "vm0"} {
		if !groups[name] {
			t.Errorf("the library has no group for %s: %+v", name, lib.Counts.Clients)
		}
	}
	checkRequestsAndShares(ctx, t, owner, w)
	checkAccountsAndDevices(ctx, t, owner, w)
}

func checkRequestsAndShares(ctx context.Context, t *testing.T, owner *api, w *World) {
	t.Helper()
	var machines spec.MachineList
	must(t, owner.do(ctx, request{"GET", "/machines", nil}, &machines))
	if len(machines.Machines) != len(w.Machines) {
		t.Errorf("%d machines, want %d", len(machines.Machines), len(w.Machines))
	}
	var reqs spec.AccessRequestList
	must(t, owner.do(ctx, request{"GET", "/access-requests", nil}, &reqs))
	if len(reqs.Requests) < 2 {
		t.Errorf("%d access requests waiting, want 2", len(reqs.Requests))
	}
	var pubs spec.PublishRequestList
	must(t, owner.do(ctx, request{"GET", "/publish-requests", nil}, &pubs))
	if len(pubs.Requests) < 2 {
		t.Errorf("%d publish requests waiting, want 2", len(pubs.Requests))
	}
	var shared spec.SharedList
	must(t, owner.do(ctx, request{"GET", "/shared", nil}, &shared))
	kept := 0
	for _, r := range w.Received {
		if r.Decision != "decline" && r.Decision != "block" {
			kept++
		}
	}
	if len(shared.Items) != kept {
		t.Errorf("%d shared with you, want %d", len(shared.Items), kept)
	}
}

func checkAccountsAndDevices(ctx context.Context, t *testing.T, owner *api, w *World) {
	t.Helper()
	var accounts spec.AccountList
	must(t, owner.do(ctx, request{"GET", "/accounts", nil}, &accounts))
	if len(accounts.Accounts) != len(w.Members)+1 {
		t.Errorf("%d accounts, want %d", len(accounts.Accounts), len(w.Members)+1)
	}
	var hosts spec.ShareHostList
	must(t, owner.do(ctx, request{"GET", "/share-hosts", nil}, &hosts))
	// The owner's two copies, and the agent's own work it may publish at once.
	if len(hosts.Hosts) != 1 || len(hosts.Hosts[0].Copies) != 3 {
		t.Errorf("share hosts %+v, want one with 3 copies", hosts)
	}
	var log spec.NotificationLog
	must(t, owner.do(ctx, request{"GET", "/notifications", nil}, &log))
	if len(log.Items) == 0 {
		t.Error("the notification log is empty")
	}
	var devices spec.DeviceList
	must(t, owner.do(ctx, request{"GET", "/devices", nil}, &devices))
	if len(devices.Devices) != len(w.Devices) {
		t.Errorf("%d devices, want %d", len(devices.Devices), len(w.Devices))
	}
	var signedIn spec.SigninDeviceList
	must(t, owner.do(ctx, request{"GET", "/auth/devices", nil}, &signedIn))
	names := map[string]bool{"Firefox on Linux": true}
	for _, u := range w.Uploads {
		names[u.Client] = true
	}
	for _, c := range w.Canvases {
		names[c.Client] = true
	}
	for _, d := range signedIn.Devices {
		if !names[d.Name] {
			t.Errorf("a sign-in is listed as %q, want the browser's name or a world client", d.Name)
		}
	}
	if len(signedIn.Devices) == 0 {
		t.Error("no sign-in is listed")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
