package storetest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// togetherTests are what the owner and invited people write in one artifact.
func togetherTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"TogetherAuthors":        testTogetherAuthors,
		"TogetherReceipts":       testTogetherReceipts,
		"TogetherPlaces":         testTogetherPlaces,
		"TogetherAttached":       testTogetherAttached,
		"TogetherAttachedGone":   testTogetherAccountGone,
		"TogetherRestored":       testTogetherRestored,
		"TogetherRejoined":       testTogetherRejoined,
		"TogetherWroteLate":      testTogetherWroteLate,
		"TogetherFirstAnswer":    testTogetherFirstAnswer,
		"TogetherAnswerOrRemove": testTogetherAnswerOrRemove,
		"TogetherBothWays":       testTogetherBothWays,
	}
}

const third = kernel.OwnerID("o_third")

// editor lets who edit the owner's artifact.
func editor(t *testing.T, s Store, of kernel.OwnerID, id string, who kernel.OwnerID) library.Reach {
	t.Helper()
	p := opened(of, id, who)
	p.Role = librarydomain.RoleEdit
	must(t, s.Sharing().SaveSharePerson(ctx, p))
	x, err := libraryOver(s.Library()).Resolve(ctx, library.Caller{Account: who}, id, librarydomain.RoleEdit)
	must(t, err)
	return x
}

func testTogetherAuthors(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	x := editor(t, s, owner, w.thread, guest)
	lib := libraryOver(s.Library())
	out, err := lib.AnswerAs(ctx, x, w.open, library.AnswerInput{Text: "yes"})
	must(t, err)
	rep, err := s.Library().GetReply(ctx, owner, out.ReplyID)
	must(t, err)
	if rep.Author != guest || rep.Owner != owner {
		t.Errorf("%+v", rep)
	}
	_, err = lib.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 1})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("the latest version put back: %v", err)
	}
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_two", Owner: owner, ThreadID: w.thread, Seq: 2, Title: "Two", Author: guest, RestoredFrom: 1, CreatedAt: t0}))
	p, err := s.Library().GetPost(ctx, owner, "p_two")
	must(t, err)
	author, _, from, err := s.Library().VersionAuthor(ctx, owner, w.thread, 2)
	must(t, err)
	if p.Author != guest || author != guest || from != 1 {
		t.Errorf("%+v, %s put %d back", p, author, from)
	}
	if author, _, _, err := s.Library().VersionAuthor(ctx, owner, w.thread, 1); err != nil || author != "" {
		t.Errorf("the agent's version is by %q %v", author, err)
	}
}

// Two people's sends never meet, whatever ids their apps made up.
func testTogetherReceipts(t *testing.T, s Store) {
	id := newAgentWork(t, s, "Plan", false).thread
	for i, who := range []kernel.OwnerID{"", guest, third} {
		must(t, s.Library().CreateAnswerReceipt(ctx, &library.AnswerReceipt{Owner: owner, Author: who, SendID: "send-0001", ThreadID: id,
			Fingerprint: fmt.Sprint("f", i), Result: "[]", CreatedAt: t0}))
	}
	for i, who := range []kernel.OwnerID{"", guest, third} {
		got, err := s.Library().GetAnswerReceipt(ctx, owner, who, "send-0001")
		must(t, err)
		if got.Fingerprint != fmt.Sprint("f", i) || got.Author != who {
			t.Errorf("%q reads %+v", who, got)
		}
	}
	_, err := s.Library().GetAnswerReceipt(ctx, owner, "o_nobody", "send-0001")
	wantNotFound(t, err)
}

func testTogetherPlaces(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	x := editor(t, s, owner, w.thread, guest)
	out, err := libraryOver(s.Library()).AddReplyAs(ctx, x, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "hm"})
	must(t, err)
	for kind, id := range map[string]string{library.PartQuestion: w.open, library.PartPost: w.post, library.PartReply: out.ReplyID} {
		of, thread, err := s.Library().PartPlace(ctx, library.Part{Kind: kind, ID: id})
		if err != nil || of != owner || thread != w.thread {
			t.Errorf("%s is in %s of %s: %v", kind, thread, of, err)
		}
		_, _, err = s.Library().PartPlace(ctx, library.Part{Kind: kind, ID: "x_none"})
		wantNotFound(t, err)
	}
}

// attachAs has who attach the artifacts to w and returns nothing: the grants tell.
func attachAs(t *testing.T, s Store, w agentWork, x *library.Reach, ids ...string) {
	t.Helper()
	in := library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "see", Artifacts: ids}
	var err error
	if x == nil {
		_, err = libraryOver(s.Library()).AddReply(ctx, owner, in)
	} else {
		_, err = libraryOver(s.Library()).AddReplyAs(ctx, *x, in)
	}
	must(t, err)
}

// note is a canvas of the owner's that others may open.
func note(t *testing.T, s Store, title string, others ...kernel.OwnerID) string {
	t.Helper()
	lib := libraryOver(s.Library())
	d, err := lib.SaveDraft(ctx, owner, library.DraftInput{Title: title, Body: "text"})
	must(t, err)
	out, err := lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	for _, who := range others {
		must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, out.ArtifactID, who)))
	}
	return out.ArtifactID
}

func granted(t *testing.T, s Store) map[string]int {
	t.Helper()
	all, err := s.Permission().ListGrants(ctx, owner, "")
	must(t, err)
	out := map[string]int{}
	for i := range all {
		out[all[i].ArtifactID]++
	}
	return out
}

func testTogetherAttached(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	a, b := editor(t, s, owner, w.thread, guest), editor(t, s, owner, w.thread, third)
	hers, both, withOwner := note(t, s, "Hers", guest, third), note(t, s, "Both", guest, third), note(t, s, "With the owner's", guest, third)
	attachAs(t, s, w, &a, hers, both, withOwner)
	attachAs(t, s, w, &b, both)
	attachAs(t, s, w, nil, withOwner)
	del := func(who kernel.OwnerID) []permissiondomain.Grant {
		var out []permissiondomain.Grant
		must(t, s.Library().InTx(ctx, func(r library.Repo) (err error) {
			out, err = r.DeleteAttachedBy(ctx, owner, w.thread, who)
			return err
		}))
		return out
	}
	if gone := del(guest); len(gone) != 1 || gone[0].ArtifactID != hers {
		t.Errorf("with the first person went %+v", gone)
	}
	if left := granted(t, s); left[hers] != 0 || left[both] != 1 || left[withOwner] != 1 {
		t.Errorf("left are %v", left)
	}
	if gone := del(""); len(gone) != 1 || gone[0].ArtifactID != both {
		t.Errorf("with everybody went %+v", gone)
	}
	if left := granted(t, s); left[withOwner] != 1 || len(left) != 1 {
		t.Errorf("the owner's own: %v", left)
	}
}

// With an account goes what only it attached on other people's artifacts.
func testTogetherAccountGone(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	a := editor(t, s, owner, w.thread, guest)
	hers, withOwner := note(t, s, "Hers", guest), note(t, s, "With the owner's", guest)
	attachAs(t, s, w, &a, hers, withOwner)
	attachAs(t, s, w, nil, withOwner)
	_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: guest, Email: "eve@example.com", Role: account.RoleMember, Actor: guest, Log: account.Action{ID: "al_1", At: t0}})
	must(t, err)
	if left := granted(t, s); left[hers] != 0 || left[withOwner] != 1 {
		t.Errorf("left are %v", left)
	}
}

// Deleting an artifact and taking that back gives agents what the owner
// attached again, and nothing an invited person did: they are out by then.
func testTogetherRestored(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	a := editor(t, s, owner, w.thread, guest)
	hers, mine := note(t, s, "Hers", guest), note(t, s, "Mine")
	attachAs(t, s, w, &a, hers)
	attachAs(t, s, w, nil, mine)
	lib := libraryOver(s.Library())
	must(t, lib.Delete(ctx, owner, w.thread))
	if left := granted(t, s); left[hers] != 0 {
		t.Errorf("after the delete: %v", left)
	}
	must(t, lib.Restore(ctx, owner, w.thread))
	if left := granted(t, s); left[hers] != 0 {
		t.Errorf("after the restore: %v", left)
	}
}

// Two people and the owner answer one question at the same moment: one answer
// is stored, and the others learn whose it was.
func testTogetherFirstAnswer(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	const rounds = 6
	for round := range rounds {
		w := newAgentWork(t, s, fmt.Sprint("Plan ", round), false)
		a, b := editor(t, s, owner, w.thread, guest), editor(t, s, owner, w.thread, third)
		errs := make([]error, 3)
		concurrently(3, func(i int) {
			in := library.AnswerInput{Text: fmt.Sprint("from ", i)}
			switch i {
			case 0:
				_, errs[i] = lib.Answer(ctx, owner, w.open, in)
			case 1:
				_, errs[i] = lib.AnswerAs(ctx, a, w.open, in)
			case 2:
				_, errs[i] = lib.AnswerAs(ctx, b, w.open, in)
			}
		})
		won := -1
		for i, err := range errs {
			switch {
			case err == nil && won < 0:
				won = i
			case err == nil:
				t.Errorf("round %d: %d and %d both answered", round, won, i)
			case !kernel.HasReason(err, kernel.ReasonJustAnswered):
				t.Errorf("round %d: %d is told %v", round, i, err)
			}
		}
		rep, err := s.Library().AnswerFor(ctx, owner, w.open)
		must(t, err)
		want := map[int]kernel.OwnerID{0: "", 1: guest, 2: third}
		if won < 0 || rep.Author != want[won] || rep.Text != fmt.Sprint("from ", won) {
			t.Errorf("round %d: %d won and the answer is %+v", round, won, rep)
		}
	}
}

// An answer beside the end of the person's access: it is before it, or not
// stored at all.
func testTogetherAnswerOrRemove(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	works, xs := make([]agentWork, racePairs), make([]library.Reach, racePairs)
	for i := range works {
		works[i] = newAgentWork(t, s, fmt.Sprint("Plan ", i), false)
		xs[i] = editor(t, s, owner, works[i].thread, guest)
	}
	answered, removed := make([]error, racePairs), make([]error, racePairs)
	refs := make([]string, racePairs)
	raceSides(func(p int) {
		var out library.ReplyOutput
		out, answered[p] = lib.AnswerAs(ctx, xs[p], works[p].open, library.AnswerInput{Text: "yes"})
		refs[p] = out.ReplyID
	}, func(p int) {
		removed[p] = s.Sharing().InTx(ctx, func(r sharing.Repo) error {
			if err := library.LockBoth(ctx, r, owner, guest); err != nil {
				return err
			}
			if err := r.HoldArtifact(ctx, owner, works[p].thread); err != nil {
				return err
			}
			return r.SetShareState(ctx, opened(owner, works[p].thread, guest), librarydomain.ShareRemoved)
		})
	})
	mustAll(t, removed)
	ended := 0
	for p, err := range answered {
		_, ferr := s.Library().AnswerFor(ctx, owner, works[p].open)
		if (err == nil) != (ferr == nil) {
			t.Errorf("pair %d: %v, and the answer: %v", p, err, ferr)
		}
		if err != nil {
			ended++
			wantNotFound(t, err)
		}
	}
	if ended == 0 || ended == racePairs {
		t.Errorf("%d of %d came after the end: both orders should occur", ended, racePairs)
	}
}

// Two people answer in each other's artifact at the same moment. Each change
// holds both accounts, in one order, so neither waits for the other for ever.
func testTogetherBothWays(t *testing.T, s Store) {
	withAccounts(t, s)
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	w := newAgentWork(t, s, "Mine", false)
	far := original{of: guest, id: kernel.NewID("t"), title: "Theirs", text: "text", at: t0, role: librarydomain.RoleEdit}
	openedTo(t, s, far)
	posts, err := s.Library().ListPosts(ctx, guest, far.id)
	must(t, err)
	a, b := editor(t, s, owner, w.thread, guest), editor(t, s, guest, far.id, owner)
	lib := libraryOver(s.Library())
	errs := make([]error, 2*racePairs)
	concurrently(len(errs), func(i int) {
		x, post := a, w.post
		if i%2 == 1 {
			x, post = b, posts[0].ID
		}
		_, errs[i] = lib.AddReplyAs(c, x, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: fmt.Sprint("note ", i)})
	})
	mustAll(t, errs)
}
