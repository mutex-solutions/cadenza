package backup

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

func helperStamp(h sqlstore.OpenHelper) string {
	sum := sha256.Sum256([]byte(h.Owner + "\x00" + h.Machine + "\x00" + h.Verify))
	return hex.EncodeToString(sum[:])
}

func (f *openFile) saveHelpers(open sqlstore.OpenThings) {
	f.RemovedHelpers = open.RemovedHelpers
	f.BlockedHelpers = map[string]bool{}
	f.UnmatchedHelpers = map[string]bool{}
	for _, h := range open.Helpers {
		switch h.State {
		case "nomatch":
			f.UnmatchedHelpers[helperStamp(h)] = true
		case "blocked":
			f.BlockedHelpers[helperStamp(h)] = true
		}
	}
}

func (f openFile) compareHelpers(open sqlstore.OpenThings, closed *sqlstore.OpenThings, out *Reopened) {
	if open.RemovedHelpers == nil || f.RemovedHelpers == nil || out.Access == nil {
		return
	}
	type identity struct{ owner, verify string }
	removed := map[identity]bool{}
	for _, r := range open.RemovedHelpers {
		removed[identity{r.Owner, r.Verify}] = true
	}
	for _, r := range f.RemovedHelpers {
		id := identity{r.Owner, r.Verify}
		if !removed[id] {
			removed[id] = true
			closed.RemovedHelpers = append(closed.RemovedHelpers, r)
			out.Access["key_removed_helpers"]++
		}
	}
	for _, h := range open.Helpers {
		switch {
		case removed[identity{h.Owner, h.Verify}]:
			h.State = "removed"
		case h.Changed > f.SavedAt.UnixMilli():
			continue
		case h.State != "nomatch" && f.UnmatchedHelpers[helperStamp(h)]:
			h.State = "nomatch"
		case h.State != "blocked" && f.BlockedHelpers[helperStamp(h)]:
			h.State = "blocked"
		default:
			continue
		}
		closed.Helpers = append(closed.Helpers, h)
		out.Access["key_helpers"]++
	}
}
