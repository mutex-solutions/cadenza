package sqlite

// This file is the source of postgres/files.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func (r *repo) GetFile(ctx context.Context, owner kernel.OwnerID, sha256 string) (*files.Record, error) {
	f, err := r.q.GetFile(ctx, db.GetFileParams{OwnerID: string(owner), Sha256: sha256})
	if err := notFound(err, "file"); err != nil {
		return nil, err
	}
	return &files.Record{Owner: kernel.OwnerID(f.OwnerID), SHA256: f.Sha256, Size: f.Size, Type: f.Type, Name: f.Name, CreatedAt: tm(f.CreatedAt)}, nil
}

func (r *repo) SaveFile(ctx context.Context, f *files.Record) error {
	return wrap(r.q.SaveFile(ctx, db.SaveFileParams{OwnerID: string(f.Owner), Sha256: f.SHA256, Size: f.Size, Type: f.Type,
		Name: f.Name, CreatedAt: ms(f.CreatedAt)}), "save file")
}

func (r *repo) RecordUpload(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string, at time.Time) error {
	return wrap(r.q.RecordUpload(ctx, db.RecordUploadParams{OwnerID: string(owner), Sha256: sha256, SessionID: sessionID,
		CreatedAt: ms(at)}), "record an upload")
}

func (r *repo) GrantUpload(ctx context.Context, owner kernel.OwnerID, sha256 string, g files.Grant, at time.Time) error {
	return wrap(r.q.GrantUpload(ctx, db.GrantUploadParams{OwnerID: string(owner), Sha256: sha256, Size: g.Size,
		UploadID: g.UploadID, CreatedAt: ms(at)}), "grant an upload")
}

func (r *repo) UploadGrant(ctx context.Context, owner kernel.OwnerID, sha256 string, since time.Time) (files.Grant, error) {
	g, err := r.q.GetUploadGrant(ctx, db.GetUploadGrantParams{OwnerID: string(owner), Sha256: sha256, Since: ms(since)})
	if err := notFound(err, "upload grant"); err != nil {
		return files.Grant{}, err
	}
	return files.Grant{Size: g.Size, UploadID: g.UploadID}, nil
}

func (r *repo) ConsumeUploadGrant(ctx context.Context, owner kernel.OwnerID, sha256, uploadID string) error {
	return wrap(r.q.ConsumeUploadGrant(ctx, db.ConsumeUploadGrantParams{OwnerID: string(owner), Sha256: sha256,
		UploadID: uploadID}), "consume an upload grant")
}

// UploadExpected reports whether an upload of the file may still be confirmed.
func (r *repo) UploadExpected(ctx context.Context, sha256 string, since time.Time) (bool, error) {
	n, err := r.q.CountLiveUploads(ctx, db.CountLiveUploadsParams{Sha256: sha256, Since: ms(since)})
	return n > 0, wrap(err, "count a file's uploads")
}

// ExpiredUploads lists the uploads handed out before before.
func (r *repo) ExpiredUploads(ctx context.Context, before time.Time, limit int) ([]files.ExpiredUpload, error) {
	rows, err := r.q.ListExpiredUploads(ctx, db.ListExpiredUploadsParams{Before: ms(before), MaxRows: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list expired uploads")
	}
	out := make([]files.ExpiredUpload, 0, len(rows))
	for _, x := range rows {
		out = append(out, files.ExpiredUpload{Owner: kernel.OwnerID(x.OwnerID), SHA256: x.Sha256, UploadID: x.UploadID})
	}
	return out, nil
}

// AddPendingFile notes that a file's bytes are to be deleted.
func (r *repo) AddPendingFile(ctx context.Context, sha256 string) error {
	return wrap(r.q.AddPendingFile(ctx, sha256), "record a pending file deletion")
}

// ClearPendingFile drops the note.
func (r *repo) ClearPendingFile(ctx context.Context, sha256 string) error {
	return wrap(r.q.ClearPendingFile(ctx, sha256), "clear a pending file deletion")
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
