package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func (r *repo) CopyRecords(ctx context.Context, owner kernel.OwnerID, hashes []string) (map[string]files.CopyRecord, error) {
	return sqlstore.CopyRecords(ctx, r.read, r.dialect, owner, hashes)
}

func (r *repo) GetFile(ctx context.Context, owner kernel.OwnerID, sha256 string) (*files.Record, error) {
	f, err := r.q.GetFile(ctx, db.GetFileParams{OwnerID: string(owner), Sha256: sha256})
	if err := notFound(err, "file"); err != nil {
		return nil, err
	}
	return &files.Record{Owner: kernel.OwnerID(f.OwnerID), SHA256: f.Sha256, Size: f.Size, Type: f.Type, Name: f.Name, CreatedAt: tm(f.CreatedAt)}, nil
}

func (r *repo) SaveFile(ctx context.Context, f *files.Record) error {
	_, err := r.AddFile(ctx, f)
	return err
}

func (r *repo) AddFile(ctx context.Context, f *files.Record) (added bool, err error) {
	n, err := r.q.SaveFile(ctx, db.SaveFileParams{OwnerID: string(f.Owner), Sha256: f.SHA256, Size: f.Size, Type: f.Type,
		Name: f.Name, CreatedAt: ms(f.CreatedAt)})
	return n > 0, wrap(err, "save file")
}

func (r *repo) RecordUpload(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string, at time.Time) error {
	return wrap(r.q.RecordUpload(ctx, db.RecordUploadParams{OwnerID: string(owner), Sha256: sha256, SessionID: sessionID,
		CreatedAt: ms(at)}), "record an upload")
}

func (r *repo) GrantUpload(ctx context.Context, owner kernel.OwnerID, sha256 string, g files.Grant, at, expired time.Time) error {
	if _, err := r.q.DeleteUploadGrantsBefore(ctx, db.DeleteUploadGrantsBeforeParams{OwnerID: string(owner), Before: ms(expired)}); err != nil {
		return wrap(err, "drop old upload grants")
	}
	return wrap(r.q.GrantUpload(ctx, db.GrantUploadParams{OwnerID: string(owner), Sha256: sha256, Size: g.Size,
		UploadID: g.UploadID, SessionID: g.SessionID, CreatedAt: ms(at)}), "grant an upload")
}

func (r *repo) UploadGrants(ctx context.Context, owner kernel.OwnerID, sha256 string, since time.Time) ([]files.Grant, error) {
	rows, err := r.q.ListUploadGrants(ctx, db.ListUploadGrantsParams{OwnerID: string(owner), Sha256: sha256, Since: ms(since)})
	if err != nil {
		return nil, wrap(err, "list upload grants")
	}
	out := make([]files.Grant, len(rows))
	for i, g := range rows {
		out[i] = files.Grant{Size: g.Size, UploadID: g.UploadID, SessionID: g.SessionID}
	}
	return out, nil
}

func (r *repo) UploadOpen(ctx context.Context, sha256 string, since time.Time) (bool, error) {
	n, err := r.q.OpenUploads(ctx, db.OpenUploadsParams{Sha256: sha256, Since: ms(since)})
	return n > 0, wrap(err, "look for open uploads")
}

func (r *repo) UnfinishedBytes(ctx context.Context, owner kernel.OwnerID, since time.Time) (int64, error) {
	n, err := r.q.UnfinishedBytes(ctx, db.UnfinishedBytesParams{OwnerID: string(owner), Since: ms(since)})
	return n, wrap(err, "add up unfinished uploads")
}

func (r *repo) GrantedBytes(ctx context.Context, owner kernel.OwnerID, since time.Time) (int64, error) {
	n, err := r.q.GrantedBytes(ctx, db.GrantedBytesParams{OwnerID: string(owner), Since: ms(since)})
	return n, wrap(err, "add up granted uploads")
}

func (r *repo) UploadGrantTime(ctx context.Context, owner kernel.OwnerID, since time.Time, skip int) (time.Time, error) {
	at, err := r.q.UploadGrantTime(ctx, db.UploadGrantTimeParams{OwnerID: string(owner), Since: ms(since), Skip: int64(skip)})
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return tm(at), wrap(err, "find an upload grant")
}

// DropUploadGrants deletes owner by owner, so that other writes get their turn
// in between.
func (r *repo) DropUploadGrants(ctx context.Context, expired time.Time) (int64, error) {
	owners, err := r.q.OwnersWithUploadGrantsBefore(ctx, ms(expired))
	if err != nil {
		return 0, wrap(err, "list old upload grants")
	}
	var dropped int64
	for _, owner := range owners {
		n, err := r.q.DeleteUploadGrantsBefore(ctx, db.DeleteUploadGrantsBeforeParams{OwnerID: owner, Before: ms(expired)})
		if err != nil {
			return dropped, wrap(err, "drop old upload grants")
		}
		dropped += n
	}
	return dropped, nil
}

func (r *repo) ConsumeUploadGrant(ctx context.Context, owner kernel.OwnerID, sha256, uploadID string) error {
	return wrap(r.q.ConsumeUploadGrant(ctx, db.ConsumeUploadGrantParams{OwnerID: string(owner), Sha256: sha256,
		UploadID: uploadID}), "consume an upload grant")
}

func (r *repo) FileUse(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string) (files.Use, error) {
	u, err := r.q.FileUse(ctx, db.FileUseParams{OwnerID: string(owner), Sha256: sha256, SessionID: sessionID})
	if err := notFound(err, "file"); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return files.Use{}, nil
		}
		return files.Use{}, err
	}
	return files.Use{Stored: true, Size: u.Size, Mine: u.Mine > 0}, nil
}

// FileHolders is how many owners still keep a record of the file.
func (r *repo) FileHolders(ctx context.Context, sha256 string) (int, error) {
	n, err := r.q.FileHolders(ctx, sha256)
	return int(n), wrap(err, "count a file's owners")
}

func (r *repo) MarkDeletion(ctx context.Context, sha256 string) error {
	return wrap(r.q.AddPendingFile(ctx, sha256), "record a pending file deletion")
}

func (r *repo) DeletionPending(ctx context.Context, sha256 string) (bool, error) {
	n, err := r.q.FilePending(ctx, sha256)
	return n > 0, wrap(err, "look for a pending file deletion")
}

func (r *repo) ClearDeletion(ctx context.Context, sha256 string) error {
	return wrap(r.q.ClearPendingFile(ctx, sha256), "clear a pending file deletion")
}
