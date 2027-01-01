package sharemail

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// waiting is one email that was written, as this test keeps the books: it
// knows what happened, and asks the product nothing.
type waiting struct {
	to, role string // role is the one its text names, "" for a copy
	id       string // the link, artifact or copy its stop link belongs to
	gone     bool   // taken back, or its artifact deleted
	now      string // the role it gives now
	wrong    bool   // it was untrue at some moment
	came     int
}

// order is one random order of things happening to one scene.
type order struct {
	*scene
	rnd                         *rand.Rand
	did                         []string
	mails                       []*waiting
	given                       map[string]*waiting // by whom it was given to, nil once taken back
	sentTo                      map[string]*waiting
	copies                      map[string]string // the sent copy's id, by whom it went to
	gaveHandle, deleted         bool
	stopped                     map[string]bool // by address
	anaOut, baoOut, blocked     bool            // suspended now
	anaGone, baoGone, atAddress bool            // atAddress: Bao gets artifacts by address
	seen                        int             // of mail.took()
}

// address is where an email to whom goes.
func (o *order) address(to string) string {
	if to == "@"+o.baoName {
		return o.baoMail()
	}
	return to
}

func (o *order) isBao(to string) bool { return o.address(to) == o.baoMail() }

// reaches reports whether an email to whom may go out at all now.
func (o *order) reaches(to string) bool {
	if o.anaOut || o.anaGone || o.stopped[o.address(to)] {
		return false
	}
	if o.baoGone {
		return !strings.HasPrefix(to, "@") // their address is like one nobody ever had
	}
	return !o.isBao(to) || !o.baoOut && !o.blocked
}

func (o *order) right(m *waiting) bool { return o.reaches(m.to) && !m.gone && m.role == m.now }

// settle looks at what the mail server took since, and at what is untrue now.
func (o *order) settle(t *testing.T) {
	t.Helper()
	synctest.Wait()
	for ; o.seen < len(o.mail.took()); o.seen++ {
		got := o.mail.took()[o.seen]
		_, rest, _ := strings.Cut(got.Text, "/invites/stop?token=")
		inv, err := o.store.Sharing().ShareInviteByHash(t.Context(), kernel.HashSecret(strings.TrimSpace(rest)))
		must(t, err)
		var m *waiting
		for _, x := range o.mails {
			if x.id == inv.CopyID && o.address(x.to) == got.To {
				m = x
			}
		}
		if m == nil {
			t.Errorf("%v: an email nobody wrote", o.did)
			continue
		}
		if m.came++; m.came > 1 {
			t.Errorf("%v: one email went out %d times", o.did, m.came)
		}
		if !o.right(m) {
			t.Errorf("%v: an untrue email went out: %+v; out ana=%v bao=%v gone ana=%v bao=%v blocked=%v stopped=%v", o.did, *m, o.anaOut, o.baoOut, o.anaGone, o.baoGone, o.blocked, o.stopped)
		}
		if edit := strings.Contains(got.Text, "view and edit"); m.role != "" && edit != (m.role == librarydomain.RoleEdit) {
			t.Errorf("%v: the role in the text is another", o.did)
		}
		o.works(t, fmt.Sprint(o.did), got.Text)
	}
	for _, m := range o.mails {
		m.wrong = m.wrong || !o.right(m)
	}
}

func (o *order) role() string {
	if o.rnd.IntN(2) == 0 {
		return librarydomain.RoleView
	}
	return librarydomain.RoleEdit
}

func (o *order) either(a, b string) string {
	if o.rnd.IntN(2) == 0 {
		return a
	}
	return b
}

func (o *order) giveOne(t *testing.T) {
	t.Helper()
	bao := "@" + o.baoName
	if o.atAddress {
		bao = o.baoMail()
	}
	to, role := o.either(bao, o.fresh), o.role()
	if o.deleted || o.anaOut || o.anaGone || o.given[to] != nil || o.baoGone && to != o.fresh {
		return
	}
	mails := o.reaches(to) && (to != "@"+o.baoName || !o.gaveHandle)
	o.link = ""
	if err := o.give(t, to, role, sharing.GiveInput{}); err != nil {
		if o.reaches(to) {
			t.Errorf("%v: give: %v", o.did, err)
		}
		return
	}
	m := &waiting{to: to, role: role, now: role, id: o.link}
	if o.link == "" {
		m.id, o.gaveHandle = o.artifact, true
	}
	if mails {
		o.mails = append(o.mails, m)
	} else {
		m = o.again(m)
	}
	o.given[to] = m
}

// again is the email that is there already for what was given without one, m
// if there is none. To a name no second one is written soon after: the one
// that waits is about what they have now, and true if it names that role.
func (o *order) again(m *waiting) *waiting {
	for _, x := range o.mails {
		if x.to == m.to && x.id == m.id {
			x.gone, x.now, m = false, m.role, x
		}
	}
	return m
}

func (o *order) sendOne(t *testing.T) {
	t.Helper()
	to := o.either("@"+o.baoName, o.fresh)
	if o.deleted || !o.reaches(to) || o.sentTo[to] != nil {
		return
	}
	o.sends(t, to)
	m := &waiting{to: to, id: o.copyID(t)}
	o.sentTo[to], o.copies[to] = m, o.sent
	o.mails = append(o.mails, m)
}

// change gives somebody another role, or takes the artifact back.
func (o *order) change(t *testing.T, in sharing.PersonSet) {
	t.Helper()
	for _, to := range slices.Sorted(maps.Keys(o.given)) {
		m := o.given[to]
		if m == nil || o.deleted || o.anaGone || o.anaOut || !o.reaches(to) && !in.Removed {
			continue
		}
		o.link = m.id
		if m.id == o.artifact {
			o.link = ""
		}
		o.sets(t, in)
		if in.Removed {
			m.gone, o.given[to] = true, nil
			return
		}
		m.now = in.Role
		return
	}
}

func (o *order) takeCopyBack(t *testing.T) {
	t.Helper()
	to := o.either("@"+o.baoName, o.fresh)
	if m := o.sentTo[to]; m != nil && !o.anaGone {
		must(t, o.sharing.RemoveCopy(t.Context(), o.ana, o.copies[to]))
		m.gone, o.sentTo[to] = true, nil
	}
}

func (o *order) stop(t *testing.T) {
	t.Helper()
	to := o.either(o.baoMail(), o.fresh)
	must(t, o.accounts.StopInvitesTo(t.Context(), to))
	o.stopped[to] = true
}

func (o *order) suspend(t *testing.T) {
	t.Helper()
	if o.rnd.IntN(2) == 0 && !o.anaGone {
		o.anaOut = !o.anaOut
		o.suspends(t, o.ana, o.anaOut)
	} else if !o.baoGone {
		o.baoOut = !o.baoOut
		o.suspends(t, o.bao, o.baoOut)
	}
}

func (o *order) remove(t *testing.T) {
	t.Helper()
	switch n := o.rnd.IntN(4); {
	case n < 2 && !o.deleted && !o.anaGone:
		must(t, o.library.Delete(t.Context(), o.ana, o.artifact))
		o.deleted = true
		for _, m := range o.mails {
			m.gone = m.gone || m.role != ""
		}
	case n == 2 && !o.anaGone:
		o.deletes(t, o.ana)
		o.anaGone = true
	case n == 3 && !o.baoGone:
		o.deletes(t, o.bao)
		o.baoGone = true
	}
}

func (o *order) block(t *testing.T) {
	t.Helper()
	if o.anaGone || o.baoGone {
		return
	}
	by, whom := o.ana, o.bao
	if o.rnd.IntN(2) == 0 {
		by, whom = whom, by
	}
	must(t, o.sharing.Block(t.Context(), by, string(whom), true))
	o.blocked = true
}

// step does one thing. What happens often is there more than once.
func (o *order) step(t *testing.T) {
	t.Helper()
	steps := []struct {
		name string
		do   func(*testing.T)
	}{
		{"give", o.giveOne}, {"give", o.giveOne}, {"give", o.giveOne}, {"send", o.sendOne}, {"send", o.sendOne},
		{"role", func(t *testing.T) { o.change(t, sharing.PersonSet{Role: o.role()}) }},
		{"role", func(t *testing.T) { o.change(t, sharing.PersonSet{Role: o.role()}) }},
		{"take back", func(t *testing.T) { o.change(t, sharing.PersonSet{Removed: true}) }},
		{"take the copy back", o.takeCopyBack}, {"stop", o.stop}, {"suspend", o.suspend}, {"suspend", o.suspend},
		{"delete", o.remove}, {"block", o.block},
		{"mail server", func(*testing.T) { o.mail.away.Store(!o.mail.away.Load()) }},
		{"mail server", func(*testing.T) { o.mail.away.Store(!o.mail.away.Load()) }},
	}
	s := steps[o.rnd.IntN(len(steps))]
	o.did = append(o.did, s.name)
	s.do(t)
	o.settle(t)
	if o.rnd.IntN(3) == 0 {
		o.did = append(o.did, "wait")
		time.Sleep(time.Duration(o.rnd.IntN(45)) * time.Second)
		o.settle(t)
	}
}

// perWorld is how many orders one database gets: they stay quick that way.
const perWorld = 200

// Orders runs n random orders of things that happen to what is shared, with a
// mail server that comes and goes. What goes out is true at that moment, what
// was true all along goes out, and nothing twice. The worlds run at once when
// open gives each a database of its own (ownDatabase).
func Orders(t *testing.T, n int, ownDatabase bool, open func(*testing.T) storetest.Store) {
	for from := 0; from < n; from += perWorld {
		t.Run(fmt.Sprintf("from %d", from), func(t *testing.T) {
			if ownDatabase {
				t.Parallel()
			}
			synctest.Test(t, func(t *testing.T) { orders(t, newWorld(t, open(t)), from, min(perWorld, n-from)) })
		})
	}
}

func orders(t *testing.T, w *world, from, n int) {
	t.Helper()
	tries, wrote, came := w.mail.tries.Load(), 0, 0
	for i := from; i < from+n && !t.Failed(); i++ {
		o := &order{scene: w.scene(t), rnd: rand.New(rand.NewPCG(42, uint64(i))), //nolint:gosec // the same orders each time
			given: map[string]*waiting{}, sentTo: map[string]*waiting{}, copies: map[string]string{}, stopped: map[string]bool{}, seen: len(w.mail.took())}
		o.atAddress = o.rnd.IntN(2) == 0
		w.mail.away.Store(o.rnd.IntN(4) > 0)
		for range 10 {
			o.step(t)
		}
		w.mail.away.Store(false)
		time.Sleep(10 * time.Minute)
		o.settle(t)
		for _, m := range o.mails {
			wrote, came = wrote+1, came+m.came
			if !m.wrong && m.came != 1 {
				t.Errorf("order %d %v: an email that was true all along is missing: %+v", i, o.did, *m)
			}
		}
	}
	w.sharing.FinishMail()
	t.Logf("%d orders: %d emails written, %d tries, %d went out", n, wrote, w.mail.tries.Load()-tries, came)
	if came < n/4 || came == wrote {
		t.Error("these orders show little")
	}
}
