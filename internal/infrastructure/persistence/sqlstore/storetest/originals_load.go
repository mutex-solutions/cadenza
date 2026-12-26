package storetest

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// BenchmarkSharedSave is one change by the owner, stored and handed to the
// live streams, of an artifact nobody, one or a hundred other people are on.
// "alone" writes the owner's row only, which is what a change cost before
// there were other people.
func BenchmarkSharedSave(b *testing.B, s Store) {
	mustB := func(err error) {
		if err != nil {
			b.Helper()
			b.Fatal(err)
		}
	}
	mustB(s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: t0}))
	bus := eventlog.NewBus(0)
	people := make([]kernel.OwnerID, 100)
	for i := range people {
		people[i] = kernel.OwnerID(fmt.Sprintf("o_p%03d", i))
		mustB(s.Account().CreateAccount(ctx, &account.Account{ID: people[i], Email: string(people[i]) + "@example.com", Role: account.RoleMember, CreatedAt: t0}))
		stream := bus.SubscribeTo(people[i], 256)
		defer stream.Close()
		go func() {
			for range stream.C { // a stream that only reads
			}
		}()
	}
	for _, n := range []int{-1, 0, 1, 100} {
		th := library.NewThread(library.Actor{Owner: owner, SessionID: "s_1", MachineID: "m_1"}, "Plan", t0)
		mustB(s.Library().CreateThread(ctx, th))
		for _, who := range people[:max(n, 0)] {
			p := opened(owner, th.ID, who)
			p.Role = librarydomain.RoleEdit
			mustB(s.Sharing().SaveSharePerson(ctx, p))
		}
		name := fmt.Sprintf("people=%d", n)
		if n < 0 {
			name = "alone"
		}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				t := bus.Batch()
				mustB(eventlog.InTx(ctx, t, s.Library().InTx, func(r library.Repo) error {
					locked, err := r.GetThreadForUpdate(ctx, owner, th.ID)
					if err != nil {
						return err
					}
					if err := r.UpdateThread(ctx, locked); err != nil {
						return err
					}
					e := eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventArtifactRenamed, ThreadID: th.ID, RefID: th.ID, At: t0}
					if n < 0 {
						return r.AppendEvent(ctx, &e)
					}
					_, err = t.Append(ctx, r, e)
					return err
				}))
			}
		})
	}
}
