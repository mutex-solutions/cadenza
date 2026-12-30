package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func toDraft(x db.Draft) (*library.Draft, error) {
	files, err := fromJSON[[]media.FileRef](x.Files)
	if err != nil {
		return nil, kernel.Internal(err, "decode draft files")
	}
	return &library.Draft{ID: x.ID, Owner: kernel.OwnerID(x.OwnerID), ArtifactID: x.ArtifactID, Title: x.Title, Body: x.Body,
		Files: files, CreatedAt: tm(x.CreatedAt), UpdatedAt: tm(x.UpdatedAt), Revision: x.Revision, ClientID: x.ClientID,
		ClientName: x.ClientName, BaseVersion: int(x.BaseVersion), Live: x.Live, KeptRevision: x.KeptRevision,
		OnlyOwner: x.OnlyOwner, MentionSeq: x.MentionSeq}, nil
}

func (r *repo) CreateDraft(ctx context.Context, d *library.Draft) error {
	return draftStored(d, r.q.CreateDraft(ctx, newDraft(d)))
}

func newDraft(d *library.Draft) db.CreateDraftParams {
	return db.CreateDraftParams{ID: d.ID, OwnerID: string(d.Owner), ArtifactID: d.ArtifactID, Title: d.Title,
		Body: d.Body, Files: toJSON(d.Files), CreatedAt: ms(d.CreatedAt), UpdatedAt: ms(d.UpdatedAt), ClientID: d.ClientID,
		ClientName: d.ClientName, Revision: max(d.Revision, 1), BaseVersion: int64(d.BaseVersion), Live: d.Live,
		KeptRevision: d.KeptRevision, OnlyOwner: d.OnlyOwner, MentionSeq: d.MentionSeq}
}

// AddDraft asks for the account as AddThread does.
func (r *repo) AddDraft(ctx context.Context, d *library.Draft) error {
	n, err := r.q.AddDraft(ctx, db.AddDraftParams(newDraft(d)))
	if err != nil || n > 0 {
		return draftStored(d, err)
	}
	if err := r.CheckAccount(ctx, d.Owner); err != nil {
		return err
	}
	return r.CreateDraft(ctx, d)
}

func draftStored(d *library.Draft, err error) error {
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("%s already has a draft", d.ArtifactID).WithFix("save into that draft")
	}
	return wrap(err, "create draft")
}

func (r *repo) GetDraft(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	x, err := r.q.GetDraft(ctx, db.GetDraftParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "draft"); err != nil {
		return nil, err
	}
	return toDraft(x)
}

// GetDraftForUpdate locks the draft's row, then reads it.
func (r *repo) GetDraftForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	n, err := r.q.LockDraft(ctx, db.LockDraftParams{OwnerID: string(owner), ID: id})
	if err != nil {
		return nil, wrap(err, "lock draft")
	}
	if n == 0 {
		return nil, kernel.NotFound("draft %s not found", id)
	}
	return r.GetDraft(ctx, owner, id)
}

func (r *repo) ArtifactDraft(ctx context.Context, owner kernel.OwnerID, artifactID string) (*library.Draft, error) {
	x, err := r.q.GetArtifactDraft(ctx, db.GetArtifactDraftParams{OwnerID: string(owner), ArtifactID: artifactID})
	if err := notFound(err, "draft"); err != nil {
		return nil, err
	}
	return toDraft(x)
}

func (r *repo) UpdateDraft(ctx context.Context, d *library.Draft) error {
	n, err := r.q.UpdateDraft(ctx, db.UpdateDraftParams{OwnerID: string(d.Owner), ID: d.ID, Title: d.Title, Body: d.Body,
		Files: toJSON(d.Files), UpdatedAt: ms(d.UpdatedAt), BaseVersion: int64(d.BaseVersion), Live: d.Live, OnlyOwner: d.OnlyOwner})
	return updated(n, err, "draft", d.ID)
}

func (r *repo) MarkDraftKept(ctx context.Context, d *library.Draft) error {
	n, err := r.q.MarkDraftKept(ctx, db.MarkDraftKeptParams{OwnerID: string(d.Owner), ID: d.ID, ArtifactID: d.ArtifactID,
		BaseVersion: int64(d.BaseVersion)})
	return updated(n, err, "draft", d.ID)
}

func (r *repo) ListDraftsToKeep(ctx context.Context, idleSince time.Time, after library.DraftRef, limit int) ([]library.DraftRef, error) {
	xs, err := r.q.ListDraftsToKeep(ctx, db.ListDraftsToKeepParams{IdleSince: ms(idleSince), AfterAt: ms(after.UpdatedAt), AfterID: after.ID,
		AfterOwner: string(after.Owner), RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list drafts to keep")
	}
	out := make([]library.DraftRef, len(xs))
	for i, x := range xs {
		out[i] = library.DraftRef{Owner: kernel.OwnerID(x.OwnerID), ID: x.ID, UpdatedAt: tm(x.UpdatedAt)}
	}
	return out, nil
}

func (r *repo) DeleteDraft(ctx context.Context, owner kernel.OwnerID, id string) error {
	return wrap(r.q.DeleteDraft(ctx, db.DeleteDraftParams{OwnerID: string(owner), ID: id}), "delete draft")
}

func (r *repo) CountDrafts(ctx context.Context, owner kernel.OwnerID) (int, error) {
	n, err := r.q.CountDrafts(ctx, string(owner))
	return int(n), wrap(err, "count drafts")
}

func (r *repo) ListDrafts(ctx context.Context, owner kernel.OwnerID) ([]library.Draft, error) {
	xs, err := r.q.ListDrafts(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list drafts")
	}
	out := make([]library.Draft, 0, len(xs))
	for _, x := range xs {
		out = append(out, library.Draft{ID: x.ID, Owner: owner, ArtifactID: x.ArtifactID, Title: x.Title,
			CreatedAt: tm(x.CreatedAt), UpdatedAt: tm(x.UpdatedAt), ClientID: x.ClientID, ClientName: x.ClientName,
			Revision: x.Revision, Live: x.Live, KeptRevision: x.KeptRevision, Body: x.BodyStart})
	}
	return out, nil
}

func (r *repo) ListNewDraftTexts(ctx context.Context, owner kernel.OwnerID, after string, limit int) ([]library.Draft, error) {
	xs, err := r.q.ListNewDraftTexts(ctx, db.ListNewDraftTextsParams{OwnerID: string(owner), AfterID: after, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list draft texts")
	}
	out := make([]library.Draft, len(xs))
	for i, x := range xs {
		out[i] = library.Draft{ID: x.ID, Owner: owner, Title: x.Title, Body: x.Body}
	}
	return out, nil
}

func (r *repo) RemoveArtifact(ctx context.Context, t *library.Thread, at time.Time) error {
	snapshot, err := r.snapshot(ctx, t.Owner, t.ID)
	if err != nil {
		return err
	}
	n, err := r.q.DeleteThread(ctx, db.DeleteThreadParams{OwnerID: string(t.Owner), ID: t.ID})
	if err != nil {
		return wrap(err, "delete artifact")
	}
	if n == 0 {
		return kernel.NotFound("artifact %s not found", t.ID)
	}
	return wrap(r.q.RecordDeletedArtifact(ctx, db.RecordDeletedArtifactParams{OwnerID: string(t.Owner), ArtifactID: t.ID, Kind: t.Kind,
		DeletedAt: ms(at), Snapshot: snapshot}), "record the deleted artifact")
}

// WasDeleted reports whether the artifact was deleted (it is in
// deleted_artifacts).
func (r *repo) WasDeleted(ctx context.Context, owner kernel.OwnerID, artifactID string) (bool, error) {
	n, err := r.q.CountDeletedArtifact(ctx, db.CountDeletedArtifactParams{OwnerID: string(owner), ArtifactID: artifactID})
	return n > 0, wrap(err, "check the deleted artifacts")
}

func (r *repo) RemoveStars(ctx context.Context, artifactID string) error {
	return wrap(r.q.DeleteArtifactStars(ctx, artifactID), "remove the artifact's stars")
}

// EndArtifactAccess is part of the library's store: a deleted artifact's
// grants, rule and open requests go in the delete's transaction.
func (r *repo) EndArtifactAccess(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]library.EndedAccess, error) {
	o := string(owner)
	grants, err := r.q.ArtifactGrants(ctx, db.ArtifactGrantsParams{OwnerID: o, ArtifactID: artifactID})
	if err != nil {
		return nil, wrap(err, "list the artifact's grants")
	}
	reqs, err := r.q.ArtifactOpenRequests(ctx, db.ArtifactOpenRequestsParams{OwnerID: o, ArtifactID: artifactID})
	if err != nil {
		return nil, wrap(err, "list the artifact's requests")
	}
	if err := r.q.DeleteArtifactGrants(ctx, db.DeleteArtifactGrantsParams{OwnerID: o, ArtifactID: artifactID}); err != nil {
		return nil, wrap(err, "remove the artifact's grants")
	}
	for _, id := range grants {
		if err := r.q.DeleteGrantReplyLinks(ctx, db.DeleteGrantReplyLinksParams{OwnerID: o, GrantID: id}); err != nil {
			return nil, wrap(err, "remove the artifact's grant reply links")
		}
	}
	if err := r.q.DeleteArtifactAccess(ctx, db.DeleteArtifactAccessParams{OwnerID: o, ArtifactID: artifactID}); err != nil {
		return nil, wrap(err, "remove the artifact's rule")
	}
	if err := r.q.CloseArtifactRequests(ctx, db.CloseArtifactRequestsParams{OwnerID: o, ArtifactID: artifactID}); err != nil {
		return nil, wrap(err, "close the artifact's requests")
	}
	shares, err := r.q.CloseArtifactPublishRequests(ctx, db.CloseArtifactPublishRequestsParams{OwnerID: o, ArtifactID: artifactID})
	r.returned(err, len(shares))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "close the artifact's publish requests")
	}
	out := make([]library.EndedAccess, 0, len(grants)+len(reqs)+len(shares))
	for _, id := range grants {
		out = append(out, library.EndedAccess{Kind: eventlogdomain.EventAccessRevoked, RefID: id})
	}
	for _, id := range reqs {
		out = append(out, library.EndedAccess{Kind: eventlogdomain.EventAccessDecided, RefID: id})
	}
	for _, id := range shares {
		out = append(out, library.EndedAccess{Kind: sharingdomain.EventPublishDecided, RefID: id})
	}
	return out, nil
}
