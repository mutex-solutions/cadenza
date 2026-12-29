package library

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// fileUse decides which files an agent may post: new ones, those its session
// posted first or uploaded again, and those of a thread it can read now.
// Knowing a file's hash is not enough: otherwise an agent could post a hidden
// artifact's file into its own thread and download it from there.
type fileUse struct {
	s *Service
	a Actor
	// fresh are the files usable found without a record: this post is to be
	// their first.
	fresh []media.FileRef
}

func (s *Service) fileUse(a Actor) *fileUse { return &fileUse{s: s, a: a} }

// usable reports whether the agent may use the file: one nobody posted yet
// (this post makes it the session's), one its session posted first, one
// whose bytes it has just uploaded again (it holds them, whatever it may
// read), or one of a thread it can read.
func (u *fileUse) usable(ctx context.Context, ref media.FileRef) (bool, error) {
	sha256 := ref.SHA256
	use, err := u.s.files.FileUse(ctx, u.a.Owner, sha256, u.a.SessionID)
	if err != nil {
		return false, err
	}
	if !use.Stored {
		u.fresh = append(u.fresh, ref)
		return true, nil
	}
	if use.Mine {
		return true, nil
	}
	if ok, err := u.s.files.Reuploaded(ctx, u.a.Owner, u.a.SessionID, ref); err != nil || ok {
		return ok, err
	}
	return u.s.fileReadable(ctx, u.a, sha256)
}

// fileReadable reports whether the agent can read a thread that holds the
// file now. A thread holds every file its posts used, except the
// owner's artifacts: agents read only their latest version, so only that
// version's files count (a file dropped from a canvas is not linkable), and
// files of replies to another session: those went to that one only.
// The threads are read a page at a time until one decides: a file the owner
// uploaded to many artifacts must not hide the one thread the agent can read.
// Those hidden from it are left out: a file only they hold is not found, in as
// many reads as one nobody stored.
func (s *Service) fileReadable(ctx context.Context, a Actor, sha256 string) (bool, error) {
	owner, after := a.Owner, ""
	for {
		threads, err := s.store.FileThreads(ctx, a.viewer(), sha256, after, fileThreadsPage)
		if err != nil || len(threads) == 0 {
			return false, err
		}
		ids := make([]string, len(threads))
		for i := range threads {
			ids[i] = threads[i].ID
		}
		p, err := s.policy(ctx, a, ids...)
		if err != nil {
			return false, err
		}
		for i := range threads {
			if p.Decide(threads[i].Artifact()) != permissiondomain.Read {
				continue
			}
			if !threads[i].OwnerMade() {
				others, err := s.store.SentToOthers(ctx, owner, FileFor{ThreadID: threads[i].ID, SessionID: a.SessionID, SHA256: sha256})
				if err != nil || !others {
					return err == nil, err
				}
				continue
			}
			ok, err := s.inTextNow(ctx, owner, threads[i].ID, sha256)
			if err != nil || ok {
				return ok, err
			}
		}
		if len(threads) < fileThreadsPage {
			return false, nil
		}
		after = threads[len(threads)-1].ID
	}
}

// fileThreadsPage is how many of a file's threads the file check reads at once.
const fileThreadsPage = 100

// inTextNow is inLatestVersion after keeping what the owner wrote in the
// canvas since: they may have removed the file. A canvas whose latest version
// doesn't hold it is left alone.
func (s *Service) inTextNow(ctx context.Context, owner kernel.OwnerID, id, sha256 string) (bool, error) {
	if ok, err := s.inLatestVersion(ctx, owner, id, sha256); err != nil || !ok {
		return false, err
	}
	if err := s.KeepNote(ctx, owner, id); err != nil {
		return false, err
	}
	return s.inLatestVersion(ctx, owner, id, sha256)
}

// inLatestVersion reports whether the artifact's latest post holds the file
// or its preview.
func (s *Service) inLatestVersion(ctx context.Context, owner kernel.OwnerID, id, sha256 string) (bool, error) {
	posts, err := s.store.ListPosts(ctx, owner, id)
	if err != nil || len(posts) == 0 {
		return false, err
	}
	for _, a := range posts[len(posts)-1].Attachments {
		refs := template.ViewFiles(a.View)
		if a.File != nil {
			refs = append(refs, *a.File)
		}
		for _, f := range refs {
			if f.HasHash(sha256) {
				return true, nil
			}
		}
	}
	return false, nil
}

// checkUse refuses a post whose files the agent may not use, worded exactly
// like a file that was never uploaded, so it says nothing about what exists.
func (u *fileUse) checkUse(ctx context.Context, refs []media.FileRef) error {
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref.SHA256] {
			continue
		}
		seen[ref.SHA256] = true
		ok, err := u.usable(ctx, ref)
		if err != nil {
			return err
		}
		if !ok {
			return files.NotUploaded(ref)
		}
	}
	return nil
}

// isFresh reports whether usable found no record of the file.
func (u *fileUse) isFresh(ref media.FileRef) bool {
	return slices.ContainsFunc(u.fresh, func(f media.FileRef) bool { return f.SHA256 == ref.SHA256 })
}

// checkFirst checks the files that had no record again, now that they are
// confirmed: another session may have posted one first in the meantime, and
// then this one needs an upload of its own like for any stored file.
func (u *fileUse) checkFirst(ctx context.Context) error {
	return u.checkUse(ctx, u.fresh)
}

// keepFiles makes sure the files a transaction is about to store a use of are
// still there, and stay: Confirm ran before it, and a purge may have forgotten
// one since. The upload has to be made again then.
func keepFiles(ctx context.Context, r Repo, owner kernel.OwnerID, refs []media.FileRef) error {
	missing, err := r.KeepFiles(ctx, owner, hashes(refs))
	if err != nil || len(missing) == 0 {
		return err
	}
	for _, ref := range refs {
		if ref.SHA256 == missing[0] {
			return files.NotUploaded(ref)
		}
	}
	return nil
}

// AgentPrepareUpload signs uploads for an agent session: existing only for
// files the session uploaded (see files.Service.PrepareAgentUpload).
func (s *Service) AgentPrepareUpload(ctx context.Context, a Actor, refs []media.FileRef) (files.UploadResponse, error) {
	stored := make([]media.FileRef, len(refs))
	for i, r := range refs {
		stored[i] = r.Stored()
	}
	return s.files.PrepareAgentUpload(ctx, a.Owner, a.SessionID, stored)
}
