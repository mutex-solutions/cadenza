package sharing

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

type pendingUploads struct {
	files.Repo
	count int
}

func (*pendingUploads) GetFile(context.Context, kernel.OwnerID, string) (*files.Record, error) {
	return nil, kernel.NotFound("new file")
}
func (p *pendingUploads) UploadGrantTime(_ context.Context, _ kernel.OwnerID, since time.Time, skip int) (time.Time, error) {
	if p.count > skip {
		return since.Add(time.Minute), nil
	}
	return time.Time{}, nil
}
func (p *pendingUploads) GrantUpload(context.Context, kernel.OwnerID, string, files.Grant, time.Time, time.Time) error {
	p.count++
	return nil
}

type uploadSink struct{ files.BlobStore }

func (uploadSink) VerifiesHash() bool { return true }
func (uploadSink) PresignPut(context.Context, string, media.FileRef, time.Duration) (files.Upload, error) {
	return files.Upload{}, nil
}

func TestCopyUploadLeavesRoomForThePerson(t *testing.T) {
	p := &pendingUploads{count: 19999}
	fs := files.NewService(p, uploadSink{}, kernel.NewFakeClock(time.Unix(100, 0)))
	s := Service{d: Deps{Files: fs}}
	k := &sharingdomain.HostKey{Owner: "one"}
	refs := []media.FileRef{{Name: "plan.png", Type: media.TypePNG, Size: 1, SHA256: strings.Repeat("a", 64)}}
	if _, err := s.IncomingUpload(t.Context(), k, refs); err != nil {
		t.Fatal(err)
	}
	if _, err := s.IncomingUpload(t.Context(), k, refs); !kernel.Is(err, kernel.KindRateLimited) {
		t.Errorf("copy upload 20001: %v", err)
	}
	if _, err := fs.PrepareUpload(t.Context(), k.Owner, refs); err != nil {
		t.Fatal(err)
	}
}
