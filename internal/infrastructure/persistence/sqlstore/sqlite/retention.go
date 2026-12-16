package sqlite

// This file is the source of postgres/retention.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (r *repo) GetRetention(ctx context.Context, owner kernel.OwnerID) (int, error) {
	days, err := r.q.GetRetention(ctx, string(owner))
	err = notFound(err, "retention")
	if kernel.Is(err, kernel.KindNotFound) {
		return 0, nil // never set: archived artifacts are kept
	}
	return int(days), err
}

func (r *repo) SetRetention(ctx context.Context, owner kernel.OwnerID, days int, at time.Time) error {
	return wrap(r.q.SetRetention(ctx, db.SetRetentionParams{OwnerID: string(owner), ArchivedDays: int64(days), UpdatedAt: ms(at)}),
		"set retention")
}

func (r *repo) RetentionPolicies(ctx context.Context) ([]library.RetentionPolicy, error) {
	rows, err := r.q.RetentionPolicies(ctx)
	if err != nil {
		return nil, wrap(err, "list retention settings")
	}
	out := make([]library.RetentionPolicy, 0, len(rows))
	for _, p := range rows {
		out = append(out, library.RetentionPolicy{Owner: kernel.OwnerID(p.OwnerID), ArchivedDays: int(p.ArchivedDays)})
	}
	return out, nil
}

func (r *repo) ArchivedBefore(ctx context.Context, owner kernel.OwnerID, before time.Time, limit int) ([]string, error) {
	ids, err := r.q.ArchivedBefore(ctx, db.ArchivedBeforeParams{OwnerID: string(owner), Before: ms(before), MaxRows: int64(limit)})
	return ids, wrap(err, "list archived artifacts")
}

func (r *repo) DueDeletions(ctx context.Context, before time.Time, limit int) ([]library.DeletedRef, error) {
	rows, err := r.q.DueDeletions(ctx, db.DueDeletionsParams{Before: ms(before), MaxRows: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list deleted artifacts")
	}
	out := make([]library.DeletedRef, 0, len(rows))
	for _, d := range rows {
		out = append(out, library.DeletedRef{Owner: kernel.OwnerID(d.OwnerID), ArtifactID: d.ArtifactID})
	}
	return out, nil
}

// PurgeArtifact removes every row left of a deleted artifact, then the
// owner's records of the files it used that nothing else uses.
func (r *repo) PurgeArtifact(ctx context.Context, owner kernel.OwnerID, id string) ([]string, error) {
	o := string(owner)
	shas, err := r.q.ArtifactFileRefs(ctx, db.ArtifactFileRefsParams{OwnerID: o, ThreadID: id})
	if err != nil {
		return nil, wrap(err, "list the artifact's files")
	}
	steps := []struct {
		what string
		run  func() error
	}{
		{"attachments", func() error { return r.q.PurgeAttachments(ctx, db.PurgeAttachmentsParams{OwnerID: o, ThreadID: id}) }},
		{"posts", func() error { return r.q.PurgePosts(ctx, db.PurgePostsParams{OwnerID: o, ThreadID: id}) }},
		{"questions", func() error { return r.q.PurgeQuestions(ctx, db.PurgeQuestionsParams{OwnerID: o, ThreadID: id}) }},
		{"replies", func() error { return r.q.PurgeReplies(ctx, db.PurgeRepliesParams{OwnerID: o, ThreadID: id}) }},
		{"reads", func() error {
			return r.q.PurgeArtifactReads(ctx, db.PurgeArtifactReadsParams{OwnerID: o, ArtifactID: id})
		}},
		{"requests", func() error {
			return r.q.PurgeArtifactRequests(ctx, db.PurgeArtifactRequestsParams{OwnerID: o, ArtifactID: id})
		}},
		{"file uses", func() error {
			return r.q.PurgeArtifactFiles(ctx, db.PurgeArtifactFilesParams{OwnerID: o, ThreadID: id})
		}},
		{"notifications", func() error {
			return r.q.PurgeNotifications(ctx, db.PurgeNotificationsParams{OwnerID: o, ThreadID: id})
		}},
		{"deleted mark", func() error {
			return r.q.PurgeDeletedArtifact(ctx, db.PurgeDeletedArtifactParams{OwnerID: o, ArtifactID: id})
		}},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			return nil, wrap(err, "purge the artifact's "+s.what)
		}
	}
	return r.forgetUnused(ctx, o, shas)
}

// forgetUnused drops the owner's record of each file no artifact, draft or
// held copy uses any more, and returns those files.
func (r *repo) forgetUnused(ctx context.Context, owner string, shas []string) ([]string, error) {
	var gone []string
	for _, sha := range shas {
		n, err := r.q.FileReferenced(ctx, db.FileReferencedParams{OwnerID: owner, Sha256: sha})
		if err != nil {
			return nil, wrap(err, "check a file's uses")
		}
		if n > 0 {
			continue
		}
		if err := r.q.ForgetFile(ctx, db.ForgetFileParams{OwnerID: owner, Sha256: sha}); err != nil {
			return nil, wrap(err, "forget a file")
		}
		if err := r.q.ForgetFileUploads(ctx, db.ForgetFileUploadsParams{OwnerID: owner, Sha256: sha}); err != nil {
			return nil, wrap(err, "forget a file's uploader")
		}
		if err := r.q.AddPendingFile(ctx, sha); err != nil {
			return nil, wrap(err, "record a pending file deletion")
		}
		gone = append(gone, sha)
	}
	return gone, nil
}

// FileHolders is how many owners still keep a record of the file.
func (r *repo) FileHolders(ctx context.Context, sha256 string) (int, error) {
	n, err := r.q.FileHolders(ctx, sha256)
	return int(n), wrap(err, "count a file's owners")
}

// PendingFiles lists the files whose bytes still need deleting.
func (r *repo) PendingFiles(ctx context.Context, limit int) ([]string, error) {
	shas, err := r.q.ListPendingFiles(ctx, int64(limit))
	return shas, wrap(err, "list pending file deletions")
}

// ClearPendingFiles forgets files whose deletion storage accepted.
func (r *repo) ClearPendingFiles(ctx context.Context, sha256s []string) error {
	for _, sha := range sha256s {
		if err := r.q.ClearPendingFile(ctx, sha); err != nil {
			return wrap(err, "clear a pending file deletion")
		}
	}
	return nil
}
