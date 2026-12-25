package sqlite

// This file is the source of postgres/retention.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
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
func (r *repo) PurgeArtifact(ctx context.Context, owner kernel.OwnerID, id string, content library.ContentFiles) ([]string, error) {
	o := string(owner)
	shas, err := r.deletedFiles(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	steps := []struct {
		what string
		run  func() error
	}{
		{"attachments", func() error { return r.q.PurgeAttachments(ctx, db.PurgeAttachmentsParams{OwnerID: o, ThreadID: id}) }},
		{"posts", func() error { return r.q.PurgePosts(ctx, db.PurgePostsParams{OwnerID: o, ThreadID: id}) }},
		{"questions", func() error { return r.q.PurgeQuestions(ctx, db.PurgeQuestionsParams{OwnerID: o, ThreadID: id}) }},
		{"replies", func() error { return r.q.PurgeReplies(ctx, db.PurgeRepliesParams{OwnerID: o, ThreadID: id}) }},
		{"receipts", func() error {
			return r.q.PurgeAnswerReceipts(ctx, db.PurgeAnswerReceiptsParams{OwnerID: o, ThreadID: id})
		}},
		{"reads", func() error {
			return r.q.PurgeArtifactReads(ctx, db.PurgeArtifactReadsParams{OwnerID: o, ArtifactID: id})
		}},
		{"requests", func() error {
			return r.q.PurgeArtifactRequests(ctx, db.PurgeArtifactRequestsParams{OwnerID: o, ArtifactID: id})
		}},
		{"file uses", func() error {
			return r.q.PurgeArtifactFiles(ctx, db.PurgeArtifactFilesParams{OwnerID: o, ThreadID: id})
		}},
		{"agent's archive", func() error {
			return r.q.EndAgentArchive(ctx, db.EndAgentArchiveParams{OwnerID: o, ArtifactID: id})
		}},
		{"unsent marks", func() error {
			return r.q.PurgeUnsentMarks(ctx, db.PurgeUnsentMarksParams{OwnerID: o, ArtifactID: id})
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
	// Last, and without waiting: whoever is storing a use of one of the files
	// holds its record until that use can be seen here.
	held, err := sqlstore.ClaimFiles(ctx, r.tx, dialect, owner, shas)
	if err != nil {
		return nil, err
	}
	unused, err := r.unusedFiles(ctx, owner, held, content)
	if err != nil {
		return nil, err
	}
	return unused, r.forgetFiles(ctx, o, unused)
}

// deletedFiles are the files a deleted artifact used, by the record and by its
// content, and those only its draft had included, once each and in order.
func (r *repo) deletedFiles(ctx context.Context, owner kernel.OwnerID, id string) ([]string, error) {
	shas, err := r.q.ArtifactFileRefs(ctx, db.ArtifactFileRefsParams{OwnerID: string(owner), ThreadID: id})
	if err != nil {
		return nil, wrap(err, "list the artifact's files")
	}
	used, err := sqlstore.ArtifactFiles(ctx, r.read, dialect, owner, id)
	if err != nil {
		return nil, err
	}
	shas = append(shas, used...)
	row, err := r.q.GetDeletedArtifact(ctx, db.GetDeletedArtifactParams{OwnerID: string(owner), ArtifactID: id})
	if err := notFound(err, "deleted artifact"); err != nil {
		return nil, err
	}
	x, err := fromJSON[removedArtifact](row.Snapshot)
	if err != nil {
		return nil, kernel.Internal(err, "decode the deleted artifact")
	}
	if x.Draft != nil {
		for _, f := range x.Draft.Files {
			shas = append(shas, f.SHA256)
			if f.PreviewSHA256 != "" {
				shas = append(shas, f.PreviewSHA256)
			}
		}
	}
	slices.Sort(shas)
	return slices.Compact(shas), nil
}

// FilesInContent looks for the deleted artifacts' files in all the owner has.
func (r *repo) FilesInContent(ctx context.Context, owner kernel.OwnerID, ids []string) (library.ContentFiles, error) {
	var shas []string
	for _, id := range ids {
		used, err := r.deletedFiles(ctx, owner, id)
		if ctx.Err() != nil {
			return library.ContentFiles{}, err
		}
		if err != nil {
			continue // brought back meanwhile, or unreadable: its own purge says so
		}
		shas = append(shas, used...)
	}
	return sqlstore.FilesInContent(ctx, r.read, dialect, owner, shas)
}

// anyContent reports whether one of the artifacts still has content.
func (r *repo) anyContent(ctx context.Context, owner string, ids []string) (bool, error) {
	for _, id := range ids {
		n, err := r.q.ArtifactContent(ctx, db.ArtifactContentParams{OwnerID: owner, ThreadID: id})
		if err != nil {
			return false, wrap(err, "check an artifact's content")
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// KeepFiles holds the files' records until the transaction ends.
func (r *repo) KeepFiles(ctx context.Context, owner kernel.OwnerID, sha256s []string) ([]string, error) {
	return sqlstore.KeepFiles(ctx, r.tx, dialect, owner, sha256s)
}

// unusedFiles are those of the files no artifact, draft or held copy of the
// owner uses any more. The transaction holds their records, so no new use can
// be saved before it ends.
func (r *repo) unusedFiles(ctx context.Context, owner kernel.OwnerID, held []string, content library.ContentFiles) ([]string, error) {
	var unused []string
	for _, sha := range held {
		n, err := r.q.FileReferenced(ctx, db.FileReferencedParams{OwnerID: string(owner), Sha256: sha})
		if err != nil {
			return nil, wrap(err, "check a file's uses")
		}
		if n > 0 {
			continue
		}
		used, err := r.anyContent(ctx, string(owner), content.Named[sha])
		if err != nil {
			return nil, err
		}
		if !used {
			unused = append(unused, sha)
		}
	}
	named, err := sqlstore.FilesInNewContent(ctx, r.read, dialect, owner, unused, content)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(unused, func(sha string) bool { return named[sha] }), nil
}

// forgetFiles drops the owner's records of the files and marks their bytes
// for deletion.
func (r *repo) forgetFiles(ctx context.Context, owner string, shas []string) error {
	for _, sha := range shas {
		if err := r.q.ForgetFile(ctx, db.ForgetFileParams{OwnerID: owner, Sha256: sha}); err != nil {
			return wrap(err, "forget a file")
		}
		if err := r.q.ForgetFileUploads(ctx, db.ForgetFileUploadsParams{OwnerID: owner, Sha256: sha}); err != nil {
			return wrap(err, "forget a file's uploader")
		}
		if err := r.q.AddPendingFile(ctx, sha); err != nil {
			return wrap(err, "record a pending file deletion")
		}
	}
	return nil
}

// PendingFiles lists the files whose bytes still need deleting, after the
// hash after.
func (r *repo) PendingFiles(ctx context.Context, after string, limit int) ([]string, error) {
	shas, err := r.q.ListPendingFiles(ctx, db.ListPendingFilesParams{AfterSha256: after, RowLimit: int64(limit)})
	return shas, wrap(err, "list pending file deletions")
}
