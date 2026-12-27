package store

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// removedArtifact is what deleted_artifacts.snapshot holds. A server reads
// what an earlier version wrote, so its names never change.
type removedArtifact struct {
	SessionID   string         `json:"session_id"`
	MachineID   string         `json:"machine_id"`
	Author      string         `json:"author"`
	Kind        string         `json:"kind"`
	Unpublished bool           `json:"unpublished"`
	Title       string         `json:"title"`
	BlockNames  string         `json:"block_names"`
	Summary     string         `json:"summary"`
	Status      string         `json:"status"`
	NextSeq     int64          `json:"next_seq"`
	ClientID    string         `json:"client_id"`
	ClientName  string         `json:"client_name"`
	CreatedAt   int64          `json:"created_at"`
	UpdatedAt   int64          `json:"updated_at"`
	ReadAt      int64          `json:"read_at"`
	Level       int            `json:"level"`
	Rule        string         `json:"rule"`
	RuleMachine string         `json:"rule_machine"`
	Hidden      bool           `json:"hidden"`
	RuleAt      int64          `json:"rule_at"`
	Grants      []removedGrant `json:"grants"`
	StarredAt   int64          `json:"starred_at"` // 0: not starred
	Draft       *removedDraft  `json:"draft"`
}

type removedGrant struct {
	ID        string   `json:"id"`
	Scope     string   `json:"scope"`
	SubjectID string   `json:"subject_id"`
	Origin    string   `json:"origin"`
	RequestID string   `json:"request_id"`
	ReplyID   string   `json:"reply_id"`
	Replies   []string `json:"replies"`
	CreatedAt int64    `json:"created_at"`
	CanEdit   bool     `json:"can_edit,omitempty"`
}

type removedDraft struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	Files       []media.FileRef `json:"files"`
	ClientID    string          `json:"client_id"`
	ClientName  string          `json:"client_name"`
	CreatedAt   int64           `json:"created_at"`
	UpdatedAt   int64           `json:"updated_at"`
	Revision    int64           `json:"revision"`
	BaseVersion int             `json:"base_version"`
	Live        bool            `json:"live,omitempty"`
	KeptRev     int64           `json:"kept_revision,omitempty"`
	OnlyOwner   bool            `json:"only_owner,omitempty"`
}

// snapshot reads what restoring the artifact needs, before a delete removes
// it. The caller holds the thread's row lock.
func (r *repo) snapshot(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	t, err := r.q.GetThread(ctx, db.GetThreadParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "artifact"); err != nil {
		return "", err
	}
	level, err := r.GetLevel(ctx, owner)
	if err != nil {
		return "", err
	}
	set, err := r.GetArtifactSetting(ctx, owner, id)
	if err != nil {
		return "", err
	}
	grants, err := r.removedGrants(ctx, owner, id)
	if err != nil {
		return "", err
	}
	star, err := r.q.GetStar(ctx, db.GetStarParams{OwnerID: string(owner), ArtifactID: id})
	if err := notFound(err, "star"); err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return "", err
	}
	draft, err := r.removedDraft(ctx, owner, id)
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(removedArtifact{SessionID: t.SessionID, MachineID: t.MachineID, Author: t.Author, Kind: t.Kind,
		Unpublished: t.Unpublished, Title: t.Title, BlockNames: t.BlockNames, Summary: t.Summary, Status: t.Status,
		NextSeq: t.NextSeq, ClientID: t.ClientID, ClientName: t.ClientName, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
		ReadAt: t.ReadAt, Level: int(level), Rule: set.Rule.Kind(), RuleMachine: set.Rule.MachineID(), Hidden: set.Hidden,
		RuleAt: ms(set.UpdatedAt), Grants: grants, StarredAt: star, Draft: draft})
	if err != nil {
		return "", kernel.Internal(err, "encode the deleted artifact")
	}
	return string(out), nil
}

func (r *repo) removedGrants(ctx context.Context, owner kernel.OwnerID, id string) ([]removedGrant, error) {
	gs, err := r.ListGrants(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	out := make([]removedGrant, 0, len(gs))
	for _, g := range gs {
		replies, err := r.q.GrantReplies(ctx, db.GrantRepliesParams{OwnerID: string(owner), GrantID: g.ID})
		if err != nil {
			return nil, wrap(err, "list a grant's replies")
		}
		out = append(out, removedGrant{ID: g.ID, Scope: g.Scope, SubjectID: g.SubjectID, Origin: g.Origin, RequestID: g.RequestID,
			ReplyID: g.ReplyID, Replies: replies, CreatedAt: ms(g.CreatedAt), CanEdit: g.CanEdit})
	}
	return out, nil
}

// removedDraft is the artifact's draft, nil for none, read under its row
// lock: a save by draft id doesn't take the artifact's.
func (r *repo) removedDraft(ctx context.Context, owner kernel.OwnerID, id string) (*removedDraft, error) {
	d, err := r.ArtifactDraft(ctx, owner, id)
	if err == nil {
		d, err = r.GetDraftForUpdate(ctx, owner, d.ID)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &removedDraft{ID: d.ID, Title: d.Title, Body: d.Body, Files: d.Files, ClientID: d.ClientID, ClientName: d.ClientName,
		CreatedAt: ms(d.CreatedAt), UpdatedAt: ms(d.UpdatedAt), Revision: d.Revision, BaseVersion: d.BaseVersion,
		Live: d.Live, KeptRev: d.KeptRevision, OnlyOwner: d.OnlyOwner}, nil
}

// ClaimPurge locks the deleted mark if the artifact is still to be purged.
func (r *repo) ClaimPurge(ctx context.Context, owner kernel.OwnerID, id string, before time.Time) (bool, error) {
	n, err := r.q.ClaimPurge(ctx, db.ClaimPurgeParams{OwnerID: string(owner), ArtifactID: id, Before: ms(before)})
	return n > 0, wrap(err, "claim a purge")
}

// RemovedForUpdate locks the deleted mark, then reads what was kept.
func (r *repo) RemovedForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*library.Removed, error) {
	n, err := r.q.LockDeletedArtifact(ctx, db.LockDeletedArtifactParams{OwnerID: string(owner), ArtifactID: id})
	if err != nil {
		return nil, wrap(err, "lock the deleted artifact")
	}
	if n == 0 {
		return nil, kernel.NotFound("deleted artifact %s not found", id)
	}
	row, err := r.q.GetDeletedArtifact(ctx, db.GetDeletedArtifactParams{OwnerID: string(owner), ArtifactID: id})
	if err := notFound(err, "deleted artifact"); err != nil {
		return nil, err
	}
	out := &library.Removed{At: tm(row.DeletedAt)}
	if row.Snapshot == "" {
		return out, nil
	}
	var x removedArtifact
	if err := json.Unmarshal([]byte(row.Snapshot), &x); err != nil {
		return nil, kernel.Internal(err, "decode the deleted artifact")
	}
	rule, err := permissiondomain.NewRule(x.Rule, x.RuleMachine)
	if err != nil {
		return nil, kernel.Internal(err, "stored rule of %s", id)
	}
	out.Thread = &library.Thread{ID: id, Owner: owner, SessionID: x.SessionID, MachineID: x.MachineID, Author: x.Author,
		Kind: x.Kind, Unpublished: x.Unpublished, Title: x.Title, Summary: x.Summary, Status: x.Status, NextSeq: int(x.NextSeq),
		ClientID: x.ClientID, ClientName: x.ClientName, CreatedAt: tm(x.CreatedAt), UpdatedAt: tm(x.UpdatedAt), ReadAt: tm(x.ReadAt)}
	out.BlockNames = x.BlockNames
	out.Level = permissiondomain.Level(x.Level)
	out.Setting = permissiondomain.Setting{ArtifactID: id, Rule: rule, Hidden: x.Hidden, UpdatedAt: tm(x.RuleAt)}
	if x.StarredAt != 0 {
		out.StarredAt = tm(x.StarredAt)
	}
	for _, g := range x.Grants {
		out.Grants = append(out.Grants, library.RemovedGrant{Replies: g.Replies, Grant: permissiondomain.Grant{ID: g.ID, Owner: owner,
			ArtifactID: id, Scope: g.Scope, SubjectID: g.SubjectID, Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID,
			CreatedAt: tm(g.CreatedAt), CanEdit: g.CanEdit}})
	}
	if d := x.Draft; d != nil {
		out.Draft = &library.Draft{ID: d.ID, Owner: owner, ArtifactID: id, Title: d.Title, Body: d.Body, Files: d.Files,
			ClientID: d.ClientID, ClientName: d.ClientName, CreatedAt: tm(d.CreatedAt), UpdatedAt: tm(d.UpdatedAt), Revision: d.Revision,
			BaseVersion: d.BaseVersion, Live: d.Live, KeptRevision: d.KeptRev, OnlyOwner: d.OnlyOwner}
	}
	return out, nil
}

// MadeDeleted reads who made the artifact from what the delete kept.
func (r *repo) MadeDeleted(ctx context.Context, owner kernel.OwnerID, sessionID, id string) (bool, error) {
	x, err := r.deletedArtifact(ctx, owner, id)
	return x != nil && x.madeBy(sessionID), err
}

// UnseenDeleted is part of the library's store.
func (r *repo) UnseenDeleted(ctx context.Context, a library.Actor, id string) (bool, error) {
	x, err := r.deletedArtifact(ctx, a.Owner, id)
	if x == nil || err != nil {
		return false, err
	}
	allowed := slices.ContainsFunc(x.Grants, func(g removedGrant) bool { return g.SubjectID == a.SessionID || g.SubjectID == a.MachineID })
	return x.Hidden && !allowed && !x.madeBy(a.SessionID), nil
}

func (x *removedArtifact) madeBy(sessionID string) bool {
	return x.SessionID == sessionID && x.Author != permissiondomain.AuthorOwner
}

// deletedArtifact is what was kept of a deleted artifact, nil when it can't be
// brought back.
func (r *repo) deletedArtifact(ctx context.Context, owner kernel.OwnerID, id string) (*removedArtifact, error) {
	row, err := r.q.GetDeletedArtifact(ctx, db.GetDeletedArtifactParams{OwnerID: string(owner), ArtifactID: id})
	if err := notFound(err, "deleted artifact"); kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if row.Snapshot == "" {
		return nil, nil
	}
	var x removedArtifact
	if err := json.Unmarshal([]byte(row.Snapshot), &x); err != nil {
		return nil, kernel.Internal(err, "decode the deleted artifact")
	}
	return &x, nil
}

// HoldReplies locks the replies and returns those that are still there.
func (r *repo) HoldReplies(ctx context.Context, owner kernel.OwnerID, ids []string) ([]string, error) {
	var left []string
	for _, id := range ids {
		n, err := r.q.LockReply(ctx, db.LockReplyParams{OwnerID: string(owner), ID: id})
		if err != nil {
			return nil, wrap(err, "lock a reply")
		}
		if n > 0 {
			left = append(left, id)
		}
	}
	return left, nil
}

// RestoreThread puts the artifact's row back and drops the deleted mark.
func (r *repo) RestoreThread(ctx context.Context, t *library.Thread, blockNames string) error {
	o := string(t.Owner)
	if err := r.q.LockThreadQuestions(ctx, db.LockThreadQuestionsParams{OwnerID: o, ThreadID: t.ID}); err != nil {
		return wrap(err, "lock the artifact's questions")
	}
	if err := r.q.RestoreThread(ctx, db.RestoreThreadParams{ID: t.ID, OwnerID: o, SessionID: t.SessionID, MachineID: t.MachineID,
		Title: t.Title, Status: t.Status, NextSeq: int64(t.NextSeq), CreatedAt: ms(t.CreatedAt), UpdatedAt: ms(t.UpdatedAt),
		ReadAt: ms(t.ReadAt), Author: t.Author, Kind: t.Kind, Unpublished: t.Unpublished, Summary: t.Summary, ClientID: t.ClientID,
		ClientName: t.ClientName, TitleWords: searchtext.Index(t.Title), BlockNames: blockNames,
		BlockWords: searchtext.Index(blockNames)}); err != nil {
		return wrap(err, "restore the artifact")
	}
	// Its words left the search index with its row.
	if err := sqlstore.IndexThread(ctx, r.write, r.dialect, t.Owner, t.ID); err != nil {
		return wrap(err, "index the artifact")
	}
	return wrap(r.q.PurgeDeletedArtifact(ctx, db.PurgeDeletedArtifactParams{OwnerID: o, ArtifactID: t.ID}), "drop the deleted mark")
}
