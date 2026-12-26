package sharing_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// adminCloses is an admin's Remove on a report about the artifact.
func (f *fixture) adminCloses(t *testing.T) {
	t.Helper()
	r := account.Report{AccountID: f.ana, TargetRef: f.artifact + "/1/" + string(f.bao)}
	batch := f.Bus.Batch()
	defer batch.Abort()
	must(t, f.Store.Account().InTx(ctx, func(repo account.Repo) error {
		return sharing.NewTakedowns(f.Store.Sharing(), f.Clock).RemoveReported(ctx, repo, r, batch)
	}))
	batch.Commit()
	down, err := f.Store.Sharing().ArtifactDown(ctx, f.ana, f.artifact)
	if !down && !kernel.Is(err, kernel.KindNotFound) { // a deleted one can't be asked
		t.Fatalf("it is not down: %v", err)
	}
}

func (f *fixture) reportsIt(t *testing.T, who kernel.OwnerID, why string, version int) {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
	must(t, err)
	must(t, f.Sharing.ReportOriginal(ctx, x, why, version))
}

// openReports are the reports an admin reads, opened by them.
func (f *fixture) openReports(t *testing.T, admin kernel.OwnerID) []account.ReportView {
	t.Helper()
	list, err := f.Accounts.Reports(ctx, admin)
	must(t, err)
	var out []account.ReportView
	for _, r := range list.Reports {
		if r.Status != account.ReportOpen {
			continue
		}
		v, err := f.Accounts.OpenReport(ctx, admin, r.ID)
		must(t, err)
		out = append(out, v)
	}
	return out
}

// A report keeps the version the person had open. When an admin takes the
// artifact down it opens for its owner only, nobody new gets in, and its owner
// reads why.
func TestAReportedArtifactIsTakenDown(t *testing.T) {
	f := setup(t)
	must(t, f.Accounts.SetRole(ctx, f.ana, f.chi, account.RoleAdmin))
	dan, _ := f.Person(t, "dan")
	f.come(t, f.bao, "@bao", librarydomain.RoleView)
	f.come(t, dan, "@dan", librarydomain.RoleEdit)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.publish(t, f.artifact)
	f.reportsIt(t, f.bao, "rude", 1)
	f.reportsIt(t, f.bao, "rude", 1) // the first answer was lost
	f.reportsIt(t, dan, "", 1)
	f.reportsIt(t, dan, "", 0)
	reports := f.openReports(t, f.chi)
	slices.SortFunc(reports, func(a, b account.ReportView) int { return strings.Compare(a.Snapshot, b.Snapshot) })
	if len(reports) != 3 {
		t.Fatalf("%d reports, want one of each person and version", len(reports))
	}
	if slices.ContainsFunc(reports, func(r account.ReportView) bool { return !r.Artifact }) {
		t.Error("the admin isn't told that it is an artifact, not a copy")
	}
	for i, r := range reports {
		if !strings.Contains(r.Snapshot, fmt.Sprintf("Version %d\n\n**bold**", 1+i/2)) || r.AccountID != string(f.ana) || r.CopyState != account.CopySame ||
			strings.Contains(r.Title, "Plan") {
			t.Errorf("report %d: %+v", i+1, r)
		}
	}
	wants(t, "a report closes nothing", f.reads(t, f.bao), librarydomain.RoleView)
	theirs, own := f.told(t, f.bao, eventlogdomain.EventSharedChanged), f.told(t, f.ana, sharingdomain.EventSharingChanged)
	for _, r := range reports {
		must(t, f.Accounts.ResolveReport(ctx, f.chi, r.ID, account.ReportResolveInput{Action: account.ReportRemoved}))
	}
	for name, who := range map[string]kernel.OwnerID{"Bao": f.bao, "Dan": dan} {
		wants(t, name, f.reads(t, who), "")
	}
	wants(t, "its owner", f.reads(t, f.ana), librarydomain.RoleOwner)
	wants(t, "the trace, once", f.lastWords(t, 2), []string{"agent version", "server taken_down"})
	if a, b := f.told(t, f.bao, eventlogdomain.EventSharedChanged)-theirs, f.told(t, f.ana, sharingdomain.EventSharingChanged)-own; a == 0 || b == 0 {
		t.Errorf("the apps of Bao (%d) and Ana (%d) did not hear of it", a, b)
	}
	if !f.sharing(t, f.ana).TakenDown {
		t.Error("its owner isn't told")
	}
	f.refused(t, "a link", f.chi, l.Address, kernel.KindNotFound, "")
	_, err := f.give(f.artifact, "@chi", librarydomain.RoleView)
	wantKind(t, err, kernel.KindConflict, "giving it")
	_, err = f.Sharing.MakeShareLink(ctx, f.ana, f.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})
	wantKind(t, err, kernel.KindConflict, "a new link")
}

// The report of a note never makes a version of what its owner is still
// writing, and an owner has nobody to report to.
func TestAReportOfANoteKeepsTheDraftOut(t *testing.T) {
	f := setup(t)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Trip", Body: "said"})
	must(t, err)
	note, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	f.artifact = note.ArtifactID
	f.come(t, f.bao, "@bao", librarydomain.RoleView)
	_, err = f.Library.SaveDraft(ctx, f.ana, library.DraftInput{ArtifactID: note.ArtifactID, Title: "Trip", Body: "still a secret", BaseVersion: 1, Live: true})
	must(t, err)
	must(t, f.Accounts.SetRole(ctx, f.ana, f.chi, account.RoleAdmin))
	f.reportsIt(t, f.bao, "rude", 0)
	if r := f.openReports(t, f.chi)[0]; !strings.Contains(r.Snapshot, "said") || strings.Contains(r.Snapshot, "secret") {
		t.Errorf("the admin reads %q", r.Snapshot)
	}
	if v, err := f.Library.LatestVersion(ctx, f.ana, note.ArtifactID); err != nil || v != 1 {
		t.Errorf("version %d %v: the report kept the draft", v, err)
	}
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.ana}, f.artifact, librarydomain.RoleOwner)
	must(t, err)
	wantKind(t, f.Sharing.ReportOriginal(ctx, x, "", 0), kernel.KindInvalid, "one's own")
	x, err = f.Library.Resolve(ctx, library.Caller{Account: f.bao}, f.artifact, librarydomain.RoleView)
	must(t, err)
	wantKind(t, f.Sharing.ReportOriginal(ctx, x, "", 7), kernel.KindInvalid, "a version that never was")
	wantKind(t, f.Sharing.ReportOriginal(ctx, x, strings.Repeat("x", 5000), 0), kernel.KindInvalid, "a long reason")
}

// A page, a copy or a link an admin takes down, or opens again, has its line in
// the trace. While another report still holds it down it did not open.
func TestWhatAnAdminTakesDownIsInTheTrace(t *testing.T) {
	f := setup(t)
	host, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	page, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	link := f.opening(t, sharing.ShareLinkInput{})
	byID, err := f.Sharing.ReportShareLink(ctx, link.Address)
	must(t, err)
	for url, subject := range map[string]string{page.Link: page.ID, page.Link[:strings.Index(page.Link, "/p/")] + byID: link.ID} {
		var ids []string
		for range 2 {
			r, err := f.Legal.Report(ctx, legal.ReportInput{URL: url, Reason: legal.ReasonPhishing, Name: "Mallory", Email: "m@example.com", Details: "asks for passwords"})
			must(t, err)
			ids = append(ids, r.ID)
		}
		n := len(f.words(t, f.Sharing, f.artifact))
		for _, action := range []string{legal.ActionDisable, legal.ActionRestore} {
			for _, id := range ids {
				_, err := f.Legal.Decide(ctx, id, legal.DecideReportInput{Action: action})
				must(t, err)
			}
		}
		wants(t, "the lines about "+url, f.words(t, f.Sharing, f.artifact)[n:], []string{"server taken_down", "server takedown_ended"})
		x, err := f.Sharing.Trace(ctx, library.Caller{Account: f.ana}, f.artifact, 0, 1)
		must(t, err)
		if x.Lines[0].SubjectID != subject {
			t.Errorf("the line is about %q, want %q", x.Lines[0].SubjectID, subject)
		}
	}
}

// A copy an admin removes after its recipient reported it has a line too.
func TestAReportedCopyThatIsRemovedIsInTheTrace(t *testing.T) {
	f := setup(t)
	must(t, f.Accounts.SetRole(ctx, f.ana, f.chi, account.RoleAdmin))
	sent := f.send(t, "@bao")
	it := f.shared(t, f.bao)[0]
	must(t, f.Sharing.ReportShared(ctx, f.bao, it.ID, "rude", 0))
	must(t, f.Accounts.ResolveReport(ctx, f.chi, f.openReports(t, f.chi)[0].ID, account.ReportResolveInput{Action: account.ReportRemoved}))
	wants(t, "the trace", f.lastWords(t, 2), []string{"person copy_sent", "server taken_down"})
	x, err := f.Sharing.Trace(ctx, library.Caller{Account: f.ana}, f.artifact, 0, 1)
	must(t, err)
	if x.Lines[0].SubjectID != sent.ID {
		t.Errorf("the line: %+v", x.Lines[0])
	}
	if n := f.told(t, f.bao, eventlogdomain.EventSharedChanged); n == 0 {
		t.Error("Bao's apps still show the copy")
	}
}

func (l *ledger) adminsDo(t *testing.T) {
	t.Helper()
	dan, _ := l.Person(t, "dan")
	must(t, l.Accounts.SetRole(ctx, l.ana, l.chi, account.RoleAdmin))
	l.come(t, dan, "@dan", librarydomain.RoleView)
	l.step(t, "person role_changed", func() error {
		_, err := l.trySet(string(dan), sharing.PersonSet{Role: librarydomain.RoleEdit})
		return err
	})
	link := l.opening(t, sharing.ShareLinkInput{})
	path, err := l.Sharing.ReportShareLink(ctx, link.Address)
	must(t, err)
	l.step(t, "server takedown_ended", func() error { return l.Sharing.TraceTakedown(ctx, path, false) })
	l.reportsIt(t, dan, "rude", 0)
	report := l.openReports(t, l.chi)[0].ID
	// The artifact, and its copy by link that is still open.
	l.step(t, "server taken_down, server taken_down", func() error {
		return l.Accounts.ResolveReport(ctx, l.chi, report, account.ReportResolveInput{Action: account.ReportRemoved})
	})
	eve, _ := l.Person(t, "eve")
	must(t, l.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: l.ana, ArtifactID: l.artifact, Person: eve,
		Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: l.Clock.Now()}))
	l.step(t, "person person_removed", func() error {
		_, err := l.trySet(string(eve), sharing.PersonSet{Removed: true})
		return err
	})
}
