package sharing

import (
	"context"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Links to an artifact itself, for its owner. What a link does for whoever
// opens it is in sharedoor.go.

const shareLinkPath = "/l/"

// MakeShareLink makes a link that lets people into one of the owner's
// artifacts. The same press asked again answers the link it made.
func (s *Service) MakeShareLink(ctx context.Context, owner kernel.OwnerID, artifactID string, in ShareLinkInput) (ShareLinkView, error) {
	l, err := s.newShareLink(owner, artifactID, in)
	if err != nil {
		return ShareLinkView{}, err
	}
	if err := notDown(ctx, s.d.Store, owner, artifactID); err != nil {
		return ShareLinkView{}, err
	}
	if _, err := s.keep(ctx, owner, ""); err != nil {
		return ShareLinkView{}, err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, owner, artifactID); err != nil {
			return err
		}
		if err := notDown(ctx, r, owner, artifactID); err != nil {
			return err
		}
		made, err := r.GetShareLink(ctx, l.ID)
		if err == nil {
			if l = made; !made.DeletedAt.IsZero() {
				return kernel.Conflict("this link was deleted").WithFix("make a new one")
			}
			return nil
		}
		if !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		links, err := r.ListShareLinks(ctx, owner, artifactID)
		if err != nil {
			return err
		}
		if len(links) >= sharingdomain.MaxShareLinks {
			return kernel.Invalid("this artifact has %d links, the most allowed", len(links)).
				WithFix("delete one first; whoever came by it stays").WithReason(kernel.ReasonTooMany)
		}
		if err := r.CreateShareLink(ctx, l); err != nil {
			return err
		}
		if err := s.linkDone(ctx, r, rec, l, librarydomain.TraceLinkMade); err != nil {
			return err
		}
		_, err = s.goLive(ctx, r, owner, in.As)
		return err
	})
	if err != nil {
		return ShareLinkView{}, err
	}
	return s.addressed(ctx, l)
}

func (s *Service) newShareLink(owner kernel.OwnerID, artifactID string, in ShareLinkInput) (*sharingdomain.ShareLink, error) {
	if !s.publicMode() || s.d.Sealer == nil {
		return nil, kernel.Conflict("this server is in Local mode, so nobody else can open what is on it").
			WithFix("send a copy through a Public source instead")
	}
	if err := sharingdomain.CheckShareRole(in.Role); err != nil {
		return nil, err
	}
	if !sendIDForm.MatchString(in.SendID) {
		return nil, kernel.Invalid("send_id must be 8 to 64 letters, digits, dashes or underscores")
	}
	name, err := pageName(in.Name)
	if err != nil {
		return nil, err
	}
	now := s.d.Clock.Now()
	l := &sharingdomain.ShareLink{Owner: owner, ArtifactID: artifactID, Name: name, Role: in.Role, OnePerson: in.OnePerson, CreatedAt: now}
	// The id stands for everything that makes it another link.
	l.ID = kernel.DerivedID("sl", strings.Join([]string{"share-link", string(owner), in.SendID, artifactID, l.Role, strconv.FormatBool(l.OnePerson)}, " "))
	ends := kernel.Millis(now.Add(sharingdomain.ShareLinkTTL))
	if in.EndsAt != nil {
		ends = *in.EndsAt
	}
	if err := l.Page.Set(sharingdomain.PageChange{EndsAt: &ends, EndsInDays: in.EndsInDays}, now); err != nil {
		return nil, err
	}
	s.newToken(l)
	return l, nil
}

func (s *Service) newToken(l *sharingdomain.ShareLink) {
	token := kernel.NewSecret("")
	l.Renew(kernel.HashSecret(token), s.d.Sealer.Seal(token, l.ID))
}

// SetShareLink changes a link's name, end or switch. Who came by it stays.
func (s *Service) SetShareLink(ctx context.Context, owner kernel.OwnerID, id string, in ShareLinkSet) (ShareLinkView, error) {
	l, err := s.changeShareLink(ctx, owner, id, func(l *sharingdomain.ShareLink) (string, error) {
		was := *l
		if in.Name != nil {
			name, err := pageName(*in.Name)
			if err != nil {
				return "", err
			}
			l.Name = name
		}
		if err := l.Page.Set(sharingdomain.PageChange{On: in.On, EndsAt: in.EndsAt, EndsInDays: in.EndsInDays}, s.d.Clock.Now()); err != nil {
			return "", err
		}
		return changedHow(librarydomain.TraceLinkChanged, was.Page, l.Page, was.Name != l.Name, false), nil
	})
	if err != nil {
		return ShareLinkView{}, err
	}
	return s.linkView(ctx, l)
}

// RenewShareLink resets a link. The old link stops working. A one-person link
// can be used again if active. Repeating the call with the same old link changes nothing.
func (s *Service) RenewShareLink(ctx context.Context, owner kernel.OwnerID, id, old string) (ShareLinkView, error) {
	l, err := s.changeShareLink(ctx, owner, id, func(l *sharingdomain.ShareLink) (string, error) {
		if s.isDown(shareLinkPath + l.ID) {
			return "", kernel.Conflict("an admin took this link down after a report, so you can't reset it").WithFix("answer the report, or delete the link")
		}
		// One that can't be read any more, as after its key was lost, is
		// replaced whatever the caller names.
		if _, err := s.d.Sealer.Open(l.Sealed, l.ID); err == nil {
			token := slugIn(strings.TrimSpace(old))
			if token == "" {
				return "", kernel.Invalid("address must be the one the link has now")
			}
			if kernel.HashSecret(token) != l.TokenHash {
				return "", nil
			}
		}
		s.newToken(l)
		return librarydomain.Traced(librarydomain.TraceLinkChanged, librarydomain.HowReset), nil
	})
	if err != nil {
		return ShareLinkView{}, err
	}
	return s.addressed(ctx, l)
}

// DeleteShareLink deletes a link: its address leads nowhere. Who came by it stays.
func (s *Service) DeleteShareLink(ctx context.Context, owner kernel.OwnerID, id string) error {
	_, err := s.changeShareLink(ctx, owner, id, func(l *sharingdomain.ShareLink) (string, error) {
		l.DeletedAt = s.d.Clock.Now()
		return librarydomain.TraceLinkDeleted, nil
	})
	return err
}

// ShareLinkAddress is a link with its address, for its owner to copy.
func (s *Service) ShareLinkAddress(ctx context.Context, owner kernel.OwnerID, id string) (ShareLinkView, error) {
	l, err := ownShareLink(ctx, s.d.Store, owner, id)
	if err != nil {
		return ShareLinkView{}, err
	}
	return s.addressed(ctx, l)
}

// ownShareLink is a link the owner made. The one in an emailed invitation is
// none: it goes with the person's row (share_mailed.go), and its token opens
// the invite as well, so resetting the link here would not invalidate the invitation.
func ownShareLink(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*sharingdomain.ShareLink, error) {
	missing := kernel.NotFound("no such link")
	if id == "" || len(id) > kernel.MaxIDBytes {
		return nil, missing
	}
	l, err := r.GetShareLink(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && (l.Owner != owner || !l.DeletedAt.IsZero() || l.SentToSealed != "") {
		return nil, missing
	}
	return l, err
}

// changeShareLink stores what change does to a link of the owner's, and its
// line: change returns the word for it, "" for nothing. It holds the
// lock Accept takes: whoever accepts comes before the change or after it.
func (s *Service) changeShareLink(ctx context.Context, owner kernel.OwnerID, id string, change func(*sharingdomain.ShareLink) (string, error)) (*sharingdomain.ShareLink, error) {
	if s.d.Sealer == nil {
		return nil, kernel.NotFound("no such link")
	}
	l, err := ownShareLink(ctx, s.d.Store, owner, id)
	if err != nil {
		return nil, err
	}
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := holdLinked(ctx, r, l); err != nil {
			return err
		}
		if l, err = ownShareLink(ctx, r, owner, id); err != nil {
			return err
		}
		did, err := change(l)
		if err != nil || did == "" {
			return err
		}
		if err := r.UpdateShareLink(ctx, l); err != nil {
			return err
		}
		return s.linkDone(ctx, r, rec, l, did)
	})
	return l, err
}

// holdLinked takes the row of l's artifact; deleting the artifact deleted l.
func holdLinked(ctx context.Context, r Repo, l *sharingdomain.ShareLink) error {
	err := r.HoldArtifact(ctx, l.Owner, l.ArtifactID)
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("no such link")
	}
	return err
}

// linkDone writes the line of what the owner did to l, and tells their apps.
func (s *Service) linkDone(ctx context.Context, r Repo, rec *recorder, l *sharingdomain.ShareLink, action string) error {
	now := s.d.Clock.Now()
	line := library.TraceLine{Owner: l.Owner, ArtifactID: l.ArtifactID, By: library.ByPerson(l.Owner), Action: action, LinkID: l.ID, RoleTo: l.Role, At: now}
	if err := library.WriteTrace(ctx, r, line.About(librarydomain.SubjectLink, l.ID)); err != nil {
		return err
	}
	return rec.add(ctx, l.Owner, sharingdomain.EventSharingChanged, l.ArtifactID, l.ID, now)
}

// shareLinks are an artifact's links for its owner, without their addresses.
func (s *Service) shareLinks(ctx context.Context, owner kernel.OwnerID, artifactID string, v *viewer) ([]ShareLinkView, error) {
	links, err := s.d.Store.ListShareLinks(ctx, owner, artifactID)
	if err != nil {
		return nil, err
	}
	var ids []kernel.OwnerID
	for i := range links {
		if links[i].UsedBy != "" {
			ids = append(ids, links[i].UsedBy)
		}
	}
	if err := v.load(ctx, s.d.Store, ids); err != nil {
		return nil, err
	}
	out := make([]ShareLinkView, 0, len(links))
	for i := range links {
		l, err := s.linkFor(ctx, &links[i], v)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *Service) linkView(ctx context.Context, l *sharingdomain.ShareLink) (ShareLinkView, error) {
	v, err := s.viewer(ctx, l.Owner)
	if err != nil {
		return ShareLinkView{}, err
	}
	return s.linkFor(ctx, l, v)
}

func (s *Service) linkFor(ctx context.Context, l *sharingdomain.ShareLink, owner *viewer) (ShareLinkView, error) {
	v := ShareLinkView{ID: l.ID, ArtifactID: l.ArtifactID, Name: l.Name, Role: l.Role, OnePerson: l.OnePerson, State: l.State(s.d.Clock.Now()),
		EndsAt: endMillis(l.Page), CreatedAt: kernel.Millis(l.CreatedAt)}
	if s.isDown(shareLinkPath + l.ID) {
		v.State = sharingdomain.ShareLinkTakenDown
	}
	if l.UsedBy == "" {
		return v, nil
	}
	who, err := s.person(ctx, l.UsedBy, owner)
	v.UsedBy = &who
	return v, err
}

// addressed is l with its address.
func (s *Service) addressed(ctx context.Context, l *sharingdomain.ShareLink) (ShareLinkView, error) {
	v, err := s.linkView(ctx, l)
	if err != nil {
		return ShareLinkView{}, err
	}
	unreadable := kernel.Conflict("this server can't show this link any more; it still works").WithFix("reset the link")
	if s.d.Sealer == nil {
		return ShareLinkView{}, unreadable
	}
	token, err := s.d.Sealer.Open(l.Sealed, l.ID)
	if err != nil {
		// The key is another one, as after the settings were put back alone.
		s.log.ErrorContext(ctx, "the address of a link can't be read", "link", l.ID, "error", err)
		return ShareLinkView{}, unreadable
	}
	v.Address = s.base(ctx) + shareLinkPath + token
	return v, nil
}
