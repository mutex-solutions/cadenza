package notify_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Versions the server keeps of what the owner writes are the owner's own
// text: neither the saves nor the versions notify anybody.
func TestVersionsKeptOfYourOwnWritingNotifyNobody(t *testing.T) {
	e, owner, _ := setup(t)
	sub := e.Bus.Subscribe(500)
	defer sub.Close()
	draft, rev := "", int64(0)
	for i := range 20 {
		out, err := e.Library.SaveDraft(ctx, owner, library.DraftInput{ID: draft, Title: "Trip", Body: fmt.Sprint("line ", i), Revision: &rev, Live: true})
		if err != nil {
			t.Fatal(err)
		}
		draft, rev = out.ID, out.Revision
		e.Clock.Advance(library.KeepAfter + time.Second)
		if _, err := e.Library.KeepResting(ctx); err != nil {
			t.Fatal(err)
		}
	}
	v, err := e.Library.Draft(ctx, owner, draft)
	if err != nil {
		t.Fatal(err)
	}
	if tv, err := e.Library.ThreadView(ctx, owner, v.ArtifactID); err != nil || len(tv.Posts) != 20 {
		t.Fatalf("20 versions were kept: %d %v", len(tv.Posts), err)
	}
	handled := 0
	for len(sub.C) > 0 {
		if err := e.Notify.Handle(ctx, <-sub.C); err != nil {
			t.Fatal(err)
		}
		handled++
	}
	if msgs := e.Push.Messages(); handled < 40 || len(msgs) != 0 {
		t.Fatalf("%d events gave %d notifications, want none: %+v", handled, len(msgs), msgs)
	}
}
