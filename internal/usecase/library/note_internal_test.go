package library

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// writtenRepo is a Repo whose canvas has a live draft with text that is no
// version yet; the rest is never called.
type writtenRepo struct{ Repo }

func (writtenRepo) ArtifactDraft(_ context.Context, owner kernel.OwnerID, id string) (*Draft, error) {
	return &Draft{ID: "d_1", Owner: owner, ArtifactID: id, Body: "typed since", Live: true, Revision: 7, KeptRevision: 6}, nil
}

// Text the owner saved after the server kept the canvas and before the
// agent's version is stored: the version is refused, not laid over it.
func TestAVersionIsRefusedOverTextThatArrivedMeanwhile(t *testing.T) {
	canvas := &Thread{ID: "t_1", Owner: "o"}
	post := &Post{ID: "p_1", Summary: "the agent's text", CreatedAt: time.Unix(1, 0)}
	err := (&Service{}).canvasVersion(context.Background(), writtenRepo{}, canvas, &postPlan{post: post})
	var e *kernel.Error
	if !kernel.Is(err, kernel.KindConflict) || !errors.As(err, &e) || e.ArtifactID != "t_1" || !strings.Contains(e.Error(), "is writing") {
		t.Fatalf("a version over unkept text: %v", err)
	}
}

// attachedRepo has a draft that got its canvas since it was read.
type attachedRepo struct{ Repo }

func (attachedRepo) LockOwner(context.Context, kernel.OwnerID) error { return nil }

// CountThreads is the limit's: the account is full.
func (attachedRepo) CountThreads(context.Context, kernel.OwnerID) (int64, error) { return 1, nil }

func (attachedRepo) GetDraftForUpdate(_ context.Context, owner kernel.OwnerID, id string) (*Draft, error) {
	return &Draft{ID: id, Owner: owner, ArtifactID: "t_first", Title: "Plan", Live: true, Revision: 1, KeptRevision: 1}, nil
}

// The server keeps a new canvas between an older app's Publish reading the
// draft and storing it: that would make a second canvas of the same text. It
// reads so also when that canvas took the account's last place.
func TestPublishRefusesADraftThatGotItsCanvasMeanwhile(t *testing.T) {
	read := &Draft{ID: "d_1", Owner: "o", Title: "Plan", Live: true, Revision: 1}
	_, created, err := (&Service{quota: oneArtifact{}}).draftCanvas(context.Background(), attachedRepo{}, read, 0, time.Unix(1, 0))
	if created || !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second canvas: %v, error %v", created, err)
	}
}

// oneArtifact is a limit of one artifact.
type oneArtifact struct{}

func (oneArtifact) Limits(kernel.OwnerID) kernel.AccountLimits {
	return kernel.AccountLimits{MaxArtifacts: 1}
}
