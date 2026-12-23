package sqlite

// This file is the source of postgres/retention.go: `make gen` copies it with
// the package name and import path changed. Edit it here only.

import (
	"context"
	"slices"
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

// sortedHashes is each hash once, in order: file rows are always locked in
// this order, so two transactions sharing files can't deadlock.
func sortedHashes(shas []string) []string {
	out := slices.DeleteFunc(slices.Clone(shas), func(s string) bool { return s == "" })
	slices.Sort(out)
	return slices.Compact(out)
}

// forgetUnused drops the owner's record of each file no artifact, draft or
// held copy uses any more, and returns those files. It locks the record
// before it looks for uses, so it sees the use of whoever held it.
func (r *repo) forgetUnused(ctx context.Context, owner string, shas []string) ([]string, error) {
	var gone []string
	for _, sha := range sortedHashes(shas) {
		if _, err := r.q.LockFile(ctx, db.LockFileParams{OwnerID: owner, Sha256: sha}); err != nil {
			return nil, wrap(err, "lock a file")
		}
		used, err := r.FileUsed(ctx, library.OwnedFile{Owner: kernel.OwnerID(owner), SHA256: sha})
		if err != nil {
			return nil, err
		}
		if used {
			continue
		}
		if err := r.q.ForgetFile(ctx, db.ForgetFileParams{OwnerID: owner, Sha256: sha}); err != nil {
			return nil, wrap(err, "forget a file")
		}
		if err := r.q.ForgetFileUploads(ctx, db.ForgetFileUploadsParams{OwnerID: owner, Sha256: sha}); err != nil {
			return nil, wrap(err, "forget a file's uploader")
		}
		if err := r.AddPendingFile(ctx, sha); err != nil {
			return nil, err
		}
		gone = append(gone, sha)
	}
	return gone, nil
}

// FileUsed reports whether an artifact, draft or held copy uses the file.
func (r *repo) FileUsed(ctx context.Context, f library.OwnedFile) (bool, error) {
	n, err := r.q.FileReferenced(ctx, db.FileReferencedParams{OwnerID: string(f.Owner), Sha256: f.SHA256})
	return n > 0, wrap(err, "check a file's uses")
}

// ForgetUnused is forgetUnused for one file the sweep found.
func (r *repo) ForgetUnused(ctx context.Context, f library.OwnedFile) error {
	_, err := r.forgetUnused(ctx, string(f.Owner), []string{f.SHA256})
	return err
}

// HoldFiles locks the owner's records of the files, which must all be there.
func (r *repo) HoldFiles(ctx context.Context, owner kernel.OwnerID, sha256s []string) error {
	for _, sha := range sortedHashes(sha256s) {
		n, err := r.q.LockFile(ctx, db.LockFileParams{OwnerID: string(owner), Sha256: sha})
		if err != nil {
			return wrap(err, "lock a file")
		}
		if n == 0 {
			return kernel.Conflict("file %.12s was just removed because nothing used it", sha).
				WithFix("upload the file again and retry")
		}
	}
	return nil
}

// UnpostedFiles lists stored files no artifact has.
func (r *repo) UnpostedFiles(ctx context.Context, before time.Time, from, below string, limit int) ([]library.OwnedFile, error) {
	rows, err := r.q.ListUnpostedFiles(ctx, db.ListUnpostedFilesParams{Before: ms(before), FromSha256: from, BelowSha256: below,
		MaxRows: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list files no artifact has")
	}
	out := make([]library.OwnedFile, 0, len(rows))
	for _, x := range rows {
		out = append(out, library.OwnedFile{Owner: kernel.OwnerID(x.OwnerID), SHA256: x.Sha256})
	}
	return out, nil
}

// FileHolders is how many owners still keep a record of the file.
func (r *repo) FileHolders(ctx context.Context, sha256 string) (int, error) {
	n, err := r.q.FileHolders(ctx, sha256)
	return int(n), wrap(err, "count a file's owners")
}

// PendingFiles lists the files whose bytes still need deleting.
func (r *repo) PendingFiles(ctx context.Context, after string, limit int) ([]string, error) {
	shas, err := r.q.ListPendingFiles(ctx, db.ListPendingFilesParams{After: after, RowLimit: int64(limit)})
	return shas, wrap(err, "list pending file deletions")
}
