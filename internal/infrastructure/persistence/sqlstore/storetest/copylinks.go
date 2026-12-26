package storetest

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Copies by link: the link and who came in by it.
func copyLinkTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"CopyDoor":              testCopyDoor,
		"CopyDoorForOne":        testCopyDoorForOne,
		"CopyReaders":           testCopyReaders,
		"CopyReaderLeaves":      testCopyReaderLeaves,
		"CopyDoorOutlivesUser":  testCopyDoorOutlivesUser,
		"CopyDoorForOneAtOnce":  testCopyDoorForOneAtOnce,
		"CopyReadersAreReached": testCopyReadersAreReached,
	}
}

func addLinkCopy(t *testing.T, s Store, id string, onePerson bool) *sharing.Copy {
	t.Helper()
	c := &sharing.Copy{ID: id, Owner: teller, Slug: "slug-" + id, Audience: sharingdomain.AudienceLink, KeyID: "k_1", CreatedAt: t0, UpdatedAt: t0,
		Content: sharing.CopyContent{Title: "Plan", Version: 1}, Door: sharing.Door{OnePerson: onePerson, TokenHash: "hash-" + id, Sealed: "sealed-" + id}}
	must(t, s.Sharing().CreateCopy(ctx, c))
	return c
}

func testCopyDoor(t *testing.T, s Store) {
	st := s.Sharing()
	c := addLinkCopy(t, s, "c_link", false)
	addPage(t, s, "c_page", sharingdomain.ShareRequest, t0) // it has no link: "" finds nothing
	got, err := st.GetCopyByToken(ctx, "hash-c_link")
	if err != nil || got.ID != c.ID || got.Door != c.Door {
		t.Fatalf("by its link: %+v %v", got, err)
	}
	for _, hash := range []string{"", "hash-other"} {
		if _, err := st.GetCopyByToken(ctx, hash); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("by %q: %v", hash, err)
		}
	}
	c.Door.TokenHash, c.Door.Sealed = "hash-new", "sealed-new"
	must(t, st.RenewDoor(ctx, c, "hash-c_link"))
	if err := st.RenewDoor(ctx, c, "hash-c_link"); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("renewing a link that was renewed: %v", err)
	}
	if _, err := st.GetCopyByToken(ctx, "hash-c_link"); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the old link: %v", err)
	}
	if got, err = st.GetCopyByToken(ctx, "hash-new"); err != nil || got.Door != c.Door || got.Slug != c.Slug {
		t.Errorf("the new link: %+v %v", got, err)
	}
	must(t, st.RemoveCopy(ctx, c.ID, at))
	if err := st.RenewDoor(ctx, c, "hash-new"); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("renewing the link of a removed copy: %v", err)
	}
}

func testCopyDoorForOne(t *testing.T, s Store) {
	st := s.Sharing()
	c, many := addLinkCopy(t, s, "c_one", true), addLinkCopy(t, s, "c_many", false)
	use := func(c *sharing.Copy, who kernel.OwnerID, want bool) {
		t.Helper()
		if got, err := st.UseDoor(ctx, c, who, at); err != nil || got != want {
			t.Errorf("%s uses %s: %v %v, want %v", who, c.ID, got, err, want)
		}
	}
	use(many, owner, false)
	use(c, owner, true)
	use(c, "o_other", false)
	if got, err := st.GetCopy(ctx, c.ID); err != nil || got.Door.UsedBy != owner || !got.Door.UsedAt.Equal(at) {
		t.Fatalf("used: %+v %v", got, err)
	}
	old := *c
	c.Door.TokenHash = "hash-new"
	must(t, st.RenewDoor(ctx, c, "hash-c_one"))
	use(&old, "o_other", false) // read before the link was renewed
	use(c, "o_other", true)
}

// Two who accept a link for one person at the same moment: one comes in.
func testCopyDoorForOneAtOnce(t *testing.T, s Store) {
	st := s.Sharing()
	c := addLinkCopy(t, s, "c_one", true)
	const people = 6
	var all sync.WaitGroup
	won, errs := make([]bool, people), make([]error, people)
	for i := range people {
		all.Go(func() {
			errs[i] = st.InTx(ctx, func(r sharing.Repo) (err error) {
				won[i], err = r.UseDoor(ctx, c, kernel.OwnerID("o_"+strconv.Itoa(i)), at)
				return err
			})
		})
	}
	all.Wait()
	must(t, errors.Join(errs...))
	n := 0
	for _, w := range won {
		if w {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d came in, want one", n)
	}
}

// acceptCopy accepts c for who, and checks whether that let them in.
func acceptCopy(t *testing.T, s Store, c *sharing.Copy, who kernel.OwnerID, when time.Time, want bool) {
	t.Helper()
	if got, err := s.Sharing().AcceptCopy(ctx, c.ID, who, when); err != nil || got != want {
		t.Fatalf("%s accepts: %v %v, want %v", who, got, err, want)
	}
}

func readersOf(t *testing.T, s Store, c *sharing.Copy, after sharing.ReaderCursor, limit int) []sharing.AcceptedBy {
	t.Helper()
	rows, err := s.Sharing().ListCopyReaders(ctx, c.ID, after, limit)
	must(t, err)
	return rows
}

func testCopyReaders(t *testing.T, s Store) {
	c := addLinkCopy(t, s, "c_link", false)
	must(t, s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: "o_b", Handle: "bao", Name: "Bao", WhoCanSend: "anyone"}))
	acceptCopy(t, s, c, "o_c", t0, true)
	acceptCopy(t, s, c, "o_b", t0, true)
	acceptCopy(t, s, c, "o_a", at, true)
	first := readersOf(t, s, c, sharing.ReaderCursor{}, 1)
	if len(first) != 1 || first[0].Person.Owner != "o_b" || first[0].Person.Handle != "bao" || first[0].Person.Name != "Bao" || !first[0].At.Equal(t0) {
		t.Fatalf("the first page: %+v", first)
	}
	rest := readersOf(t, s, c, sharing.ReaderCursor{AcceptedAt: first[0].At, Person: "o_b"}, 10)
	if len(rest) != 2 || rest[0].Person.Owner != "o_c" || rest[1].Person.Owner != "o_a" {
		t.Errorf("the next page: %+v", rest)
	}
}

// Who leaves can come back, and the sender sees neither; who was taken out can't.
func testCopyReaderLeaves(t *testing.T, s Store) {
	st, c := s.Sharing(), addLinkCopy(t, s, "c_link", false)
	acceptCopy(t, s, c, "o_b", t0, true)
	rc, err := st.GetRecipient(ctx, c.ID, "o_b")
	must(t, err)
	must(t, rc.Remove(at))
	must(t, st.UpdateRecipient(ctx, rc))
	if rows := readersOf(t, s, c, sharing.ReaderCursor{}, 10); len(rows) != 1 {
		t.Errorf("after they took it out: %+v", rows)
	}
	acceptCopy(t, s, c, "o_b", at, true)
	if rc, err = st.GetRecipient(ctx, c.ID, "o_b"); err != nil || rc.State != sharingdomain.ShareAccepted || rc.Prev != "" {
		t.Errorf("back again: %+v %v", rc, err)
	}
	if rows := readersOf(t, s, c, sharing.ReaderCursor{}, 10); len(rows) != 1 || !rows[0].At.Equal(t0) {
		t.Errorf("back again, listed as %+v, want the time of the first", rows)
	}
	rc.TakeOut(at)
	must(t, st.UpdateRecipient(ctx, rc))
	acceptCopy(t, s, c, "o_b", at, false)
	if rows := readersOf(t, s, c, sharing.ReaderCursor{}, 10); len(rows) != 0 {
		t.Errorf("after they were taken out: %+v", rows)
	}
}

// Suspending a sender tells everybody who has something of theirs.
func testCopyReadersAreReached(t *testing.T, s Store) {
	st := s.Sharing()
	c := addLinkCopy(t, s, "c_link", false)
	_, err := st.AcceptCopy(ctx, c.ID, owner, at)
	must(t, err)
	if rows, err := st.ListReached(ctx, teller); err != nil || len(rows) != 1 || rows[0].Person != owner {
		t.Errorf("reached: %+v %v", rows, err)
	}
}

// A link for one person stays used when that person's account is gone, and
// names them no more.
func testCopyDoorOutlivesUser(t *testing.T, s Store) {
	st := s.Sharing()
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: guest, Email: "eve@example.com", Role: account.RoleMember, CreatedAt: t0}))
	c := addLinkCopy(t, s, "c_one", true)
	_, err := st.UseDoor(ctx, c, guest, at)
	must(t, err)
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: guest, Email: "eve@example.com", Role: account.RoleMember, Actor: guest,
		Log: account.Action{ID: "al_1", At: t0}})
	must(t, err)
	if got, err := st.GetCopy(ctx, c.ID); err != nil || got.Door.UsedBy != "" || !got.Door.UsedAt.Equal(at) {
		t.Errorf("after the account was deleted: %+v %v", got, err)
	}
}
