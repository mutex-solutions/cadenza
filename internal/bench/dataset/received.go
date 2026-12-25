package dataset

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	// senders is how many people send the owner copies.
	senders = 6
	// twiceEvery is how often an artifact reaches the owner twice, sent to
	// their handle and to their email: the library shows one of the copies.
	twiceEvery  = 10
	ownerHandle = "bench-owner"
	// copyParagraphs makes a copy's content about 4 KB.
	copyParagraphs = 10
)

// person is someone the owner always accepts from, and the key their own
// server sends with.
type person struct {
	name string
	key  *sharingdomain.HostKey
}

// meetPeople gives the owner a handle and makes the accounts that send to them.
func (b *builder) meetPeople(ctx context.Context) error {
	if b.m.Shape.Received == 0 {
		return nil
	}
	handle := ownerHandle
	if _, err := b.s.sharing.SetPeople(ctx, b.owner, sharing.PeopleInput{Handle: &handle}); err != nil {
		return err
	}
	for i := range senders {
		p := person{name: fmt.Sprintf("teammate-%d", i+1)}
		a, err := b.s.account.Create(ctx, account.NewAccount{Name: p.name, Email: p.name + "@bench.invalid"})
		if err != nil {
			return err
		}
		if err := b.s.sharing.Always(ctx, b.owner, string(a.ID), true); err != nil {
			return err
		}
		made, err := b.s.sharing.AddHostKey(ctx, a.ID, p.name+"'s server")
		if err != nil {
			return err
		}
		if p.key, err = b.s.sharing.AuthenticateHostKey(ctx, made.Key); err != nil {
			return err
		}
		b.people = append(b.people, p)
	}
	return nil
}

// receiveUntil delivers copies until the owner has received n artifacts.
// It draws nothing from the random source and leaves the clock alone, so the
// owner's own artifacts are the same with and without copies.
func (b *builder) receiveUntil(ctx context.Context, n int) error {
	for ; b.received < n; b.received++ {
		times := 1
		if b.received%twiceEvery == 0 {
			times = 2
		}
		for range times {
			if err := b.receive(ctx, b.received); err != nil {
				return fmt.Errorf("received copy %d: %w", b.received, err)
			}
			b.m.Counts.Copies++
		}
	}
	return nil
}

func (b *builder) receive(ctx context.Context, i int) error {
	from := b.people[i%len(b.people)]
	title := fmt.Sprintf("%s %s from %s (#%d)", verbs[i%len(verbs)], objects[i%len(objects)], from.name, i)
	now := kernel.Millis(b.s.clock.Now())
	body := strings.Repeat("What changed on this screen, why it had to, and what is left to check before it ships. "+
		"The numbers are from last week's run and hold for both apps.\n\n", copyParagraphs)
	_, err := b.s.sharing.Receive(ctx, from.key, sharing.IncomingCopy{Audience: sharingdomain.AudiencePerson, To: "@" + ownerHandle,
		Content: sharing.CopyContent{Title: title, Kind: "post", Version: 1, Summary: body,
			Post: library.PostView{ID: fmt.Sprintf("p_received%d", i), Seq: 1, Title: title, Attachments: []library.AttachmentView{}, CreatedAt: now}},
		Origin: sharing.CopyOrigin{Source: "https://" + from.name + ".bench.invalid", ArtifactID: fmt.Sprintf("t_received%d", i), Version: 1, At: now}})
	return err
}
