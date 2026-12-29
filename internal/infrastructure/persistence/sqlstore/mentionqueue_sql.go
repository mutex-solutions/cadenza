package sqlstore

import (
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	// mentionBatch is how many words one pass takes.
	mentionBatch = 64
	// mentionWaiters is the most writers of a kind a query leaves out, far below what
	// either engine binds. One left in only takes a turn for nothing.
	mentionWaiters = 10_000
)

// PendingMentionsSQL is the next words to look up: the oldest of each owner,
// then the second of each, going on after the owner served last.
func PendingMentionsSQL(d Dialect, turn sharing.MentionTurn) (string, []any) {
	b := &sqlBuilder{d: d}
	queue := `SELECT seq, owner_id, ROW_NUMBER() OVER (PARTITION BY owner_id ORDER BY seq) AS turn FROM mention_asks WHERE pending`
	leaveOut := func(kind, column string, who []kernel.OwnerID) {
		who = who[:min(len(who), mentionWaiters)]
		if len(who) == 0 {
			return
		}
		ids := make([]string, len(who))
		for i, w := range who {
			ids[i] = b.arg(string(w))
		}
		queue += " AND NOT (by_kind = '" + kind + "' AND " + column + " IN (" + strings.Join(ids, ", ") + "))"
	}
	leaveOut(librarydomain.ActorPerson, "by_id", turn.Waiting)
	leaveOut(librarydomain.ActorAgent, "owner_id", turn.WaitingAgents)
	return b.finish(`SELECT m.seq, m.owner_id, m.artifact_id, m.first_place, m.by_kind, m.by_id, m.handle_text, m.excerpt, m.name_seq, m.level_at_save, m.created_at
FROM (` + queue + `) q JOIN mention_asks m ON m.seq = q.seq
ORDER BY q.turn, CASE WHEN q.owner_id > ` + b.arg(string(turn.After)) + ` THEN 0 ELSE 1 END, q.owner_id LIMIT ` + strconv.Itoa(mentionBatch)), b.args
}
