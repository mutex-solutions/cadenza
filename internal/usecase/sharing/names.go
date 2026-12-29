package sharing

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

// Whom the people field offers (Names.PeopleField).
const (
	OffersEverybody = "everybody"
	OffersKnown     = "known"
)

// peopleAtOnce is how many people a search reads at once: enough for a full
// list, and some who are left out of it.
const peopleAtOnce = 2 * sharingdomain.HandlesOffered

// names is what the owner's own apps show of their handle; nothing in Local
// mode, where nobody else is.
func (s *Service) names(ctx context.Context, p *sharingdomain.Profile) (Names, error) {
	if !s.publicMode() {
		return Names{}, nil
	}
	now := s.d.Clock.Now()
	n := Names{PeopleField: OffersKnown, Suggested: p.Kept, SuggestedFrom: p.KeptFrom, HandleTaken: p.Taken}
	if s.d.OffersEverybody {
		n.PeopleField = OffersEverybody
	}
	if p.Handle == "" && !p.Asked {
		invited, err := s.invitedToSomething(ctx, p.Owner)
		if err != nil {
			return Names{}, err
		}
		n.AskHandle = !invited
	}
	if at := p.ChangeHandleAt(now); !at.IsZero() {
		n.HandleChangeAt = kernel.Millis(at)
	}
	old, err := s.d.Store.OldHandles(ctx, p.Owner)
	if err != nil {
		return Names{}, err
	}
	for i := range old {
		if o := &old[i]; o.Why == sharingdomain.HandleChanged && o.Held(now) {
			n.OldHandles = append(n.OldHandles, OldHandle{Handle: o.Handle, Until: kernel.Millis(o.Until)})
		}
	}
	return n, nil
}

// invitedToSomething reports whether something somebody sent waits for
// owner's address. Then they came for that, and its card says their handle.
func (s *Service) invitedToSomething(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	a, err := s.d.Accounts.Get(ctx, owner)
	if err != nil || a.Email == "" {
		return false, err
	}
	return s.d.Store.OpenShareInviteTo(ctx, a.Email, s.d.Clock.Now())
}

// FindPeople is who the people field offers for q: those the owner knows
// first, then, where the server says so, everyone with a live handle. It
// never shows an email, and finds nobody by one. Suspended people, those the
// owner blocked and those who blocked the owner and changed their handle
// since are left out.
func (s *Service) FindPeople(ctx context.Context, owner kernel.OwnerID, q string) (PeopleFound, error) {
	out := PeopleFound{People: []FoundPerson{}}
	words := searchtext.Words(searchtext.Plain(q))
	if !s.publicMode() || sharingdomain.ByEmail(q) || len(words) == 0 && strings.Trim(q, " @") != "" {
		return out, nil
	}
	v, err := s.viewer(ctx, owner)
	if err != nil {
		return PeopleFound{}, err
	}
	blocked, err := s.d.Store.ListBlocked(ctx, owner)
	if err != nil {
		return PeopleFound{}, err
	}
	skip := map[kernel.OwnerID]bool{owner: true}
	for _, p := range blocked {
		skip[p.Owner] = true
	}
	for p, b := range v.blockers {
		if b.Moved {
			skip[p] = true
		}
	}
	known, err := s.d.Store.KnownPeople(ctx, owner)
	if err != nil {
		return PeopleFound{}, err
	}
	s.offer(&out, v, known, words, skip, true)
	if !s.d.OffersEverybody || len(out.People) == sharingdomain.HandlesOffered {
		return out, nil
	}
	err = s.offerEverybody(ctx, &out, v, owner, words, skip)
	return out, err
}

// offerEverybody adds people with a live handle until the list is full.
func (s *Service) offerEverybody(ctx context.Context, out *PeopleFound, v *viewer, owner kernel.OwnerID, words []string, skip map[kernel.OwnerID]bool) error {
	for after := ""; ; {
		some, err := s.d.Store.FindPeople(ctx, owner, words, after, peopleAtOnce)
		if err != nil {
			return err
		}
		s.offer(out, v, some, words, skip, false)
		if len(some) < peopleAtOnce || len(out.People) == sharingdomain.HandlesOffered {
			return nil
		}
		after = some[len(some)-1].Handle
	}
}

// offer adds the people who match words, and marks them in skip.
func (s *Service) offer(out *PeopleFound, v *viewer, people []sharingdomain.Profile, words []string, skip map[kernel.OwnerID]bool, known bool) {
	for _, p := range people {
		if len(out.People) == sharingdomain.HandlesOffered {
			return
		}
		p = v.known(p)
		if strings.Contains(p.Name, "@") {
			p.Name = "" // somebody wrote their address there
		}
		if skip[p.Owner] || s.suspended(p.Owner) || !matches(p, words) {
			continue
		}
		skip[p.Owner] = true
		who := v.person(p)
		if p.Name == "" {
			who.Name = ""
		}
		out.People = append(out.People, FoundPerson{ID: who.ID, Handle: who.Handle, Name: who.Name, Known: known, Was: who.Was, WasUntil: who.WasUntil})
	}
}

// matches reports whether each word starts a word of the person's handle or
// name, whatever their accents.
func matches(p sharingdomain.Profile, words []string) bool {
	theirs := searchtext.Words(searchtext.Plain(p.Handle + " " + p.Name))
	for _, w := range words {
		if !slices.ContainsFunc(theirs, func(t string) bool { return strings.HasPrefix(t, w) }) {
			return false
		}
	}
	return true
}

// HostHandle is how the owner appears on one of their sources, which their
// app shows before a send goes through it.
func (s *Service) HostHandle(ctx context.Context, owner kernel.OwnerID, hostID string) (SourceHandle, error) {
	h, err := s.host(ctx, s.d.Store, owner, hostID)
	if err != nil {
		return SourceHandle{}, err
	}
	if err := s.checkHosted(h.URL); err != nil {
		return SourceHandle{}, err
	}
	if s.isHere(h.URL) {
		k, err := s.AuthenticateHostKey(ctx, h.Key)
		if err != nil {
			return SourceHandle{}, err
		}
		return s.IncomingHandle(ctx, k)
	}
	old := SourceHandle{Server: hostOf(h.URL)}
	if s.d.NameReader == nil {
		return old, nil
	}
	leave, err := s.asking.enter(ctx, owner)
	if err != nil {
		return SourceHandle{}, err
	}
	defer leave()
	out, err := s.d.NameReader.SourceHandle(ctx, Conn{URL: h.URL, Key: h.Key})
	s.refused.hear(h.Key, err)
	if kernel.Is(err, kernel.KindNotFound) {
		return old, nil
	}
	return out, err
}

// IncomingHandle is how the account of a host key appears here.
func (s *Service) IncomingHandle(ctx context.Context, k *sharingdomain.HostKey) (SourceHandle, error) {
	if err := s.checkActive(k.Owner); err != nil {
		return SourceHandle{}, err
	}
	p, err := s.keep(ctx, k.Owner, "")
	return SourceHandle{Handle: p.Handle, Suggested: p.Kept, SuggestedFrom: p.KeptFrom, Server: s.server()}, err
}

// viewer is what somebody may learn of the people they see: which look like
// their contacts, and which handles the people they know had before. Of the
// blockers, who blocked them, they know what was so then and nothing newer.
type viewer struct {
	profiles map[kernel.OwnerID]sharingdomain.Profile
	rendered map[kernel.OwnerID]Person
	server   string
	now      time.Time
	contacts []sharingdomain.Profile
	old      []sharingdomain.OldHandle
	blockers map[kernel.OwnerID]sharingdomain.Blocker
}

// load reads the profiles for a list together. Render only the people the
// viewer may see, and keep the result local to this request.
func (v *viewer) load(ctx context.Context, r Repo, ids []kernel.OwnerID) error {
	if v.profiles == nil {
		v.profiles = make(map[kernel.OwnerID]sharingdomain.Profile, len(v.contacts))
		for _, p := range v.contacts {
			v.profiles[p.Owner] = p
		}
		v.rendered = make(map[kernel.OwnerID]Person)
	}
	missing := slices.DeleteFunc(ids, func(id kernel.OwnerID) bool { _, loaded := v.profiles[id]; return loaded })
	if len(missing) == 0 {
		return nil
	}
	profiles, err := r.Profiles(ctx, missing)
	if err != nil {
		return err
	}
	maps.Copy(v.profiles, profiles)
	return nil
}

func (v *viewer) lookup(ctx context.Context, r Repo, id kernel.OwnerID) (Person, error) {
	if who, ok := v.rendered[id]; ok {
		return who, nil
	}
	if p, ok := v.profiles[id]; ok {
		who := v.person(p)
		v.rendered[id] = who
		return who, nil
	}
	p, err := r.GetProfile(ctx, id)
	if err != nil {
		return Person{}, err
	}
	return v.person(p), nil
}

func (s *Service) viewer(ctx context.Context, owner kernel.OwnerID) (*viewer, error) {
	contacts, err := s.d.Store.ListContacts(ctx, owner)
	if err != nil {
		return nil, err
	}
	old, err := s.d.Store.KnownOldHandles(ctx, owner)
	if err != nil {
		return nil, err
	}
	blockers, err := s.d.Store.Blockers(ctx, owner)
	old = slices.DeleteFunc(old, func(o sharingdomain.OldHandle) bool { b, blocks := blockers[o.Owner]; return blocks && b.Hides(&o) })
	v := &viewer{server: s.server(), now: s.d.Clock.Now(), contacts: contacts, old: old, blockers: blockers}
	for i := range old {
		if b, blocks := blockers[old[i].Owner]; blocks {
			old[i].Name = b.Label()
		}
	}
	for i := range contacts {
		contacts[i] = v.known(contacts[i]) // what looks like a contact is compared with what the viewer knows
	}
	return v, err
}

// known is p as the viewer may know it.
func (v *viewer) known(p sharingdomain.Profile) sharingdomain.Profile {
	if b, blocks := v.blockers[p.Owner]; blocks {
		return b.Known(p)
	}
	return p
}

// person is a profile as the viewer sees it, with the handle a person they
// know had until lately. When somebody they know had this one before, it says
// so: this is another person.
func (v *viewer) person(p sharingdomain.Profile) Person {
	p = v.known(p)
	out := personView(p, v.server, v.contacts)
	if p.Handle == "" {
		return out
	}
	for i := range v.old {
		o := &v.old[i]
		switch {
		case o.Owner == p.Owner:
			if out.Was == "" && o.Held(v.now) && o.Handle != p.Handle {
				out.Was, out.WasUntil = o.Handle, kernel.Millis(o.EndedAt)
			}
		case out.UsedBefore == "" && v.now.Before(o.Until.Add(sharingdomain.UsedBeforeFor)) &&
			sharingdomain.Skeleton(o.Handle) == sharingdomain.Skeleton(p.Handle):
			out.UsedBefore, out.UsedBeforeUntil = kernel.CleanName(o.Name), kernel.Millis(o.EndedAt)
		}
	}
	return out
}
