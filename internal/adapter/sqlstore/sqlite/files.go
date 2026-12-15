package sqlite

// This file is the source of postgres/files.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/files"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ---- files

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

func (r *repo) UploadedBy(ctx context.Context, owner kernel.OwnerID, sha256, sessionID string) (bool, error) {
	n, err := r.q.CountUploads(ctx, db.CountUploadsParams{OwnerID: string(owner), Sha256: sha256, SessionID: sessionID})
	return n > 0, wrap(err, "check an upload")
}
