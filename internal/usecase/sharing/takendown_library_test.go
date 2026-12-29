package sharing_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// takeDown reports link and has an admin take it down.
func (f *fixture) takeDown(t *testing.T, link string) legal.ReportOutput {
	t.Helper()
	rep, err := f.Legal.Report(ctx, legal.ReportInput{URL: link, Reason: legal.ReasonPhishing, Name: "Bao",
		Email: "bao@example.com", Details: "asks for passwords"})
	must(t, err)
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionDisable})
	must(t, err)
	return rep
}

// A copy an admin took down leaves the library of the person it was sent to:
// the list, its search and its counts, until the admin restores it.
func TestATakenDownCopyLeavesTheRecipientsLibrary(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	rows := func(q library.Query) int {
		t.Helper()
		page, err := f.Library.Library(ctx, f.bao, q)
		must(t, err)
		return len(page.Items)
	}
	total := func() int {
		t.Helper()
		page, err := f.Library.Library(ctx, f.bao, library.Query{})
		must(t, err)
		return page.Counts.Total
	}
	if rows(library.Query{}) != 1 || rows(library.Query{Q: "Plan"}) != 1 || total() != 1 {
		t.Fatal("before: the accepted copy is in the library")
	}
	rep := f.takeDown(t, f.shared(t, f.bao)[0].Link)
	if n := rows(library.Query{}); n != 0 {
		t.Errorf("the library still lists the copy: %d rows", n)
	}
	if n := rows(library.Query{Q: "Plan"}); n != 0 {
		t.Errorf("search still finds the copy by its title: %d rows", n)
	}
	if n := total(); n != 0 {
		t.Errorf("the library still counts it: %d", n)
	}
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if rows(library.Query{}) != 1 {
		t.Error("restored: the copy is back in the library")
	}
}

// The library drops a suspended sender's copies as Shared with you does, and
// lists them again when the suspension ends.
func TestASuspendedSendersCopyLeavesTheRecipientsLibrary(t *testing.T) {
	f := setup(t)
	now := f.Clock.Now()
	c, err := sharing.NewCopy(f.bao, sharingdomain.AudiencePerson, sharing.CopyContent{Title: "From Bao", Kind: "post", Version: 1},
		sharing.CopyOrigin{Version: 1}, now)
	must(t, err)
	must(t, f.Store.Sharing().CreateCopy(ctx, c))
	must(t, f.Store.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, f.ana, sharingdomain.Accept, false, now)))
	total := func() int {
		t.Helper()
		page, err := f.Library.Library(ctx, f.ana, library.Query{Q: "Bao"})
		must(t, err)
		return len(page.Items)
	}
	if n := total(); n != 1 {
		t.Fatalf("before: %d shared rows", n)
	}
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{Suspended: true, Reason: "spam"}))
	if n := total(); n != 0 {
		t.Errorf("suspended: the library still lists %d of the sender's copies", n)
	}
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{}))
	if n := total(); n != 1 {
		t.Errorf("the suspension ended: %d shared rows", n)
	}
}

// A takedown and its undoing each tell the apps of the person the copy was
// sent to, so a page that still shows it is read again. Neither says that the
// sender took it back, and neither notifies.
func TestATakedownTellsThePersonWhoHasTheCopyOpen(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	told := func(kind string) (n int) {
		t.Helper()
		events, err := f.Store.Events().ListEventsAfter(ctx, 0, 1000)
		must(t, err)
		for _, ev := range events {
			if ev.Owner == f.bao && ev.Kind == kind && ev.RefID == id {
				n++
			}
		}
		return n
	}
	rep := f.takeDown(t, f.shared(t, f.bao)[0].Link)
	if n := told(sharingdomain.EventSharedChanged); n != 1 {
		t.Fatalf("taken down: told %d times, want once", n)
	}
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if n := told(sharingdomain.EventSharedChanged); n != 2 {
		t.Fatalf("restored: told %d times in all, want twice", n)
	}
	if n := told(sharingdomain.EventCopyTakenBack); n != 0 {
		t.Fatal("a takedown said that the sender took the copy back")
	}
}

// A takedown and its undoing each have the owner's open windows read the page
// again, as switching it off does.
func TestATakedownHasTheOwnersWindowsReadThePageAgain(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	told := func() (n int) {
		t.Helper()
		events, err := f.Store.Events().ListEventsAfter(ctx, 0, 1000)
		must(t, err)
		for _, ev := range events {
			if ev.Owner == f.ana && ev.Kind == sharingdomain.EventCopyChanged && ev.ThreadID == f.artifact && ev.RefID == sent.ID {
				n++
			}
		}
		return n
	}
	before := told()
	rep := f.takeDown(t, sent.Link)
	if n := told() - before; n != 1 {
		t.Errorf("taken down: told %d times, want once", n)
	}
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if n := told() - before; n != 2 {
		t.Errorf("restored: told %d times in all, want twice", n)
	}
}

// Nobody is told when the reported address names no copy.
func TestTellReadersNeedsACopy(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/", "/s", "/s/" + strings.Repeat("0", 32)} {
		if err := f.Sharing.TellReaders(ctx, path); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%q: %v", path, err)
		}
	}
}

// An admin can take down one file of a copy: the person's app gets no link
// to it either, and the rest of the copy stays.
func TestATakenDownFileIsGoneForThePersonItWasSentTo(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	f.takeDown(t, f.shared(t, f.bao)[0].Link+"/files/"+f.file.SHA256)
	_, err = f.Sharing.SharedFile(ctx, f.bao, id, f.file.SHA256)
	wantKind(t, err, kernel.KindNotFound, "the file taken down")
	_, err = f.Sharing.SharedCopy(ctx, f.bao, id)
	must(t, err)
}

// The small picture in the library, and the preview by its own address, go with
// the picture they show, until the admin restores it.
func TestATakenDownPictureHasNoSmallPictureEither(t *testing.T) {
	f := setup(t)
	small := f.UploadAs(t, f.agent, "small.webp", media.TypeWebP, []byte("small pixels"))
	_, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Small", RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{{File: &small}}})
	must(t, err)
	picture := f.file
	picture.PreviewSHA256 = small.SHA256
	copyOf := func(title string) *sharing.Copy {
		t.Helper()
		content := sharing.CopyContent{Title: title, Kind: librarydomain.KindDrawing, Version: 1}
		content.Post.Attachments = []library.AttachmentView{{File: &picture}}
		c, err := sharing.NewCopy(f.ana, sharingdomain.AudiencePerson, content, sharing.CopyOrigin{ArtifactID: title, Version: 1}, f.Clock.Now())
		must(t, err)
		must(t, f.Store.Sharing().CreateCopy(ctx, c))
		must(t, f.Store.Sharing().CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, f.bao, sharingdomain.Accept, false, f.Clock.Now())))
		return c
	}
	reported, other := copyOf("Reported"), copyOf("Other")
	shown := func(c *sharing.Copy) (inLibrary, byAddress bool) {
		t.Helper()
		page, err := f.Library.Library(ctx, f.bao, library.Query{})
		must(t, err)
		if len(page.Items) != 2 {
			t.Fatalf("%d rows, want both copies", len(page.Items))
		}
		for _, item := range page.Items {
			inLibrary = inLibrary || item.ID == c.ID && item.ThumbURL != ""
		}
		_, err = f.Sharing.SharedFile(ctx, f.bao, c.ID, small.SHA256)
		return inLibrary, err == nil
	}
	if row, file := shown(reported); !row || !file {
		t.Fatalf("before: in the library %v, by its address %v", row, file)
	}
	rep := f.takeDown(t, f.BaseURL+"/s/"+reported.Slug+"/files/"+picture.SHA256)
	if row, file := shown(reported); row || file {
		t.Errorf("taken down: in the library %v, by its address %v", row, file)
	}
	if row, file := shown(other); !row || !file {
		t.Errorf("the same picture in another copy: in the library %v, by its address %v", row, file)
	}
	_, err = f.Legal.Decide(ctx, rep.ID, legal.DecideReportInput{Action: legal.ActionRestore})
	must(t, err)
	if row, file := shown(reported); !row || !file {
		t.Errorf("restored: in the library %v, by its address %v", row, file)
	}
}

// Suspending a sender hides what they shared from the next request on, and
// tells the apps of the people who have it to read it again. The end of the
// suspension brings it back and tells them again. Visitors just find no page.
func TestASuspensionClosesWhatTheSenderShared(t *testing.T) {
	f := setup(t)
	f.Accounts.OnDisable(usecase.OnDisable(f.Signin, f.Access, f.Sharing))
	st, now := f.Store.Sharing(), f.Clock.Now()
	copyOf := func(audience string) *sharing.Copy {
		t.Helper()
		c, err := sharing.NewCopy(f.bao, audience, sharing.CopyContent{Title: "From Bao", Kind: "post", Version: 1},
			sharing.CopyOrigin{Version: 1}, now)
		must(t, err)
		must(t, st.CreateCopy(ctx, c))
		return c
	}
	public, person, back := copyOf(sharingdomain.AudiencePublic), copyOf(sharingdomain.AudiencePerson), copyOf(sharingdomain.AudiencePerson)
	must(t, st.CreateRecipient(ctx, sharingdomain.NewRecipient(person.ID, f.ana, sharingdomain.Accept, false, now)))
	must(t, st.CreateRecipient(ctx, sharingdomain.NewRecipient(person.ID, f.chi, sharingdomain.AsRequest, false, now)))
	must(t, st.CreateRecipient(ctx, sharingdomain.NewRecipient(back.ID, f.chi, sharingdomain.Accept, false, now)))
	must(t, st.RemoveCopy(ctx, back.ID, now))

	check := func(when string, open bool, times int) {
		t.Helper()
		_, perr := f.Sharing.PublicCopy(ctx, public.Slug)
		_, serr := f.Sharing.PersonCopy(ctx, f.ana, person.Slug)
		_, aerr := f.Sharing.SharedCopy(ctx, f.ana, person.ID)
		for what, err := range map[string]error{"the public page": perr, "the person's page": serr, "the copy in the app": aerr} {
			if open && err != nil || !open && !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("%s: %s: %v", when, what, err)
			}
		}
		events, err := f.Store.Events().ListEventsAfter(ctx, 0, 1000)
		must(t, err)
		told := map[string]int{}
		for _, ev := range events {
			if ev.Kind == sharingdomain.EventSharedChanged {
				told[string(ev.Owner)+" "+ev.RefID]++
			}
		}
		want := map[string]int{string(f.ana) + " " + person.ID: times, string(f.chi) + " " + person.ID: times}
		if times == 0 {
			want = map[string]int{}
		}
		if !maps.Equal(told, want) {
			t.Errorf("%s: told %v, want %v", when, told, want)
		}
	}
	check("before", true, 0)
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{Suspended: true, Reason: "spam"}))
	check("suspended", false, 1)
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{}))
	check("the suspension ended", true, 2)
}
