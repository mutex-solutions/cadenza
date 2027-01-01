package sharemail

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Moments checks what has a time or an order of its own.
func Moments(t *testing.T, open func(*testing.T) storetest.Store) {
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t, open(t))
		w.endsAndOutages(t)
		w.severalEmails(t)
		w.db.hangs.Store(true)
		for range 3 {
			x := w.scene(t)
			x.gives(t, x.fresh)
		}
		synctest.Wait()
		stop := time.Now()
		w.sharing.FinishMail()
		if took := time.Since(stop); took > account.MailAsks {
			t.Errorf("a database that hangs held up the stop for %v", took)
		}
	})
}

// after is the emails of what do shares while the mail server is away, once
// it and the database are back; there must be want of them.
func (w *world) after(t *testing.T, what string, want int, do func(x *scene)) []string {
	t.Helper()
	x, before := w.scene(t), len(w.mail.took())
	w.mail.away.Store(true)
	do(x)
	w.mail.away.Store(false)
	w.db.away.Store(false)
	time.Sleep(10 * time.Minute)
	synctest.Wait()
	var texts []string
	for _, m := range w.mail.took()[before:] {
		texts = append(texts, m.Text)
		x.works(t, what, m.Text)
	}
	if len(texts) != want {
		t.Errorf("%s: %d emails, want %d", what, len(texts), want)
	}
	return texts
}

// endsAndOutages: an invitation that ends by itself, and a database that is
// away when it is asked.
func (w *world) endsAndOutages(t *testing.T) {
	t.Helper()
	for _, to := range []func(*scene) string{
		func(x *scene) string { return "@" + x.baoName }, (*scene).baoMail, func(x *scene) string { return x.fresh },
	} {
		w.after(t, "the invitation ran out", 0, func(x *scene) {
			ends := time.Now().Add(5 * time.Second).UnixMilli()
			must(t, x.give(t, to(x), librarydomain.RoleView, sharing.GiveInput{EndsAt: ends}))
			synctest.Wait()
		})
	}
	w.after(t, "its first try comes after the one before it", 1, func(x *scene) {
		x.gives(t, x.fresh)
		synctest.Wait()
		tries := w.mail.tries.Load()
		x.another(t)
		x.gives(t, x.fresh)
		synctest.Wait()
		if w.mail.tries.Load() != tries {
			t.Error("the second email didn't wait for the first")
		}
		x.sets(t, sharing.PersonSet{Removed: true})
	})
	w.after(t, "the database is away for the first two tries", 1, func(x *scene) {
		w.db.away.Store(true)
		w.mail.away.Store(false)
		tries := w.mail.tries.Load()
		x.gives(t, x.fresh)
		time.Sleep(15 * time.Second)
		if w.mail.tries.Load() != tries {
			t.Error("an email went out unasked")
		}
	})
	w.after(t, "the database is away and the share taken back", 0, func(x *scene) {
		w.db.away.Store(true)
		w.mail.away.Store(false)
		x.gives(t, x.fresh)
		synctest.Wait()
		x.sets(t, sharing.PersonSet{Removed: true})
	})
}

// severalEmails: more than one email, or an account made meanwhile.
func (w *world) severalEmails(t *testing.T) {
	t.Helper()
	both := w.after(t, "two artifacts for one address", 2, func(x *scene) {
		x.gives(t, x.fresh)
		x.another(t)
		x.gives(t, x.fresh)
	})
	if len(both) == 2 && both[0] == both[1] {
		t.Error("one of them went out twice")
	}
	w.after(t, "the address got an account, and the invitation waits there", 1, func(x *scene) {
		x.gives(t, x.fresh)
		synctest.Wait()
		w.sharing.OfferWaiting(t.Context(), x.joins(t))
	})
	w.after(t, "the address got an account and accepted", 0, func(x *scene) {
		x.gives(t, x.fresh)
		synctest.Wait()
		dan := x.joins(t)
		w.sharing.OfferWaiting(t.Context(), dan)
		time.Sleep(time.Second)
		_, err := w.sharing.Decide(t.Context(), dan, x.artifact, sharingdomain.ShareAcceptOnce)
		must(t, err)
	})
	w.after(t, "they always accept from the sender", 2, func(x *scene) {
		must(t, w.sharing.Always(t.Context(), x.bao, string(x.ana), true))
		x.gives(t, "@"+x.baoName)
		x.sends(t, "@"+x.baoName)
	})
	w.after(t, "the other invitation gave more all along", 2, func(x *scene) {
		w.mail.away.Store(false)
		must(t, x.give(t, x.baoMail(), librarydomain.RoleEdit, sharing.GiveInput{}))
		time.Sleep(2 * time.Hour)
		w.mail.away.Store(true)
		x.gives(t, "@"+x.baoName)
	})
}
