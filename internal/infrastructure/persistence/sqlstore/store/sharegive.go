package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (r *repo) GetSharePerson(ctx context.Context, id string, person kernel.OwnerID) (sharing.SharePerson, error) {
	row, err := r.q.GetSharePerson(ctx, db.GetSharePersonParams{ArtifactID: id, PersonID: string(person)})
	if err := notFound(err, "person on the artifact"); err != nil {
		return sharing.SharePerson{}, err
	}
	return sharePerson(row), nil
}

func (r *repo) PutSharePerson(ctx context.Context, p sharing.SharePerson) error {
	return wrap(r.q.PutSharePerson(ctx, db.PutSharePersonParams{OwnerID: string(p.Owner), ArtifactID: p.ArtifactID, PersonID: string(p.Person),
		Role: p.Role, State: p.State, CameBy: p.CameBy, LinkID: p.LinkID, SentToSealed: p.SentToSealed, EndsAt: msOrZero(p.EndsAt),
		OwnerSet: flag(p.OwnerSet), CreatedAt: ms(p.CreatedAt), AcceptedAt: msOrZero(p.AcceptedAt)}), "save where a person stands")
}

func (r *repo) MayAnswer(ctx context.Context, person kernel.OwnerID, id string) (bool, error) {
	_, err := r.q.ReachShared(ctx, db.ReachSharedParams{ArtifactID: id, PersonID: string(person), State: librarydomain.ShareInvited})
	err = notFound(err, "invitation")
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *repo) CreateMailedLink(ctx context.Context, l sharing.MailedLink) error {
	return wrap(r.q.CreateMailedLink(ctx, db.CreateMailedLinkParams{ID: l.ID, OwnerID: string(l.Owner), ArtifactID: l.ArtifactID, Role: l.Role,
		TokenHash: l.TokenHash, AddressSealed: l.AddressSealed, SentToSealed: l.SentToSealed, EndsAt: msOrZero(l.EndsAt), CreatedAt: ms(l.CreatedAt)}),
		"store a mailed link")
}

func (r *repo) GetMailedLink(ctx context.Context, id string) (sharing.MailedLink, error) {
	row, err := r.q.GetMailedLink(ctx, id)
	if err := notFound(err, "link"); err != nil {
		return sharing.MailedLink{}, err
	}
	return mailedLink(row), nil
}

func (r *repo) ListMailedLinks(ctx context.Context, owner kernel.OwnerID, id string) ([]sharing.MailedLink, error) {
	rows, err := r.q.ListMailedLinks(ctx, db.ListMailedLinksParams{OwnerID: string(owner), ArtifactID: id})
	if err != nil {
		return nil, wrap(err, "list mailed links")
	}
	out := make([]sharing.MailedLink, 0, len(rows))
	for _, l := range rows {
		out = append(out, mailedLink(l))
	}
	return out, nil
}

func mailedLink(l db.ShareLink) sharing.MailedLink {
	return sharing.MailedLink{ID: l.ID, Owner: kernel.OwnerID(l.OwnerID), ArtifactID: l.ArtifactID, Role: l.Role, TokenHash: l.TokenHash,
		AddressSealed: l.AddressSealed, SentToSealed: l.SentToSealed, EndsAt: tmOrZero(l.EndsAt), Closed: l.OffAt != 0 || l.DeletedAt != 0,
		UsedBy: kernel.OwnerID(l.UsedBy), UsedAt: tmOrZero(l.UsedAt), CreatedAt: tm(l.CreatedAt)}
}

func (r *repo) SetMailedLinkRole(ctx context.Context, id, role string) error {
	return wrap(r.q.SetMailedLinkRole(ctx, db.SetMailedLinkRoleParams{ID: id, Role: role}), "change a mailed link")
}

func (r *repo) CloseMailedLink(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.CloseMailedLink(ctx, db.CloseMailedLinkParams{ID: id, At: ms(at)}), "close a mailed link")
}

func (r *repo) UseMailedLink(ctx context.Context, id string, by kernel.OwnerID, at time.Time) error {
	return wrap(r.q.UseMailedLink(ctx, db.UseMailedLinkParams{ID: id, UsedBy: string(by), UsedAt: ms(at)}), "use a mailed link")
}

func (r *repo) CountGivenSince(ctx context.Context, owner kernel.OwnerID, since time.Time) (int, error) {
	people, err := r.q.CountGivenByHandleSince(ctx, db.CountGivenByHandleSinceParams{OwnerID: string(owner), Since: ms(since)})
	if err != nil {
		return 0, wrap(err, "count whom an artifact was given to")
	}
	mailed, err := r.q.CountMailedLinksSince(ctx, db.CountMailedLinksSinceParams{OwnerID: string(owner), Since: ms(since)})
	return int(people + mailed), wrap(err, "count mailed links")
}
