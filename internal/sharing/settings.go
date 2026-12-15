package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// People is Settings → People (R63).
func (s *Service) People(ctx context.Context, owner kernel.OwnerID) (spec.PeopleSettings, error) {
	p, err := s.store.GetProfile(ctx, owner)
	if err != nil {
		return spec.PeopleSettings{}, err
	}
	contacts, err := s.store.ListContacts(ctx, owner)
	if err != nil {
		return spec.PeopleSettings{}, err
	}
	blocked, err := s.store.ListBlocked(ctx, owner)
	if err != nil {
		return spec.PeopleSettings{}, err
	}
	return spec.PeopleSettings{Handle: p.Handle, Name: p.Name, Email: p.Email, WhoCanSend: p.WhoCanSend,
		Contacts: s.people(contacts, nil), Blocked: s.people(blocked, nil)}, nil
}

func (s *Service) people(ps []Profile, contacts []Profile) []spec.Person {
	out := make([]spec.Person, 0, len(ps))
	for _, p := range ps {
		out = append(out, spec.Person{ID: string(p.Owner), Handle: p.Handle, Name: p.Name, Server: s.server(), LooksLike: LooksLike(p, contacts)})
	}
	return out
}

// SetPeople changes your handle, name, email or who can send to you.
func (s *Service) SetPeople(ctx context.Context, owner kernel.OwnerID, in spec.PeopleInput) (spec.PeopleSettings, error) {
	p, err := s.store.GetProfile(ctx, owner)
	if err != nil {
		return spec.PeopleSettings{}, err
	}
	if err := p.Apply(in); err != nil {
		return spec.PeopleSettings{}, err
	}
	if err := s.store.SaveProfile(ctx, p); err != nil {
		return spec.PeopleSettings{}, err
	}
	return s.People(ctx, owner)
}

// Person is everything with one person (R79).
func (s *Service) Person(ctx context.Context, owner kernel.OwnerID, id string) (spec.PersonPage, error) {
	person := kernel.OwnerID(id)
	contacts, err := s.store.ListContacts(ctx, owner)
	if err != nil {
		return spec.PersonPage{}, err
	}
	who, err := s.person(ctx, person, contacts)
	if err != nil {
		return spec.PersonPage{}, err
	}
	page := spec.PersonPage{Person: who, Sent: []spec.SentCopy{}}
	sent, err := s.store.ListSentTo(ctx, owner, person)
	if err != nil {
		return spec.PersonPage{}, err
	}
	for i := range sent {
		w, err := s.sentWire(ctx, &sent[i], "")
		if err != nil {
			return spec.PersonPage{}, err
		}
		page.Sent = append(page.Sent, w)
	}
	received, err := s.Shared(ctx, owner, id)
	if err != nil {
		return spec.PersonPage{}, err
	}
	page.Received = received.Items
	if page.Always, err = s.store.IsContact(ctx, owner, person); err != nil {
		return spec.PersonPage{}, err
	}
	page.Blocked, err = s.store.IsBlocked(ctx, owner, person)
	return page, err
}

// Always accepts from a person from now on, or (on false) asks first again.
func (s *Service) Always(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	if !on {
		return s.store.RemoveContact(ctx, owner, kernel.OwnerID(id))
	}
	if err := s.known(ctx, id); err != nil {
		return err
	}
	return s.store.AddContact(ctx, owner, kernel.OwnerID(id), s.clock.Now())
}

// Block blocks a person: what they sent you disappears and stops (R71);
// on false, unblocks them. What a block removed stays removed.
func (s *Service) Block(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	person := kernel.OwnerID(id)
	if !on {
		return s.store.RemoveBlock(ctx, owner, person)
	}
	if err := s.known(ctx, id); err != nil {
		return err
	}
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.AddBlock(ctx, owner, person, now); err != nil {
			return err
		}
		if err := r.RemoveContact(ctx, owner, person); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, person, "", func(o *Recipient) { o.Hide(now) })
	})
}

// known checks a person id names an account with a profile here.
func (s *Service) known(ctx context.Context, id string) error {
	if id == "" || len(id) > kernel.MaxIDBytes {
		return kernel.NotFound("no such person")
	}
	_, err := s.store.GetProfile(ctx, kernel.OwnerID(id))
	return err
}
