package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An open report has room for three long reasons. A further one is refused in
// words, never left out behind a success; reporting without a reason, or with
// one that is there already, still works.
func TestAFurtherReasonWithoutRoomIsRefused(t *testing.T) {
	f := setup(t)
	id, _ := f.textOnly(t, "text")
	long := []string{strings.Repeat("ế", 1000), strings.Repeat("𝄞", 1000), strings.Repeat("c", 1000), strings.Repeat("d", 1000)}
	for _, why := range long[:3] {
		must(t, f.Sharing.ReportShared(ctx, f.chi, id, why, 0))
	}
	before := f.onlyReport(t).Reason
	err := f.Sharing.ReportShared(ctx, f.chi, id, long[3], 0)
	wantKind(t, err, kernel.KindConflict, "a reason that has no room")
	if !strings.Contains(err.Error(), "no room for another reason") {
		t.Errorf("the reporter reads %v", err)
	}
	if after := f.onlyReport(t).Reason; after != before {
		t.Errorf("the refused reason changed what is stored: %d bytes, were %d", len(after), len(before))
	}
	short := strings.Repeat("e", 120) // takes the room that is left
	for _, why := range []string{long[1], short, ""} {
		must(t, f.Sharing.ReportShared(ctx, f.chi, id, why, 0))
	}
	stored := f.onlyReport(t).Reason
	for _, why := range append([]string{short}, long[:3]...) {
		if strings.Count(stored, why) != 1 {
			t.Errorf("the admins don't read the reason of %q", why[:4])
		}
	}
}

// Block and report with a reason that has no room blocks nobody.
func TestBlockingWithAReasonWithoutRoomBlocksNobody(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	for _, letter := range []string{"a", "b", "c"} {
		_, err := f.Sharing.Answer(ctx, f.chi, id, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: strings.Repeat(letter, 1000)})
		must(t, err)
		_, err = f.Sharing.Undo(ctx, f.chi, id)
		must(t, err)
	}
	_, err := f.Sharing.Answer(ctx, f.chi, id, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: strings.Repeat("d", 1000)})
	wantKind(t, err, kernel.KindConflict, "blocking with a reason that has no room")
	if len(f.shared(t, f.chi)) != 1 {
		t.Fatal("the refused answer blocked the sender")
	}
	_, err = f.Sharing.Answer(ctx, f.chi, id, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: ""})
	must(t, err)
	if len(f.shared(t, f.chi)) != 0 {
		t.Fatal("blocking without a reason blocked nobody")
	}
}
