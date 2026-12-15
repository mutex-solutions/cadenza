package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An admin closing a report with "removed" takes the copy down; one already
// gone counts as removed.
func TestTakedownRemovesTheReportedCopy(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	items := f.shared(t, f.bao)
	td := sharing.NewTakedowns(f.Store.Sharing(), f.Clock)
	must(t, td.RemoveReported(ctx, account.Report{TargetRef: items[0].ID}))
	if left := f.shared(t, f.bao); len(left) != 0 {
		t.Fatalf("still shared %+v", left)
	}
	must(t, td.RemoveReported(ctx, account.Report{TargetRef: "c_missing"}))
	_, err := f.Sharing.SharedTitle(ctx, f.bao, items[0].ID)
	wantKind(t, err, kernel.KindNotFound, "a removed copy")
}
