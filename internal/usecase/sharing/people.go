package sharing

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// People is Settings → People.
func (s *Service) People(ctx context.Context, owner kernel.OwnerID) (PeopleSettings, error) {
	p, err := s.keep(ctx, owner, "")
	if err != nil {
		return PeopleSettings{}, err
	}
	names, err := s.names(ctx, &p)
	if err != nil {
		return PeopleSettings{}, err
	}
	v, err := s.viewer(ctx, owner)
	if err != nil {
		return PeopleSettings{}, err
	}
	contacts := v.contacts
	blocked, err := s.d.Store.ListBlocked(ctx, owner)
	if err != nil {
		return PeopleSettings{}, err
	}
	sentTo, err := s.sentTo(ctx, owner, contacts, blocked)
	if err != nil {
		return PeopleSettings{}, err
	}
	v.contacts = nil // these lists are the people themselves, so none is flagged as looking like one
	return PeopleSettings{Handle: p.Handle, Name: p.Name, Email: p.Email, WhoCanSend: p.WhoCanSend, Names: names,
		Contacts: v.people(contacts), Blocked: v.people(blocked), SentTo: v.people(sentTo)}, nil
}

// sentTo is the people here who still hold a copy from owner, the one sent
// to last first, without those already listed: the way to their page before
// they have sent anything back. Someone reached by email is left out, so a
// send never shows which handle an address has.
func (s *Service) sentTo(ctx context.Context, owner kernel.OwnerID, listed ...[]sharingdomain.Profile) ([]sharingdomain.Profile, error) {
	sent, err := s.d.Store.ListActiveSent(ctx, owner, "")
	if err != nil {
		return nil, err
	}
	seen := map[kernel.OwnerID]bool{}
	for _, l := range listed {
		for _, p := range l {
			seen[p.Owner] = true
		}
	}
	var ids []kernel.OwnerID
	for i := range sent {
		x := &sent[i]
		if x.Recipient == "" || seen[x.Recipient] || sharingdomain.ByEmail(x.To) {
			continue
		}
		seen[x.Recipient] = true
		ids = append(ids, x.Recipient)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	profiles, err := s.d.Store.Profiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]sharingdomain.Profile, len(ids))
	for i, id := range ids {
		out[i] = profiles[id]
	}
	return out, nil
}

func (v *viewer) people(ps []sharingdomain.Profile) []Person {
	out := make([]Person, 0, len(ps))
	for _, p := range ps {
		out = append(out, v.person(p))
	}
	return out
}

// SetPeople changes your handle, name, email or who can send to you.
func (s *Service) SetPeople(ctx context.Context, owner kernel.OwnerID, in PeopleInput) (PeopleSettings, error) {
	handle := ""
	if in.Handle != nil {
		var err error
		if handle, err = sharingdomain.HandleOf(*in.Handle); err != nil {
			return PeopleSettings{}, err
		}
	}
	err := s.changeProfile(ctx, owner, func(r Repo, p *sharingdomain.Profile) error {
		if err := p.Apply(sharingdomain.ProfileChange{Name: textform.Name(in.Name), Email: in.Email, WhoCanSend: in.WhoCanSend, Seen: in.HandleSeen}); err != nil || handle == "" {
			return err
		}
		if in.HandleFirst != nil && *in.HandleFirst && p.Handle != "" {
			return nil // chosen elsewhere meanwhile: a first choice never renames
		}
		return s.claimHandle(ctx, r, p, handle)
	})
	if err != nil {
		return PeopleSettings{}, err
	}
	return s.People(ctx, owner)
}

// Person is everything with one person.
func (s *Service) Person(ctx context.Context, owner kernel.OwnerID, id string) (PersonPage, error) {
	person := kernel.OwnerID(id)
	v, err := s.viewer(ctx, owner)
	if err != nil {
		return PersonPage{}, err
	}
	who, err := s.person(ctx, person, v)
	if err != nil {
		return PersonPage{}, err
	}
	page := PersonPage{Person: who, Sent: []SentCopy{}}
	sent, err := s.sentByHandle(ctx, owner, person)
	if err != nil {
		return PersonPage{}, err
	}
	for i := range sent {
		w, err := s.sentWire(ctx, &sent[i], "")
		if err != nil {
			return PersonPage{}, err
		}
		page.Sent = append(page.Sent, w)
	}
	received, err := s.receivedItems(ctx, owner, id, s.d.Store.ListShared, v)
	if err != nil {
		return PersonPage{}, err
	}
	page.Received = received.Items
	if page.Always, err = s.d.Store.IsContact(ctx, owner, person); err != nil {
		return PersonPage{}, err
	}
	page.Blocked, err = s.d.Store.IsBlocked(ctx, owner, person)
	return page, err
}

// sentByHandle is what owner sent person by handle. What went to an email is
// left out: a person's page must not show which email is theirs.
func (s *Service) sentByHandle(ctx context.Context, owner, person kernel.OwnerID) ([]sharingdomain.Sent, error) {
	sent, err := s.d.Store.ListSentTo(ctx, owner, person)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(sent, func(x sharingdomain.Sent) bool { return sharingdomain.ByEmail(x.To) }), nil
}

// Always accepts from a person from now on, or (on false) asks first again.
func (s *Service) Always(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	if !on {
		return s.d.Store.RemoveContact(ctx, owner, kernel.OwnerID(id))
	}
	if err := s.known(ctx, id); err != nil {
		return err
	}
	if _, err := s.keep(ctx, owner, ""); err != nil {
		return err
	}
	person, now := kernel.OwnerID(id), s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := library.LockBoth(ctx, r, owner, person); err != nil {
			return err
		}
		if err := r.AddContact(ctx, owner, person, now); err != nil {
			return err
		}
		if err := s.acceptWaiting(ctx, r, rec, owner, person, now); err != nil {
			return err
		}
		if err := s.eachFrom(ctx, r, owner, person, "", func(o *sharingdomain.Recipient) { o.Delivered = true }); err != nil {
			return err
		}
		// Whoever comes in to an artifact is seen by the others in it.
		_, err := s.goLive(ctx, r, owner, "")
		return err
	})
}

// Block blocks a person: what they sent you disappears and stops, and every
// artifact shared between the two of you closes to the other one. On false it
// unblocks them, and gives nothing back.
func (s *Service) Block(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	person := kernel.OwnerID(id)
	if !on {
		return s.d.Store.RemoveBlock(ctx, owner, person)
	}
	if err := s.known(ctx, id); err != nil {
		return err
	}
	now := s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := library.LockBoth(ctx, r, owner, person); err != nil {
			return err
		}
		return s.block(ctx, r, rec, owner, person, now)
	})
}

// block is Block inside a transaction that holds both accounts.
func (s *Service) block(ctx context.Context, r Repo, rec *recorder, owner, person kernel.OwnerID, now time.Time) error {
	if err := r.AddBlock(ctx, owner, person, now); err != nil {
		return err
	}
	if err := endSharedBetween(ctx, r, rec, owner, person, now); err != nil {
		return err
	}
	if err := r.RemoveContact(ctx, owner, person); err != nil {
		return err
	}
	return s.eachFrom(ctx, r, owner, person, "", func(o *sharingdomain.Recipient) { o.Hide(now) })
}

// known checks a person id names an account with a profile here.
func (s *Service) known(ctx context.Context, id string) error {
	if id == "" || len(id) > kernel.MaxIDBytes {
		return kernel.NotFound("no such person")
	}
	_, err := s.d.Accounts.Get(ctx, kernel.OwnerID(id))
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("no such person")
	}
	return err
}
