package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// checkDueCursor checks that sent is the only copy due, in its own lane only.
func checkDueCursor(t *testing.T, st sharing.Store, sent *sharingdomain.Sent) {
	t.Helper()
	lane := sharing.SyncLane{Owner: sent.Owner, HostID: sent.HostID}
	if lanes, err := st.ListSyncLanes(ctx); err != nil || len(lanes) != 1 || lanes[0] != lane {
		t.Fatalf("lanes: %+v %v", lanes, err)
	}
	for _, other := range []sharing.SyncLane{{Owner: "bao", HostID: sent.HostID}, {Owner: sent.Owner, HostID: "sh_other"}} {
		if page, err := st.ListAutoSync(ctx, other, time.Time{}, "", 10); err != nil || len(page) != 0 {
			t.Fatalf("copies of another lane: %+v %v", page, err)
		}
	}
	auto, err := st.ListAutoSync(ctx, lane, time.Time{}, "", 10)
	if err != nil || len(auto) != 1 || auto[0].ID != sent.ID {
		t.Fatalf("auto sync: %+v %v", auto, err)
	}
	if page, err := st.ListAutoSync(ctx, lane, sent.UpdatedAt, sent.ID, 10); err != nil || len(page) != 0 {
		t.Fatalf("after the cursor: %+v %v", page, err)
	}
}
