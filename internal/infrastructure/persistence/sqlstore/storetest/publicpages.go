package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// What an owner sets on a public page, on the server of the artifact and on
// the one that holds the page.
func publicPageTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"SentPageIsSet":           testSetSentPage,
		"PublicCopyIsSet":         testSetCopyPage,
		"UpdateKeepsPageSettings": testSyncKeepsPage,
		"PageReaders":             testPageReaders,
		"PageReadersSeeItsSwitch": testPageReadersSeeItsSwitch,
		"PageReaderSuspended":     testPageReaderSuspended,
		"PageReaderAnswers":       testPageReaderAnswers,
		"PageReaderToldAgain":     testPageReaderToldAgain,
		"PageInviteCountsOnce":    testPageInviteCountsOnce,
		"PagesArePaged":           testPagesArePaged,
		"CopiesUnderNewerPages":   testSharedTwoLists(receivedPage, receivedCopy),
		"PagesUnderNewerCopies":   testSharedTwoLists(receivedCopy, receivedPage),
		"InviteForOneAddress":     testInviteForOneAddress,
	}
}

func testSetSentPage(t *testing.T, s Store) {
	st := s.Sharing()
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: "t_1", Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, false, t0)
	sent.HostID, sent.Name = "h_1", "Customer"
	must(t, st.CreateSent(ctx, sent))
	sent.Page.EndsAt = t0.Add(time.Hour) // the end of the press that got the answer
	sent.RemoteID, sent.Link = "c_there", "https://team.test/p/x"
	must(t, st.FinishSent(ctx, sent))
	if got, err := st.GetSent(ctx, owner, sent.ID); err != nil || got.Name != "Customer" || !got.Page.EndsAt.Equal(sent.Page.EndsAt) || !got.Page.OffAt.IsZero() {
		t.Fatalf("finished: %+v %v", got, err)
	}
	sent.Name, sent.Link = "Lan", "https://team.test/p/y"
	sent.Page = sharingdomain.Page{OffAt: at}
	must(t, st.SetSentPage(ctx, sent))
	got, err := st.GetSent(ctx, owner, sent.ID)
	if err != nil || got.Name != "Lan" || got.Link != sent.Link || !got.Page.EndsAt.IsZero() || !got.Page.OffAt.Equal(at) {
		t.Fatalf("set: %+v %v", got, err)
	}
	must(t, st.RemoveSent(ctx, owner, sent.ID, at))
	if err := st.SetSentPage(ctx, sent); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("setting a removed page: %v", err)
	}
}

func testSetCopyPage(t *testing.T, s Store) {
	st := s.Sharing()
	c, err := sharing.NewCopy(owner, sharingdomain.AudiencePublic, sharing.CopyContent{Title: "Plan", Kind: "post", Version: 1}, sharing.CopyOrigin{}, at)
	must(t, err)
	c.Page.EndsAt = t0.Add(time.Hour)
	must(t, st.CreateCopy(ctx, c))
	if got, err := st.GetCopy(ctx, c.ID); err != nil || got.Page != c.Page {
		t.Fatalf("made: %+v %v", got, err)
	}
	old := c.Slug
	c.Slug, c.Page = "another", sharingdomain.Page{OffAt: at}
	must(t, st.SetCopyPage(ctx, c))
	if got, err := st.GetCopyBySlug(ctx, "another"); err != nil || got.ID != c.ID || !got.Page.OffAt.Equal(at) || !got.Page.EndsAt.IsZero() {
		t.Fatalf("set: %+v %v", got, err)
	}
	if _, err := st.GetCopyBySlug(ctx, old); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the old link: %v", err)
	}
	must(t, st.RemoveCopy(ctx, c.ID, at))
	if err := st.SetCopyPage(ctx, c); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("setting a removed copy: %v", err)
	}
}

// An update of what a page shows changes neither its switch nor its link:
// it may have been read before the owner set them.
func testSyncKeepsPage(t *testing.T, s Store) {
	st := s.Sharing()
	sent := waitingSent(t, s)
	sent.RemoteID, sent.Link = "c_there", "https://team.test/p/x"
	must(t, st.FinishSent(ctx, sent))
	read, err := st.GetSent(ctx, owner, sent.ID)
	must(t, err)
	sent.Link, sent.Page.OffAt = "https://team.test/p/y", at
	must(t, st.SetSentPage(ctx, sent))
	read.Version = 2
	must(t, st.UpdateSent(ctx, read))
	if got, err := st.GetSent(ctx, owner, sent.ID); err != nil || got.Version != 2 || got.Link != sent.Link || !got.Page.OffAt.Equal(at) {
		t.Fatalf("after the update: %+v %v", got, err)
	}
}
