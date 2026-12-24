package sharing

import (
	"context"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// People is Settings → People.
func (s *Service) People(ctx context.Context, owner kernel.OwnerID) (PeopleSettings, error) {
	p, err := s.d.Store.GetProfile(ctx, owner)
	if err != nil {
		return PeopleSettings{}, err
	}
	contacts, err := s.d.Store.ListContacts(ctx, owner)
	if err != nil {
		return PeopleSettings{}, err
	}
	blocked, err := s.d.Store.ListBlocked(ctx, owner)
	if err != nil {
		return PeopleSettings{}, err
	}
	sentTo, err := s.sentTo(ctx, owner, contacts, blocked)
	if err != nil {
		return PeopleSettings{}, err
	}
	return PeopleSettings{Handle: p.Handle, Name: p.Name, Email: p.Email, WhoCanSend: p.WhoCanSend,
		Contacts: s.people(contacts, nil), Blocked: s.people(blocked, nil), SentTo: s.people(sentTo, nil)}, nil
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
	var out []sharingdomain.Profile
	for i := range sent {
		x := &sent[i]
		if x.Recipient == "" || seen[x.Recipient] || byEmail(x.To) {
			continue
		}
		seen[x.Recipient] = true
		p, err := s.d.Store.GetProfile(ctx, x.Recipient)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) people(ps []sharingdomain.Profile, contacts []sharingdomain.Profile) []Person {
	out := make([]Person, 0, len(ps))
	for _, p := range ps {
		out = append(out, personView(p, s.server(), contacts))
	}
	return out
}

// SetPeople changes your handle, name, email or who can send to you.
func (s *Service) SetPeople(ctx context.Context, owner kernel.OwnerID, in PeopleInput) (PeopleSettings, error) {
	p, err := s.d.Store.GetProfile(ctx, owner)
	if err != nil {
		return PeopleSettings{}, err
	}
	if err := p.Apply(sharingdomain.ProfileChange(in)); err != nil {
		return PeopleSettings{}, err
	}
	if err := s.d.Store.SaveProfile(ctx, p); err != nil {
		return PeopleSettings{}, err
	}
	return s.People(ctx, owner)
}

// Person is everything with one person.
func (s *Service) Person(ctx context.Context, owner kernel.OwnerID, id string) (PersonPage, error) {
	person := kernel.OwnerID(id)
	contacts, err := s.d.Store.ListContacts(ctx, owner)
	if err != nil {
		return PersonPage{}, err
	}
	who, err := s.person(ctx, person, contacts)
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
	received, err := s.Shared(ctx, owner, id)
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
	return slices.DeleteFunc(sent, func(x sharingdomain.Sent) bool { return byEmail(x.To) }), nil
}

// Always accepts from a person from now on, or (on false) asks first again.
func (s *Service) Always(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	if !on {
		return s.d.Store.RemoveContact(ctx, owner, kernel.OwnerID(id))
	}
	if err := s.known(ctx, id); err != nil {
		return err
	}
	person, now := kernel.OwnerID(id), s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.LockOwner(ctx, person); err != nil {
			return err
		}
		if err := r.AddContact(ctx, owner, person, now); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, person, "", func(o *sharingdomain.Recipient) { o.Delivered = true })
	})
}

// Block blocks a person: what they sent you disappears and stops;
// on false, unblocks them. What a block removed stays removed.
func (s *Service) Block(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	person := kernel.OwnerID(id)
	if !on {
		return s.d.Store.RemoveBlock(ctx, owner, person)
	}
	if err := s.known(ctx, id); err != nil {
		return err
	}
	now := s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.LockOwner(ctx, person); err != nil {
			return err
		}
		if err := r.AddBlock(ctx, owner, person, now); err != nil {
			return err
		}
		if err := r.RemoveContact(ctx, owner, person); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, person, "", func(o *sharingdomain.Recipient) { o.Hide(now) })
	})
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

// byEmail reports whether a send was addressed to an email, not a handle.
func byEmail(to string) bool {
	to = strings.TrimSpace(to)
	return strings.Contains(to, "@") && !strings.HasPrefix(to, "@")
}
