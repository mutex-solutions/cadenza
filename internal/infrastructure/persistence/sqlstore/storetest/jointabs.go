// One browser that joins with an invite link in two tabs, at the same moment too, makes one account.

package storetest

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// beforeJoin runs then once, in a join that has found the link open and
// written nothing yet.
type beforeJoin struct {
	access.Store
	then atomic.Pointer[func()]
}

func (s *beforeJoin) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return s.Store.InTx(ctx, func(r access.Repo) error {
		if then := s.then.Swap(nil); then != nil {
			(*then)()
		}
		return fn(r)
	})
}

type joinWorld struct {
	s     Store
	over  *beforeJoin
	accs  *account.Service
	sg    *access.Signin
	token string
}

func newJoinWorld(t *testing.T, s Store, people int) *joinWorld {
	t.Helper()
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Role: account.RoleAdmin, CreatedAt: t0}))
	w := &joinWorld{s: s, over: &beforeJoin{Store: s.Access()}, accs: adminService(s, s.Account())}
	w.sg = access.NewSignin(access.SigninDeps{Store: w.over, Clock: kernel.NewFakeClock(t0), Pub: eventlog.NewBus(0),
		BaseURL: "https://cadenza.test", Invites: w.accs, Local: func() bool { return false }})
	w.link(t, people)
	return w
}

func (w *joinWorld) link(t *testing.T, people int) {
	t.Helper()
	l, err := w.accs.NewInviteLink(ctx, owner, "https://cadenza.test", account.InviteLinkInput{People: people})
	must(t, err)
	_, w.token, _ = strings.Cut(l.Link, "#token=")
}

func (w *joinWorld) join(browser string) (access.Grant, error) {
	g, _, err := w.sg.JoinByLink(ctx, access.Client{IP: "203.0.113.7", Binding: browser}, access.LinkSignup{Token: w.token, Name: "Bo"})
	return g, err
}

// members counts the accounts joining made.
func (w *joinWorld) members(t *testing.T) int {
	t.Helper()
	all, err := w.s.Account().ListAccounts(ctx)
	must(t, err)
	return len(all) - 1
}

// JoinInTwoTabs has a browser press Join in two tabs: the second found the link
// open when the first one comes. between runs the first press then: to its end
// where two can write at once.
func JoinInTwoTabs(t *testing.T, open func(t *testing.T) Store, between func(press func())) {
	browser := strings.Repeat("b", 43)
	for _, people := range []int{1, 3} {
		t.Run(fmt.Sprintf("a link for %d, one after the other's look", people), func(t *testing.T) {
			w := newJoinWorld(t, open(t), people)
			type answer struct {
				g   access.Grant
				err error
			}
			first := make(chan answer, 1)
			then := func() {
				between(func() {
					g, err := w.join(browser)
					first <- answer{g, err}
				})
			}
			w.over.then.Store(&then)
			second, err := w.join(browser)
			one := <-first
			if err != nil || one.err != nil {
				t.Fatalf("first %v, second %v: want both in", one.err, err)
			}
			if n := w.members(t); n != 1 || one.g.Token != second.Token {
				t.Errorf("%d accounts, same session: %v; want one account for both", n, one.g.Token == second.Token)
			}
		})
		t.Run(fmt.Sprintf("a link for %d, many at once", people), func(t *testing.T) {
			w := newJoinWorld(t, open(t), people)
			tokens, errs := make([]string, raceCalls), make([]error, raceCalls)
			parallel(func(i int) {
				g, err := w.join(browser)
				tokens[i], errs[i] = g.Token, err
			})
			for i := range tokens {
				if errs[i] != nil || tokens[i] != tokens[0] {
					t.Fatalf("press %d: %v, same session: %v; want all in one", i, errs[i], tokens[i] == tokens[0])
				}
			}
			if n := w.members(t); n != 1 {
				t.Errorf("%d accounts, want 1", n)
			}
		})
	}
	t.Run("two browsers", func(t *testing.T) {
		w := newJoinWorld(t, open(t), 3)
		errs := make([]error, raceCalls)
		parallel(func(i int) { _, errs[i] = w.join(strings.Repeat(string(rune('b'+i%2)), 43)) })
		for i, err := range errs {
			if err != nil {
				t.Fatalf("press %d: %v", i, err)
			}
		}
		if n := w.members(t); n != 2 {
			t.Errorf("%d accounts, want one for each browser", n)
		}
	})
}
