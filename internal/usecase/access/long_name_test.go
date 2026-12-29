package access_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit/memuse"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// countedWrites counts the transactions of a store.
type countedWrites struct {
	access.Store
	n int
}

func (c *countedWrites) InTx(ctx context.Context, fn func(access.Repo) error) error {
	c.n++
	return c.Store.InTx(ctx, fn)
}

// A name of a megabyte costs little, whoever sends it, and a link that is no
// use never takes the database's writer.
func TestAVeryLongNameCostsLittle(t *testing.T) {
	e := newSigninEnv(t)
	_, err := e.Accounts.SetMode(ctx, e.owner.Owner, account.ModePublic)
	must(t, err)
	writes := &countedWrites{Store: e.Store.Access()}
	sg := access.NewSignin(access.SigninDeps{Store: writes, Clock: e.Clock, Pub: e.Bus, BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts})
	link, err := sg.NewInviteLink(ctx, e.owner.Owner, account.InviteLinkInput{})
	must(t, err)
	name := strings.Repeat("a ", 500_000)
	join := func(token string) error {
		_, _, err := sg.JoinByLink(ctx, browser(), access.LinkSignup{Token: token, Name: name})
		return err
	}
	for what, run := range map[string]func() error{
		"a device":     func() error { _, err := e.Access.RequestDevice(ctx, access.DeviceAsk{Name: name}); return err },
		"a computer":   func() error { _, err := e.Access.PairStart(ctx, name, access.PairOrigin{}); return err },
		"a new member": func() error { return join(strings.TrimPrefix(link.Link, e.BaseURL+"/signin/email#token=")) },
		"a used-up link": func() error {
			if err := join("cz_join_none"); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("a link that is no use: %v", err)
			}
			return nil
		},
	} {
		if n := memuse.Of(func() { err = run() }); err != nil || n > 5<<20 {
			t.Errorf("%s with a long name: %d KB, %v", what, n>>10, err)
		}
	}
	// A refused link need not split even the first part of the name into words.
	n := memuse.Of(func() {
		for range 32 {
			err = e.Accounts.CheckJoin(ctx, "cz_join_none", name)
		}
	})
	if !kernel.Is(err, kernel.KindNotFound) || n > 2<<20 {
		t.Errorf("checking refused links: %d KB, %v", n>>10, err)
	}
	writes.n = 0
	if err := join("cz_join_none"); !kernel.Is(err, kernel.KindNotFound) || writes.n != 0 {
		t.Errorf("a link that is no use: %v after %d transactions", err, writes.n)
	}
}
