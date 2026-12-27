package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A copy recorded before its source answered.
func unconfirmedSentTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"SentIsFinished":                      testFinishSent,
		"FinishedSentIsMarkedTakenDown":       testMarkSentTakenDown,
		"RemovedSentIsNotFinished":            testFinishRemovedSent,
		"OnlyAnUnconfirmedSentCopyIsDropped":  testDropUnfinishedSent,
		"UnconfirmedSentCopyIsNotPublishedBy": testUnconfirmedNotPublishedBy,
		"OnlyAnOpenPageIsPublic":              testOnlyAnOpenPageIsPublic,
		"PageTakenDownHereIsNotPublic":        testPageTakenDownHereIsNotPublic,
		"UnpublishedIsNotReadable":            testUnpublishedIsNotReadable,
		"LaterSendStandsForTheCopyItFinished": testSendTookUp,
	}
}

// waitingSent records a copy whose source has not answered.
func waitingSent(t *testing.T, s Store) *sharingdomain.Sent {
	t.Helper()
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: "t_1", Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, false, t0)
	sent.HostID = "h_1"
	must(t, s.Sharing().CreateSent(ctx, sent))
	return sent
}

func testFinishSent(t *testing.T, s Store) {
	st := s.Sharing()
	sent := waitingSent(t, s)
	if got, err := st.GetSent(ctx, owner, sent.ID); err != nil || !got.Unfinished() || got.TakenDown {
		t.Fatalf("before the answer: %+v %v", got, err)
	}
	sent.RemoteID, sent.Link, sent.Version, sent.Title, sent.UpdatedAt = "c_there", "https://team.test/p/x", 2, "Plan B", at
	sent.SentBy, sent.TakenDown = "Codex", true
	sent.SetSync(true)
	must(t, st.FinishSent(ctx, sent))
	got, err := st.GetSent(ctx, owner, sent.ID)
	if err != nil || got.Unfinished() || got.RemoteID != "c_there" || got.Link != sent.Link || got.Version != 2 || got.Title != "Plan B" ||
		got.Sync != sharingdomain.SyncAuto || got.SentBy != "Codex" || !got.TakenDown || !got.UpdatedAt.Equal(at) {
		t.Fatalf("after the answer: %+v %v", got, err)
	}
}

func testMarkSentTakenDown(t *testing.T, s Store) {
	st := s.Sharing()
	sent := waitingSent(t, s)
	sent.RemoteID, sent.TakenDown = "c_there", true
	must(t, st.FinishSent(ctx, sent))
	must(t, st.SetSentTakenDown(ctx, owner, sent.ID, false))
	if got, _ := st.GetSent(ctx, owner, sent.ID); got.TakenDown {
		t.Fatal("a restored page is still marked taken down")
	}
	must(t, st.SetSentTakenDown(ctx, owner, sent.ID, true))
	if got, _ := st.GetSent(ctx, owner, sent.ID); !got.TakenDown {
		t.Fatal("a page taken down later is not marked")
	}
}

// An answer for a copy removed meanwhile finds nothing to finish.
func testFinishRemovedSent(t *testing.T, s Store) {
	st := s.Sharing()
	late := waitingSent(t, s)
	must(t, st.RemoveSent(ctx, owner, late.ID, at))
	late.RemoteID = "c_late"
	if err := st.FinishSent(ctx, late); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("finishing a removed copy: %v", err)
	}
}

// A finished copy is never dropped, one of another owner neither.
func testDropUnfinishedSent(t *testing.T, s Store) {
	st := s.Sharing()
	sent := waitingSent(t, s)
	sent.RemoteID, sent.UpdatedAt = "c_there", at
	must(t, st.FinishSent(ctx, sent))
	must(t, st.DropUnfinishedSent(ctx, owner, sent.ID))
	refused := waitingSent(t, s)
	must(t, st.DropUnfinishedSent(ctx, "o_other", refused.ID))
	if list, err := st.ListSent(ctx, owner, "t_1"); err != nil || len(list) != 2 {
		t.Fatalf("listed %+v %v, want both", list, err)
	}
	must(t, st.DropUnfinishedSent(ctx, owner, refused.ID))
	if _, err := st.GetSent(ctx, owner, refused.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a refused copy is still recorded: %v", err)
	}
}

// The library says an agent published something only once the source confirmed
// it; the artifact counts as public before, since the page may be there.
func testUnconfirmedNotPublishedBy(t *testing.T, s Store) {
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: "t_1", Title: "Plan", Version: 1},
		sharingdomain.AudiencePublic, false, t0)
	sent.HostID, sent.SentBy = "h_1", "Codex"
	must(t, s.Sharing().CreateSent(ctx, sent))
	facts := func() library.RowFacts {
		t.Helper()
		all, err := s.Library().LibraryRowFacts(ctx, owner, []string{"t_1"}, t0)
		must(t, err)
		return all["t_1"]
	}
	if f := facts(); f.PublishedBy != "" || !f.Public {
		t.Fatalf("before the answer: %+v", f)
	}
	sent.RemoteID = "c_there"
	must(t, s.Sharing().FinishSent(ctx, sent))
	if f := facts(); f.PublishedBy != "Codex" || !f.Public {
		t.Fatalf("after the answer: %+v", f)
	}
}

// A send that finished an earlier copy finds it by its own id, only for its
// owner, also once the copy was removed.
func testSendTookUp(t *testing.T, s Store) {
	st := s.Sharing()
	sent := waitingSent(t, s)
	for range 2 { // a retry records it again
		must(t, st.SendTookUp(ctx, owner, "sc_later", sent.ID))
	}
	must(t, st.RemoveSent(ctx, owner, sent.ID, at))
	for _, id := range []string{sent.ID, "sc_later"} {
		if got, err := st.SentBySend(ctx, owner, id); err != nil || got.ID != sent.ID || !got.Removed() {
			t.Fatalf("by %s: %+v %v", id, got, err)
		}
		if _, err := st.SentBySend(ctx, "o_other", id); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("somebody else's by %s: %v", id, err)
		}
	}
	if _, err := st.SentBySend(ctx, owner, "sc_none"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("by an id that sent nothing: %v", err)
	}
}
