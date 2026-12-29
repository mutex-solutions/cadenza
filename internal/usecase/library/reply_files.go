package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// ReplyFiles signs new links to the files of a reply: those the agent got with
// it stop working after a few minutes. Only the session the reply was sent to
// gets them, and only while it still gets that artifact's replies; for any
// other the reply is not there.
func (s *Service) ReplyFiles(ctx context.Context, a Actor, replyID string) (ReplyFiles, error) {
	rep, err := s.store.GetReply(ctx, a.Owner, replyID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return ReplyFiles{}, err
	}
	missing := kernel.NotFound("reply %s is not for this session", replyID).
		WithFix("pass the id of a reply this session got from `cadenza inbox` or `cadenza wait`")
	if err != nil || rep.SessionID != a.SessionID {
		return ReplyFiles{}, missing
	}
	if err := s.stillGets(ctx, newReader(s.store, a, s.clock.Now()), rep.ThreadID, missing); err != nil {
		return ReplyFiles{}, err
	}
	files, err := s.signedFiles(ctx, a.Owner, rep.Files)
	if files == nil {
		files = []ResponseFile{} // a reply without files: an empty list, never null
	}
	if err != nil {
		return ReplyFiles{}, err
	}
	from, err := s.sayersTo(a.Owner).of(ctx, rep.Author, rep.AuthorAgent)
	return ReplyFiles{ReplyID: rep.ID, NextStep: media.FilesStepFrom(media.SentBy(from, len(files))), Files: files}, err
}

// signedFiles are a reply's files as the agent receives them, with signed links.
func (s *Service) signedFiles(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) ([]ResponseFile, error) {
	var out []ResponseFile
	for _, f := range refs {
		u, err := s.files.DownloadURL(ctx, owner, f.SHA256, f.Name)
		if err != nil {
			return out, err
		}
		out = append(out, ResponseFile{FileRef: f.Shown(), URL: u.URL})
	}
	return out, nil
}
