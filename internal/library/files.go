package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// fileUse decides which files an agent may post: new ones, those its session
// posted first, and those of a thread it can read now. Knowing a file's
// hash is not enough: otherwise an agent could post a hidden artifact's file
// into its own thread and download it from there.
type fileUse struct {
	s      *Service
	a      Actor
	policy *permission.Policy // loaded on first need
}

func (s *Service) fileUse(a Actor) *fileUse { return &fileUse{s: s, a: a} }

// usable reports whether the agent may use the file: one nobody posted yet
// (this post makes it the session's), one its session posted first, or one
// of a thread it can read.
func (u *fileUse) usable(ctx context.Context, sha256 string) (bool, error) {
	use, err := u.s.files.FileUse(ctx, u.a.Owner, sha256, u.a.SessionID)
	if err != nil || !use.Stored || use.Mine {
		return err == nil, err
	}
	if u.policy == nil {
		p, err := u.s.policy(ctx, u.a, "")
		if err != nil {
			return false, err
		}
		u.policy = p
	}
	threads, err := u.s.store.FileThreads(ctx, u.a.Owner, sha256)
	if err != nil {
		return false, err
	}
	for i := range threads {
		if u.policy.Decide(threads[i].Artifact()) == permission.Read {
			return true, nil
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
		ok, err := u.usable(ctx, ref.SHA256)
		if err != nil {
			return err
		}
		if !ok {
			return notUploaded(ref)
		}
	}
	return nil
}

// notUploaded is files.Confirm's error for a file whose bytes aren't stored.
func notUploaded(ref media.FileRef) error {
	return kernel.Invalid("file %q (%s) is not uploaded", ref.Name, ref.SHA256[:12]).
		WithFix("upload it first: cadenza does this for you; retry the command")
}

// AgentPrepareUpload signs uploads for an agent session: existing only for
// files the session uploaded (see files.Service.PrepareAgentUpload).
func (s *Service) AgentPrepareUpload(ctx context.Context, a Actor, refs []media.FileRef) (spec.UploadResponse, error) {
	return s.files.PrepareAgentUpload(ctx, a.Owner, a.SessionID, refs)
}
