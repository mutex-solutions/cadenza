package library

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Upload adds files the owner uploaded as one artifact, published at once
// as version 1. Repeating a call with the same retry id returns the
// first result, also when both arrive at once; once that artifact is
// deleted, a repeat is "not found".
func (s *Service) Upload(ctx context.Context, owner kernel.OwnerID, in UploadArtifactInput) (PublishOutput, error) {
	if len(in.Files) == 0 {
		return PublishOutput{}, kernel.Invalid("an upload needs at least one file").WithFix("upload the files first, then pass them")
	}
	for _, f := range in.Files {
		if f.Block != nil {
			return PublishOutput{}, kernel.Invalid("attach the filled page without its block record")
		}
	}
	if err := checkFiles(in.Files); err != nil {
		return PublishOutput{}, err
	}
	return s.upload(ctx, owner, in, nil, nil)
}

func (s *Service) upload(ctx context.Context, owner kernel.OwnerID, in UploadArtifactInput, scene *DrawingInput, page *Attachment) (PublishOutput, error) {
	title := in.Title
	if title == "" {
		title = titleOf(in.Files[0])
	}
	if err := checkText("retry_id", in.RetryID, false, MaxRetryID); err != nil {
		return PublishOutput{}, err
	}
	rule, err := permissiondomain.NewRule(in.Rule, in.MachineID)
	if err != nil {
		return PublishOutput{}, err
	}
	if err := s.roomUnlessMade(ctx, owner, func() error { return uploadedBefore(ctx, s.store, owner, in.RetryID) }); err != nil {
		return PublishOutput{}, err
	}
	kind := librarydomain.KindUpload
	if scene != nil {
		kind = librarydomain.KindDrawing
	} else if err := s.files.Confirm(ctx, owner, withPreviews(in.Files)); err != nil {
		return PublishOutput{}, err
	}
	if page != nil {
		kind = librarydomain.KindPage
	}
	now := s.clock.Now()
	t, err := NewOwnerArtifact(owner, kind, title, now)
	if err != nil {
		return PublishOutput{}, err
	}
	t.ClientID, t.ClientName = in.ClientID, in.ClientName
	v := version{title: title, files: in.Files, retryID: in.RetryID, at: now}
	if page != nil {
		v.files = nil
		v.blocks = []Attachment{*page}
		v.blockFiles = in.Files
	}
	attempt := uploadAttempt{owner: owner, retryID: in.RetryID, t: t, v: v, aud: uploadAudience{rule: rule, hidden: in.Hidden, unsaid: in.unsaid, ruleOnly: in.ruleOnly, at: now}}
	var out PublishOutput
	save := func(record files.RecordFiles) error {
		attempt.record = record
		if scene != nil {
			refs, words, err := s.checkDrawing(ctx, *scene)
			if err != nil {
				return err
			}
			attempt.v.files, attempt.v.body = refs, words
		}
		out, err = s.tryUpload(ctx, attempt)
		return err
	}
	if scene != nil {
		err = s.files.ConfirmWith(ctx, owner, withPreviews(in.Files), save)
	} else {
		err = save(nil)
	}
	if err == nil {
		out.Rule, out.MachineID, out.Hidden = rule.Kind(), rule.MachineID(), in.Hidden
	}
	return out, err
}

// pictureEndings are the endings a title goes without, the same as in the
// apps (uploadTitle). Some pictures, such as an SVG, are stored as plain files.
var pictureEndings = []string{".png", ".jpg", ".jpeg", ".webp", ".heic", ".heif", ".avif", ".gif", ".bmp", ".tif", ".tiff", ".svg"}

// titleOf names an upload after its file: a picture without its ending,
// unless nothing else is left.
func titleOf(f media.FileRef) string {
	ext := path.Ext(f.Name)
	base := strings.TrimSuffix(f.Name, ext)
	if strings.TrimSpace(base) == "" || !slices.Contains(pictureEndings, strings.ToLower(ext)) {
		return f.Name
	}
	return base
}

// uploadAttempt is one try at storing a new owner upload.
type uploadAttempt struct {
	record  files.RecordFiles
	owner   kernel.OwnerID
	retryID string
	t       *Thread
	v       version
	aud     uploadAudience
}

// uploadOnce stores the upload, or replays the one with the same retry id.
func (s *Service) uploadOnce(ctx context.Context, a uploadAttempt) (PublishOutput, bool, error) {
	var out PublishOutput
	attemptedInsert := false
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		// Before the look for an earlier try: one at the same moment may take
		// the last place, and this one then returns its result.
		if err := r.LockOwner(ctx, a.owner); err != nil {
			return err
		}
		prev, found, err := replay(ctx, r, a.owner, a.retryID)
		if found || err != nil {
			out = prev
			if err != nil {
				return err
			}
			return checkReplayAudience(ctx, r, a.owner, prev.ArtifactID, a.retryID, a.aud)
		}
		if err := s.checkQuota(ctx, r, a.owner); err != nil {
			return err
		}
		if a.record != nil {
			if err := a.record(ctx, r); err != nil {
				return err
			}
		}
		attemptedInsert = true
		if out, err = s.publishIn(ctx, r, rec, a.t, true, a.v); err != nil {
			return err
		}
		return s.applyUploadAudience(ctx, r, rec, a.t, a.aud)
	})
	return out, attemptedInsert, err
}

// checkReplayAudience refuses a retry that asks for a different audience
// than the upload was made with. An owner change made after the upload
// stays in effect, and the retry still returns the first result.
func checkReplayAudience(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID, retryID string, aud uploadAudience) error {
	if aud.unsaid {
		return nil
	}
	t, err := r.GetThread(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	set, err := r.GetArtifactSetting(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	// Owner changes are dated after creation (see permission.SetArtifactAccess).
	if set.UpdatedAt.After(t.CreatedAt) {
		return nil
	}
	if set.Rule.Kind() == aud.rule.Kind() && set.Rule.MachineID() == aud.rule.MachineID() && (set.Hidden == aud.hidden || aud.ruleOnly) {
		return nil
	}
	return kernel.Conflict("the upload with retry id %s was already made with a different audience", retryID).
		WithFix("use a new retry_id to upload with the audience you choose").
		WithArtifact(artifactID)
}

// uploadAudience is the audience an upload was created with.
type uploadAudience struct {
	rule   permissiondomain.Rule
	hidden bool
	// unsaid: the app named none, and how new notes start decided.
	unsaid bool
	// ruleOnly: the app didn't say hidden, so a retry may find it either way.
	ruleOnly bool
	at       time.Time
}

// applyUploadAudience stores the audience an upload was created with in the
// upload's transaction, so the artifact is never readable
// by more than the owner chose. An omitted audience changes nothing.
func (s *Service) applyUploadAudience(ctx context.Context, r Repo, rec *recorder, t *Thread, aud uploadAudience) error {
	set := permissiondomain.Setting{ArtifactID: t.ID, Rule: aud.rule, Hidden: aud.hidden, UpdatedAt: aud.at}
	if set.IsDefault() {
		return nil
	}
	if m := aud.rule.MachineID(); m != "" {
		live, err := r.SubjectLive(ctx, t.Owner, permissiondomain.ScopeMachine, m)
		if err != nil {
			return err
		}
		if !live {
			return kernel.NotFound("machine %s not found", m).WithFix("pick a machine from the machines list")
		}
	}
	if err := r.SaveArtifactSetting(ctx, t.Owner, set); err != nil {
		return err
	}
	if aud.unsaid {
		// Nobody changed who can read it: it began this way, as its creation already tells.
		return nil
	}
	return rec.addAccess(ctx, ownerEvent(t.Owner, eventlogdomain.EventAccessChanged, t, t.ID, aud.at), ByPerson(t.Owner))
}

func (s *Service) tryUpload(ctx context.Context, attempt uploadAttempt) (PublishOutput, error) {

	out, attemptedInsert, err := s.uploadOnce(ctx, attempt)
	// Two uploads with the same retry id at once: the one that lost the
	// insert returns the winner's. A replay conflict is not retried.
	if kernel.Is(err, kernel.KindConflict) && attempt.retryID != "" && attemptedInsert {
		out, _, err = s.uploadOnce(ctx, attempt)
	}
	return out, err
}
