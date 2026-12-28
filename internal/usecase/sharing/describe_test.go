package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase"
)

// A copy.shared notification names the sender and the title; the event
// describer sends it here and everything else to the library.
func TestDescribeShared(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	f.send(t, "@bao")
	id := f.shared(t, f.bao)[0].ID
	d := usecase.Describer(f.Library, f.Sharing)
	info, err := d.Describe(ctx, eventlogdomain.Event{Owner: f.bao, Kind: eventlogdomain.EventCopyShared, RefID: id})
	must(t, err)
	if info.Agent.Name != "ana" || info.Title != "Plan" || info.ThreadID != "" {
		t.Fatalf("info %+v", info)
	}
	_, err = f.Sharing.DescribeShared(ctx, f.chi, id)
	wantKind(t, err, kernel.KindNotFound, "someone it wasn't sent to")
	if err.Error() != "this isn't shared with you" {
		t.Fatalf("the refusal reads %q", err)
	}
	if info, err := d.Describe(ctx, eventlogdomain.Event{Owner: f.ana, Kind: eventlogdomain.EventThreadReady, ThreadID: f.artifact}); err != nil || info.Title == "" {
		t.Fatalf("library event %+v %v", info, err)
	}
}
