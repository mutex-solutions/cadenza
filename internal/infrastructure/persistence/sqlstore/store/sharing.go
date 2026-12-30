package store

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type sharingStore struct {
	sharing.Repo
	s *Store
}

func (a sharingStore) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

// Sharing returns the store for package sharing.
func (s *Store) Sharing() sharing.Store { return sharingStore{s.base(), s} }

var _ sharing.Repo = (*repo)(nil)

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// hostRows reads one bounded page for accounts within the limit. Older
// accounts may have more entries; keep all of them available for removal.
func hostRows[T any](page func(skip, size int64) ([]T, error)) ([]T, error) {
	const size = 101
	var all []T
	for {
		rows, err := page(int64(len(all)), size)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
		if len(rows) < size {
			return all, nil
		}
	}
}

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

func toHostKey(k db.HostKey) sharingdomain.HostKey {
	out := sharingdomain.HostKey{ID: k.ID, Owner: kernel.OwnerID(k.OwnerID), Label: sharingdomain.ShownHostKeyLabel(k.Label), KeyHash: k.KeyHash, CreatedAt: tm(k.CreatedAt)}
	if k.LastUsedAt > 0 {
		out.LastUsedAt = tm(k.LastUsedAt)
	}
	return out
}

func (r *repo) CreateHostKey(ctx context.Context, k *sharingdomain.HostKey) error {
	n, err := r.q.CountHostKeys(ctx, string(k.Owner))
	if err != nil {
		return wrap(err, "count host keys")
	}
	if n >= 100 {
		return kernel.Conflict("an account can have at most 100 host keys").WithFix("remove a host key before adding another")
	}
	return wrap(r.q.CreateHostKey(ctx, db.CreateHostKeyParams{ID: k.ID, OwnerID: string(k.Owner), Label: k.Label, KeyHash: k.KeyHash,
		CreatedAt: ms(k.CreatedAt)}), "add host key")
}

func (r *repo) HostKeyByHash(ctx context.Context, hash string) (*sharingdomain.HostKey, error) {
	k, err := r.q.HostKeyByHash(ctx, hash)
	if err := notFound(err, "host key"); err != nil {
		return nil, err
	}
	out := toHostKey(k)
	return &out, nil
}

func (r *repo) ListHostKeys(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.HostKey, error) {
	rows, err := hostRows(func(skip, size int64) ([]db.HostKey, error) {
		return r.q.ListHostKeys(ctx, db.ListHostKeysParams{OwnerID: string(owner), Skip: skip, PageSize: size})
	})
	if err != nil {
		return nil, wrap(err, "list host keys")
	}
	out := make([]sharingdomain.HostKey, 0, len(rows))
	for _, k := range rows {
		out = append(out, toHostKey(k))
	}
	return out, nil
}

func (r *repo) DeleteHostKey(ctx context.Context, owner kernel.OwnerID, id string) error {
	return wrap(r.q.DeleteHostKey(ctx, db.DeleteHostKeyParams{OwnerID: string(owner), ID: id}), "remove host key")
}

func (r *repo) RenameHostKey(ctx context.Context, owner kernel.OwnerID, id, label string) error {
	n, err := r.q.RenameHostKey(ctx, db.RenameHostKeyParams{Label: label, OwnerID: string(owner), ID: id})
	if err != nil {
		return wrap(err, "rename host key")
	}
	if n == 0 {
		return kernel.NotFound("host key %s not found", id)
	}
	return nil
}

func (r *repo) TouchHostKey(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.TouchHostKey(ctx, db.TouchHostKeyParams{LastUsedAt: ms(at), ID: id}), "touch host key")
}

func toSent(s db.SentCopy) sharingdomain.Sent {
	return sharingdomain.Sent{ID: s.ID, Owner: kernel.OwnerID(s.OwnerID), ArtifactID: s.ArtifactID, Title: s.Title, Audience: s.Audience,
		HostID: s.HostID, RemoteID: s.RemoteID, CopyID: s.CopyID, Link: s.Link, To: s.ToPerson, Recipient: kernel.OwnerID(s.RecipientID),
		Version: int(s.Version), Sync: s.Sync, SyncSet: s.SyncSet != 0, SyncPaused: s.SyncPaused != 0, SentBy: s.SentBy, MachineID: s.MachineID, CreatedAt: tm(s.CreatedAt), UpdatedAt: tm(s.UpdatedAt),
		RemovedAt: nullTime(s.RemovedAt), TakenDown: s.TakenDown != 0,
		Name: s.Name, Page: toPage(s.EndsAt, s.OffAt)}
}

func toPage(endsAt, offAt int64) sharingdomain.Page {
	return sharingdomain.Page{EndsAt: openedAt(endsAt), OffAt: openedAt(offAt)}
}

func toSents(rows []db.SentCopy) []sharingdomain.Sent {
	out := make([]sharingdomain.Sent, 0, len(rows))
	for _, s := range rows {
		out = append(out, toSent(s))
	}
	return out
}

func (r *repo) CreateSent(ctx context.Context, s *sharingdomain.Sent) error {
	return wrap(r.q.CreateSent(ctx, db.CreateSentParams{ID: s.ID, OwnerID: string(s.Owner), ArtifactID: s.ArtifactID, Title: s.Title,
		Audience: s.Audience, HostID: s.HostID, RemoteID: s.RemoteID, CopyID: s.CopyID, Link: s.Link, ToPerson: s.To,
		RecipientID: string(s.Recipient), Version: int64(s.Version), Sync: s.Sync,
		SyncSet: flag(s.SyncSet), SentBy: s.SentBy, MachineID: s.MachineID, CreatedAt: ms(s.CreatedAt),
		UpdatedAt: ms(s.UpdatedAt), RemovedAt: nullMS(s.RemovedAt), Name: s.Name, EndsAt: openedMS(s.Page.EndsAt), SyncPaused: flag(s.SyncPaused)}), "record sent copy")
}

func (r *repo) GetSent(ctx context.Context, owner kernel.OwnerID, id string) (*sharingdomain.Sent, error) {
	s, err := r.q.GetSent(ctx, db.GetSentParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "copy"); err != nil {
		return nil, err
	}
	out := toSent(s)
	return &out, nil
}

func (r *repo) SendTookUp(ctx context.Context, owner kernel.OwnerID, sendID, sentID string) error {
	return wrap(r.q.SendTookUp(ctx, db.SendTookUpParams{OwnerID: string(owner), SendID: sendID, SentID: sentID}), "record which copy a send finished")
}

func (r *repo) SentBySend(ctx context.Context, owner kernel.OwnerID, sendID string) (*sharingdomain.Sent, error) {
	own, err := r.GetSent(ctx, owner, sendID)
	if !kernel.Is(err, kernel.KindNotFound) {
		return own, err
	}
	s, err := r.q.SentTakenUp(ctx, db.SentTakenUpParams{OwnerID: string(owner), SendID: sendID})
	if err := notFound(err, "copy"); err != nil {
		return nil, err
	}
	out := toSent(s)
	return &out, nil
}

func (r *repo) UpdateSent(ctx context.Context, s *sharingdomain.Sent) error {
	n, err := r.q.UpdateSent(ctx, db.UpdateSentParams{Title: s.Title, Version: int64(s.Version),
		RecipientID: string(s.Recipient), ToPerson: s.To, UpdatedAt: ms(s.UpdatedAt), OwnerID: string(s.Owner), ID: s.ID})
	return updated(n, err, "copy", s.ID)
}

func (r *repo) FinishSent(ctx context.Context, s *sharingdomain.Sent) error {
	n, err := r.q.FinishSent(ctx, db.FinishSentParams{RemoteID: s.RemoteID, Link: s.Link, Title: s.Title, Version: int64(s.Version),
		ToPerson: s.To, Sync: s.Sync, SyncPaused: flag(s.SyncPaused), SentBy: s.SentBy, TakenDown: flag(s.TakenDown), EndsAt: openedMS(s.Page.EndsAt), UpdatedAt: ms(s.UpdatedAt), OwnerID: string(s.Owner), ID: s.ID})
	return updated(n, err, "copy", s.ID)
}

func (r *repo) SetSentPage(ctx context.Context, s *sharingdomain.Sent) error {
	n, err := r.q.SetSentPage(ctx, db.SetSentPageParams{Name: s.Name, EndsAt: openedMS(s.Page.EndsAt), OffAt: openedMS(s.Page.OffAt), Link: s.Link,
		UpdatedAt: ms(s.UpdatedAt), OwnerID: string(s.Owner), ID: s.ID})
	return updated(n, err, "copy", s.ID)
}

func (r *repo) DropUnfinishedSent(ctx context.Context, owner kernel.OwnerID, id string) error {
	return wrap(r.q.DropUnfinishedSent(ctx, db.DropUnfinishedSentParams{OwnerID: string(owner), ID: id}), "drop a refused copy")
}

func (r *repo) SetSentTakenDown(ctx context.Context, owner kernel.OwnerID, id string, down bool) error {
	var v int64
	if down {
		v = 1
	}
	return wrap(r.q.SetSentTakenDown(ctx, db.SetSentTakenDownParams{TakenDown: v, OwnerID: string(owner), ID: id}), "record a taken-down copy")
}

func (r *repo) RemoveSent(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	return wrap(r.q.RemoveSent(ctx, db.RemoveSentParams{RemovedAt: ms(at), OwnerID: string(owner), ID: id}), "remove sent copy")
}

// SetSentSync changes only the copy's sync setting and update time, so an
// update in flight cannot turn sync back on.
func (r *repo) SetSentSync(ctx context.Context, owner kernel.OwnerID, id, sync string, at time.Time) error {
	n, err := r.q.SetSentSync(ctx, db.SetSentSyncParams{Sync: sync, UpdatedAt: ms(at), OwnerID: string(owner), ID: id})
	return updated(n, err, "copy", id)
}

// SyncAgentLink turns Keep up to date on for a link an agent made; false if
// the owner chose its setting or removed it, or it is paused.
func (r *repo) SyncAgentLink(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error) {
	n, err := r.q.SyncAgentLink(ctx, db.SyncAgentLinkParams{UpdatedAt: ms(at), OwnerID: string(owner), ID: id})
	return n > 0, wrap(err, "keep an agent's link up to date")
}

func (r *repo) PauseSync(ctx context.Context, owner kernel.OwnerID, artifactID string) error {
	return wrap(r.q.PauseSync(ctx, db.PauseSyncParams{OwnerID: string(owner), ArtifactID: artifactID}), "stop keeping copies up to date")
}

func (r *repo) ListAgentLinks(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Sent, error) {
	rows, err := r.q.ListAgentLinks(ctx, string(owner))
	return toSents(rows), wrap(err, "list agents' links")
}

func (r *repo) CountAgentLinksSince(ctx context.Context, owner kernel.OwnerID, machineID string, since time.Time) (int, error) {
	n, err := r.q.CountAgentLinksSince(ctx, db.CountAgentLinksSinceParams{OwnerID: string(owner), MachineID: machineID, Since: ms(since)})
	return int(n), wrap(err, "count agents' links")
}

func (r *repo) ClearPublishNotice(ctx context.Context, owner kernel.OwnerID) error {
	return wrap(r.q.ClearPublishNotice(ctx, string(owner)), "clear the publishing notice")
}

func (r *repo) ListSent(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.Sent, error) {
	rows, err := r.q.ListSent(ctx, db.ListSentParams{OwnerID: string(owner), ArtifactID: artifactID})
	return toSents(rows), wrap(err, "list sent copies")
}

func (r *repo) ListActiveSent(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.Sent, error) {
	rows, err := r.q.ListActiveSent(ctx, db.ListActiveSentParams{OwnerID: string(owner), ArtifactID: artifactID})
	return toSents(rows), wrap(err, "list active sent copies")
}

func (r *repo) HasActiveCopies(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error) {
	sent, err := r.ListActiveSent(ctx, owner, artifactID)
	return len(sent) > 0, err
}

// HoldArtifact locks the artifact's row until the transaction ends.
func (r *repo) HoldArtifact(ctx context.Context, owner kernel.OwnerID, id string) error {
	_, err := r.GetThreadForUpdate(ctx, owner, id)
	return err
}

// HoldPublished is HoldArtifact, and whether agents may still see it.
func (r *repo) HoldPublished(ctx context.Context, owner kernel.OwnerID, id string) (bool, error) {
	t, err := r.GetThreadForUpdate(ctx, owner, id)
	return err == nil && !t.Unpublished, err
}

func (r *repo) ListSentTo(ctx context.Context, owner, recipient kernel.OwnerID) ([]sharingdomain.Sent, error) {
	rows, err := r.q.ListSentTo(ctx, db.ListSentToParams{OwnerID: string(owner), RecipientID: string(recipient)})
	return toSents(rows), wrap(err, "list copies sent to a person")
}

func (r *repo) ListSyncLanes(ctx context.Context) ([]sharing.SyncLane, error) {
	rows, err := r.q.ListSyncLanes(ctx)
	lanes := make([]sharing.SyncLane, len(rows))
	for i, x := range rows {
		lanes[i] = sharing.SyncLane{Owner: kernel.OwnerID(x.OwnerID), HostID: x.HostID}
	}
	return lanes, wrap(err, "list accounts with copies kept in sync")
}

func (r *repo) ListAutoSync(ctx context.Context, lane sharing.SyncLane, afterUpdatedAt time.Time, afterID string, limit int) ([]sharingdomain.Sent, error) {
	rows, err := r.q.ListAutoSync(ctx, db.ListAutoSyncParams{OwnerID: string(lane.Owner), HostID: lane.HostID, AfterUpdatedAt: ms(afterUpdatedAt), AfterID: afterID, RowLimit: int64(limit)})
	return toSents(rows), wrap(err, "list copies kept in sync")
}

func (r *repo) CountSendsSince(ctx context.Context, owner kernel.OwnerID, since time.Time) (sharing.SendCounts, error) {
	n, err := r.q.CountSendsSince(ctx, db.CountSendsSinceParams{OwnerID: string(owner), Since: ms(since)})
	return sharing.SendCounts{Copies: int(n.CopiesSent), Told: int(n.Told), Given: int(n.Given)}, wrap(err, "count sends to people")
}

func fromCopy(x db.Copy) (sharing.Copy, error) {
	c := sharing.Copy{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), Slug: x.Slug, Audience: x.Audience, KeyID: x.KeyID,
		CreatedAt: tm(x.CreatedAt), UpdatedAt: tm(x.UpdatedAt), RemovedAt: nullTime(x.RemovedAt), Page: toPage(x.EndsAt, x.OffAt), Door: toDoor(x)}
	var err error
	if c.Content, err = fromJSON[sharing.CopyContent](x.Content); err != nil {
		return c, sqlstore.Fault(err, "read copy %s", x.ID)
	}
	if c.Origin, err = fromJSON[sharing.CopyOrigin](x.Origin); err != nil {
		return c, sqlstore.Fault(err, "read copy %s", x.ID)
	}
	return c, nil
}

func (r *repo) CreateCopy(ctx context.Context, c *sharing.Copy) error {
	err := r.q.CreateCopy(ctx, db.CreateCopyParams{ID: c.ID, OwnerID: string(c.Owner), Slug: c.Slug, Audience: c.Audience,
		Content: toJSON(c.Content), Origin: toJSON(c.Origin), KeyID: c.KeyID, CreatedAt: ms(c.CreatedAt),
		UpdatedAt: ms(c.UpdatedAt), RemovedAt: nullMS(c.RemovedAt), EndsAt: openedMS(c.Page.EndsAt)})
	if err != nil {
		return wrap(err, "store copy")
	}
	return r.createDoor(ctx, c)
}

func (r *repo) GetCopy(ctx context.Context, id string) (*sharing.Copy, error) {
	c, err := r.q.GetCopy(ctx, id)
	if err := notFound(err, "copy"); err != nil {
		return nil, err
	}
	out, err := fromCopy(c)
	return &out, err
}

func (r *repo) GetCopyBySlug(ctx context.Context, slug string) (*sharing.Copy, error) {
	c, err := r.q.GetCopyBySlug(ctx, slug)
	if err := notFound(err, "copy"); err != nil {
		return nil, err
	}
	out, err := fromCopy(c)
	out.StoredDigest = sha256.Sum256([]byte(c.Content))
	return &out, err
}

func (r *repo) UpdateCopy(ctx context.Context, c *sharing.Copy) error {
	n, err := r.q.UpdateCopy(ctx, db.UpdateCopyParams{Content: toJSON(c.Content), Origin: toJSON(c.Origin), UpdatedAt: ms(c.UpdatedAt), ID: c.ID})
	return updated(n, err, "copy", c.ID)
}

func (r *repo) SetCopyPage(ctx context.Context, c *sharing.Copy) error {
	n, err := r.q.SetCopyPage(ctx, db.SetCopyPageParams{EndsAt: openedMS(c.Page.EndsAt), OffAt: openedMS(c.Page.OffAt), Slug: c.Slug, ID: c.ID})
	return updated(n, err, "copy", c.ID)
}

func (r *repo) RemoveCopy(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.RemoveCopy(ctx, db.RemoveCopyParams{RemovedAt: ms(at), ID: id}), "remove copy")
}

func openedMS(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return ms(t)
}

func openedAt(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return tm(v)
}

func (r *repo) CreateRecipient(ctx context.Context, rc *sharingdomain.Recipient) error {
	return wrap(r.q.CreateRecipient(ctx, db.CreateRecipientParams{CopyID: rc.CopyID, PersonID: string(rc.Person), State: rc.State,
		PrevState: rc.Prev, OpenedAt: openedMS(rc.OpenedAt), Delivered: flag(rc.Delivered), CreatedAt: ms(rc.CreatedAt), UpdatedAt: ms(rc.UpdatedAt)}), "add recipient")
}

func (r *repo) GetRecipient(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error) {
	rc, err := r.q.GetRecipient(ctx, db.GetRecipientParams{CopyID: copyID, PersonID: string(person)})
	if err := notFound(err, "recipient"); err != nil {
		return nil, err
	}
	out := fromRecipient(rc)
	return &out, nil
}

func (r *repo) GetOpenRecipient(ctx context.Context, copyID string, person kernel.OwnerID) (*sharingdomain.Recipient, error) {
	rc, err := r.q.GetOpenRecipient(ctx, db.GetOpenRecipientParams{CopyID: copyID, PersonID: string(person)})
	if err := notFound(err, "recipient"); err != nil {
		return nil, err
	}
	out := fromRecipient(rc)
	return &out, nil
}

func fromRecipient(rc db.CopyRecipient) sharingdomain.Recipient {
	return sharingdomain.Recipient{CopyID: rc.CopyID, Person: kernel.OwnerID(rc.PersonID), State: rc.State, Prev: rc.PrevState,
		OpenedAt: openedAt(rc.OpenedAt), Delivered: rc.Delivered != 0, CreatedAt: tm(rc.CreatedAt), UpdatedAt: tm(rc.UpdatedAt)}
}

func (r *repo) ListRecipients(ctx context.Context, copyID string) ([]sharingdomain.Recipient, error) {
	rows, err := r.q.ListRecipients(ctx, copyID)
	if err != nil {
		return nil, wrap(err, "list recipients")
	}
	told, err := r.q.ListPageReaders(ctx, copyID)
	return append(fromRecipients(rows), fromPageReaders(told)...), wrap(err, "list who was told about a page")
}

func (r *repo) ListReached(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Recipient, error) {
	rows, err := r.q.ListReached(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list who an account's copies reached")
	}
	told, err := r.q.ListReadersOf(ctx, string(owner))
	return append(fromRecipients(rows), fromPageReaders(told)...), wrap(err, "list who an account told about pages")
}

func fromRecipients(rows []db.CopyRecipient) []sharingdomain.Recipient {
	out := make([]sharingdomain.Recipient, 0, len(rows))
	for _, rc := range rows {
		out = append(out, fromRecipient(rc))
	}
	return out
}

func (r *repo) UpdateRecipient(ctx context.Context, rc *sharingdomain.Recipient) error {
	if rc.Page {
		return r.updatePageReader(ctx, rc)
	}
	return wrap(r.q.UpdateRecipient(ctx, db.UpdateRecipientParams{State: rc.State, PrevState: rc.Prev, OpenedAt: openedMS(rc.OpenedAt),
		Delivered: flag(rc.Delivered), UpdatedAt: ms(rc.UpdatedAt), CopyID: rc.CopyID, PersonID: string(rc.Person)}), "update recipient")
}

func (r *repo) ReceivedCopies(ctx context.Context, person, sender kernel.OwnerID) ([]sharing.Received, error) {
	rows, err := r.q.ListReceived(ctx, db.ListReceivedParams{PersonID: string(person), OwnerID: string(sender)})
	if err != nil {
		return nil, wrap(err, "list copies received from a person")
	}
	out := make([]sharing.Received, 0, len(rows))
	for _, x := range rows {
		o, err := fromJSON[sharing.CopyOrigin](x.Origin)
		if err != nil {
			return nil, sqlstore.Fault(err, "read copy %s", x.CopyID)
		}
		out = append(out, sharing.Received{KeyID: x.KeyID, Origin: o, Recipient: fromRecipient(db.CopyRecipient{CopyID: x.CopyID, PersonID: x.PersonID,
			State: x.State, PrevState: x.PrevState, OpenedAt: x.OpenedAt, Delivered: x.Delivered, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt})})
	}
	return out, nil
}

func (r *repo) ListReceived(ctx context.Context, person, sender kernel.OwnerID) ([]sharing.Received, error) {
	out, err := r.ReceivedCopies(ctx, person, sender)
	if err != nil {
		return nil, err
	}
	pages, err := r.pagesFrom(ctx, person, sender)
	return append(out, pages...), err
}
