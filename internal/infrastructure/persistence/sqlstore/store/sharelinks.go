package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func shareLink(x db.ShareLink) sharingdomain.ShareLink {
	return sharingdomain.ShareLink{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), ArtifactID: x.ArtifactID, Name: x.Name, Role: x.Role,
		OnePerson: x.OnePerson != 0, TokenHash: x.TokenHash, Sealed: x.AddressSealed, SentToSealed: x.SentToSealed,
		Page:      sharingdomain.Page{EndsAt: tmOrZero(x.EndsAt), OffAt: tmOrZero(x.OffAt)},
		DeletedAt: tmOrZero(x.DeletedAt), UsedBy: kernel.OwnerID(x.UsedBy), UsedAt: tmOrZero(x.UsedAt), CreatedAt: tm(x.CreatedAt)}
}

func (r *repo) CreateShareLink(ctx context.Context, l *sharingdomain.ShareLink) error {
	one := int64(0)
	if l.OnePerson {
		one = 1
	}
	return wrap(r.q.CreateShareLink(ctx, db.CreateShareLinkParams{ID: l.ID, OwnerID: string(l.Owner), ArtifactID: l.ArtifactID, Name: l.Name,
		Role: l.Role, OnePerson: one, TokenHash: l.TokenHash, AddressSealed: l.Sealed, SentToSealed: l.SentToSealed,
		EndsAt: msOrZero(l.Page.EndsAt), CreatedAt: ms(l.CreatedAt)}), "create a link")
}

func (r *repo) GetShareLink(ctx context.Context, id string) (*sharingdomain.ShareLink, error) {
	x, err := r.q.GetShareLink(ctx, id)
	if err := notFound(err, "link"); err != nil {
		return nil, err
	}
	l := shareLink(x)
	return &l, nil
}

func (r *repo) ListShareLinks(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.ShareLink, error) {
	rows, err := r.q.ListShareLinks(ctx, db.ListShareLinksParams{OwnerID: string(owner), ArtifactID: artifactID})
	if err != nil {
		return nil, wrap(err, "list an artifact's links")
	}
	out := make([]sharingdomain.ShareLink, 0, len(rows))
	for _, x := range rows {
		out = append(out, shareLink(x))
	}
	return out, nil
}

func (r *repo) FindShareLink(ctx context.Context, tokenHash string) (*sharing.OpenLink, error) {
	x, err := r.q.FindShareLink(ctx, tokenHash)
	if err := notFound(err, "link"); err != nil {
		return nil, err
	}
	return &sharing.OpenLink{ShareLink: shareLink(x.ShareLink), SenderName: x.ShareLink.SenderName, Title: x.Title, Kind: x.Kind, UpdatedAt: tm(x.UpdatedAt)}, nil
}

func (r *repo) UpdateShareLink(ctx context.Context, l *sharingdomain.ShareLink) error {
	n, err := r.q.UpdateShareLink(ctx, db.UpdateShareLinkParams{Name: l.Name, TokenHash: l.TokenHash, AddressSealed: l.Sealed,
		EndsAt: msOrZero(l.Page.EndsAt), OffAt: msOrZero(l.Page.OffAt), DeletedAt: msOrZero(l.DeletedAt),
		UsedBy: string(l.UsedBy), UsedAt: msOrZero(l.UsedAt), ID: l.ID, OwnerID: string(l.Owner)})
	if err == nil && n == 0 {
		return kernel.NotFound("no such link")
	}
	return wrap(err, "change a link")
}

func (r *repo) UseShareLink(ctx context.Context, l *sharingdomain.ShareLink, by kernel.OwnerID, at time.Time) (bool, error) {
	n, err := r.q.UseShareLink(ctx, db.UseShareLinkParams{UsedBy: string(by), At: ms(at), ID: l.ID, TokenHash: l.TokenHash})
	return n > 0, wrap(err, "use a link")
}

func (r *repo) AcceptShareLink(ctx context.Context, l *sharingdomain.ShareLink, person kernel.OwnerID, role string, at time.Time) (bool, error) {
	n, err := r.q.AcceptShareLink(ctx, db.AcceptShareLinkParams{OwnerID: string(l.Owner), ArtifactID: l.ArtifactID, PersonID: string(person),
		Role: role, LinkID: l.ID, At: ms(at)})
	return n > 0, wrap(err, "let a person in by a link")
}
