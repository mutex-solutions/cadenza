package sharing_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An admin taking a public link down tells the account it belongs to, and
// their copy reads "taken down" until the admin restores it.
func TestATakenDownLinkTellsItsAccountAndShowsOnTheCopy(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	rep, err := f.Legal.Report(ctx, legal.ReportInput{URL: sent.Link, Reason: legal.ReasonPhishing, Name: "Mallory",
		Email: "m@example.com", Details: "asks for passwords"})
	must(t, err)
	state := func() string {
		t.Helper()
		list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
		must(t, err)
		return list.Copies[0].State
	}
	if got := state(); got != sharingdomain.CopyPublic {
		t.Fatalf("a reported link is still up until an admin decides: %q", got)
	}
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionDisable})
	must(t, err)
	if got := state(); got != sharingdomain.CopyTakenDown {
		t.Fatalf("state = %q", got)
	}

	events, err := f.Store.Events().ListEventsAfter(ctx, 0, 1000)
	must(t, err)
	var down []eventlogdomain.Event
	for _, ev := range events {
		if ev.Kind == eventlogdomain.EventCopyTakenDown {
			down = append(down, ev)
		}
	}
	if len(down) != 1 || down[0].Owner != f.ana || down[0].ThreadID != f.artifact {
		t.Fatalf("events = %+v", down)
	}
	info, err := f.Sharing.DescribeTakenDown(ctx, f.ana, down[0].RefID)
	must(t, err)
	if info.ThreadID != f.artifact || info.Title == "" {
		t.Fatalf("info = %+v", info)
	}
	_, err = f.Sharing.DescribeTakenDown(ctx, f.bao, down[0].RefID)
	wantKind(t, err, kernel.KindNotFound, "someone else's takedown")

	_, err = f.Notify.Register(ctx, f.ana, "", notify.DeviceInput{Provider: "webpush",
		Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`), Name: "Laptop"})
	must(t, err)
	must(t, f.Notify.Handle(ctx, down[0]))
	var told int
	for _, m := range f.Push.Messages() {
		if m.Kind == notifydomain.KindTakedown && m.URL == "/a/"+f.artifact {
			told++
		}
	}
	if told != 1 {
		t.Fatalf("notifications = %+v", f.Push.Messages())
	}

	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if got := state(); got != sharingdomain.CopyPublic {
		t.Fatalf("restored: state = %q", got)
	}
}

// The link of a page that was taken down resolves as not found, without its
// title, until the admin restores it.
func TestATakenDownLinkResolvesToNothing(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	rep, err := f.Legal.Report(ctx, legal.ReportInput{URL: sent.Link, Reason: legal.ReasonPhishing, Name: "Mallory",
		Email: "m@example.com", Details: "asks for passwords"})
	must(t, err)
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionDisable})
	must(t, err)
	if got, err := f.Links.Resolve(ctx, "", sent.Link); err != nil || got.State != linksdomain.LinkNotFound || got.Title != "" {
		t.Fatalf("the link resolves to %+v, %v", got, err)
	}
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if got, err := f.Links.Resolve(ctx, "", sent.Link); err != nil || got.State != linksdomain.LinkReadOnly || got.Title == "" {
		t.Fatalf("restored: the link resolves to %+v, %v", got, err)
	}
}

// Nothing to tell when the reported address names no copy.
func TestTellTakenDownNeedsACopy(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/", "/p", "/p/" + strings.Repeat("0", 32)} {
		if _, err := f.Sharing.TellTakenDown(ctx, path); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%q: %v", path, err)
		}
	}
}

// An admin doesn't decide a report about their own public page while another
// admin can. A server with one admin has nobody else, so they still do.
func TestAnAdminDoesNotDecideAboutTheirOwnPage(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	rep, err := f.Legal.Report(ctx, legal.ReportInput{URL: sent.Link, Reason: legal.ReasonPhishing, Name: "Mallory",
		Email: "m@example.com", Details: "asks for passwords"})
	must(t, err)
	reject := legal.DecideReportInput{Action: legal.ActionReject}

	other, _ := f.Member(t, "second-admin@acme.dev", account.RoleAdmin)
	_, err = f.Legal.DecideAs(ctx, f.ana, rep.ID, reject)
	wantKind(t, err, kernel.KindForbidden, "a report about the admin's own page, with another admin there")
	if list, err := f.Legal.List(ctx); err != nil || list.Reports[0].Status != legal.ReportReceived {
		t.Fatalf("the refused decision changed the report: %+v, %v", list, err)
	}
	must(t, f.Accounts.Suspend(ctx, f.ana, other, account.SuspendInput{Suspended: true, Reason: "test"}))
	if _, err = f.Legal.DecideAs(ctx, f.ana, rep.ID, reject); err != nil {
		t.Fatalf("the only admin who can act: %v", err)
	}
}

// Somebody else's page is any admin's to decide.
func TestAnAdminDecidesAboutAnotherAccountsPage(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	rep, err := f.Legal.Report(ctx, legal.ReportInput{URL: sent.Link, Reason: legal.ReasonPhishing, Name: "Mallory",
		Email: "m@example.com", Details: "asks for passwords"})
	must(t, err)
	other, _ := f.Member(t, "second-admin@acme.dev", account.RoleAdmin)
	if _, err = f.Legal.DecideAs(ctx, other, rep.ID, legal.DecideReportInput{Action: legal.ActionDisable}); err != nil {
		t.Fatal(err)
	}
}

// A copy sent to a person and taken down by an admin is gone for that
// person too: from Shared with you, as a copy to open and as files, until
// the admin restores it.
func TestATakenDownCopyIsGoneForThePersonItWasSentTo(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	link := f.shared(t, f.bao)[0].Link
	if _, err := f.Sharing.SharedCopy(ctx, f.bao, id); err != nil || link == "" {
		t.Fatalf("before: %v, link %q", err, link)
	}
	rep, err := f.Legal.Report(ctx, legal.ReportInput{URL: link, Reason: legal.ReasonPhishing, Name: "Bao",
		Email: "bao@example.com", Details: "asks for passwords"})
	must(t, err)
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionDisable})
	must(t, err)

	_, err = f.Sharing.SharedCopy(ctx, f.bao, id)
	wantKind(t, err, kernel.KindNotFound, "opening the copy")
	_, err = f.Sharing.SharedFile(ctx, f.bao, id, f.file.SHA256)
	wantKind(t, err, kernel.KindNotFound, "a file of the copy")
	_, err = f.Sharing.SharedTitle(ctx, f.bao, id)
	wantKind(t, err, kernel.KindNotFound, "the copy's title")
	if items := f.shared(t, f.bao); len(items) != 0 {
		t.Fatalf("Shared with you still lists %+v", items)
	}

	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if _, err := f.Sharing.SharedCopy(ctx, f.bao, id); err != nil || len(f.shared(t, f.bao)) != 1 {
		t.Fatalf("restored: %v, %+v", err, f.shared(t, f.bao))
	}
}
