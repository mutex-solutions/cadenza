package library

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// lookedUp counts the artifacts looked up; each is the caller's own.
type lookedUp struct {
	Store
	n int
}

func (l *lookedUp) GetThread(_ context.Context, owner kernel.OwnerID, id string) (*Thread, error) {
	l.n++
	return &Thread{ID: id, Owner: owner}, nil
}

// Opening an artifact looks up no more per comment than one can attach, also
// when a stored one names more.
func TestACommentCostsAtMostTheArtifactsItCanAttach(t *testing.T) {
	ids := make([]string, 1000)
	for i := range ids {
		ids[i] = fmt.Sprintf("t_%d", i)
	}
	store := &lookedUp{}
	got, err := (&Service{store: store}).opens(t.Context(), "o_1", []ReplyView{{Response: Response{Artifacts: ids}}})
	if err != nil {
		t.Fatal(err)
	}
	if store.n != MaxReplyArtifacts || !got["t_0"] || got["t_10"] {
		t.Fatalf("%d artifacts were looked up, want %d", store.n, MaxReplyArtifacts)
	}
}

func TestOpeningRepliesLooksUpOneThousandDistinctArtifactsAtMost(t *testing.T) {
	var replies []ReplyView
	for i := range 1002 {
		replies = append(replies, ReplyView{Response: Response{Artifacts: []string{"first", fmt.Sprint(i)}}})
	}
	store := &lookedUp{}
	got, err := (&Service{store: store}).opens(t.Context(), "o_1", replies)
	if err != nil || store.n != 1000 || !got["998"] || got["999"] {
		t.Fatalf("lookups %d: %v", store.n, err)
	}
}
