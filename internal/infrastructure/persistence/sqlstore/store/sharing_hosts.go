// The sources an account publishes on.

package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (r *repo) openHost(h db.ShareHost) (*sharingdomain.Host, error) {
	var err error
	h.HostKey, err = r.vault.Open("share_hosts:"+h.ID, h.HostKey)
	if err != nil {
		return nil, err
	}
	return &sharingdomain.Host{ID: h.ID, Owner: kernel.OwnerID(h.OwnerID), Name: sharingdomain.ShownHostName(h.Name, h.Url), URL: h.Url, Key: h.HostKey,
		AgentsMayPublish: h.AgentsMayPublish != 0, Publishes: h.Publishes != 0, PublishNotice: h.PublishNotice != 0, CreatedAt: tm(h.CreatedAt)}, nil
}

func (r *repo) CreateShareHost(ctx context.Context, h *sharingdomain.Host) error {
	n, err := r.q.CountShareHosts(ctx, string(h.Owner))
	if err != nil {
		return wrap(err, "count share hosts")
	}
	if n >= 100 {
		return kernel.Conflict("an account can have at most 100 share hosts").WithFix("remove a share host before adding another")
	}
	return wrap(r.q.CreateShareHost(ctx, db.CreateShareHostParams{ID: h.ID, OwnerID: string(h.Owner), Name: h.Name, Url: h.URL,
		HostKey: r.vault.Seal("share_hosts:"+h.ID, h.Key), AgentsMayPublish: flag(h.AgentsMayPublish), Publishes: flag(h.Publishes), CreatedAt: ms(h.CreatedAt)}), "add share host")
}

func (r *repo) GetShareHost(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Host, error) {
	h, err := r.q.GetShareHost(ctx, db.GetShareHostParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "share host"); err != nil {
		return nil, err
	}
	return r.openHost(h)
}

func (r *repo) UpdateShareHost(ctx context.Context, h *sharingdomain.Host) error {
	return wrap(r.q.UpdateShareHost(ctx, db.UpdateShareHostParams{Name: h.Name, HostKey: r.vault.Seal("share_hosts:"+h.ID, h.Key), AgentsMayPublish: flag(h.AgentsMayPublish),
		Publishes: flag(h.Publishes), OwnerID: string(h.Owner), ID: h.ID}), "update share host")
}

func (r *repo) ReplaceShareHost(ctx context.Context, old string, h *sharingdomain.Host) error {
	owner := string(h.Owner)
	if err := r.q.ReplaceShareHost(ctx, db.ReplaceShareHostParams{NewID: h.ID, Name: h.Name, HostKey: r.vault.Seal("share_hosts:"+h.ID, h.Key),
		AgentsMayPublish: flag(h.AgentsMayPublish), Publishes: flag(h.Publishes), OwnerID: owner, OldID: old}); err != nil {
		return wrap(err, "replace share host")
	}
	if err := r.q.MoveSentCopies(ctx, db.MoveSentCopiesParams{NewID: h.ID, OwnerID: owner, OldID: old}); err != nil {
		return wrap(err, "move the copies on a share host")
	}
	return wrap(r.q.MovePublishRequests(ctx, db.MovePublishRequestsParams{NewID: h.ID, OwnerID: owner, OldID: old}), "move publish requests")
}

func (r *repo) DeleteShareHost(ctx context.Context, owner kernel.OwnerID, id string) error {
	return wrap(r.q.DeleteShareHost(ctx, db.DeleteShareHostParams{OwnerID: string(owner), ID: id}), "remove share host")
}

func (r *repo) ListShareHosts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error) {
	rows, err := hostRows(func(skip, size int64) ([]db.ShareHost, error) {
		return r.q.ListShareHosts(ctx, db.ListShareHostsParams{OwnerID: string(owner), Skip: skip, PageSize: size})
	})
	if err != nil {
		return nil, wrap(err, "list share hosts")
	}
	return openRows(rows, r.openHost)
}
