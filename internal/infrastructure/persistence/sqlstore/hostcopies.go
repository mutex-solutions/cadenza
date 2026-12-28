package sqlstore

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What was made, changed and removed on other servers since a moment. A
// restore brings this server back to its backup, but not the share hosts that
// hold copies for it: the two disagree on exactly these.

// How a copy on another server differs from what a backup of that moment knows.
const (
	HostCopyMade    = "made"
	HostCopyChanged = "changed"
	HostCopyRemoved = "removed"
)

// HostCopy is one copy or public page on another server.
type HostCopy struct {
	Host       string `json:"host"` // its address; empty for one its owner disconnected
	Name       string `json:"host_name,omitempty"`
	Change     string `json:"change"`
	At         string `json:"at"`
	Owner      string `json:"owner"` // the account's id
	Email      string `json:"owner_email,omitempty"`
	ArtifactID string `json:"artifact_id"`
	Audience   string `json:"audience"`
	To         string `json:"to,omitempty"`
	Link       string `json:"link,omitempty"`
	RemoteID   string `json:"id_there,omitempty"` // empty while the host never answered
	Off        bool   `json:"switched_off,omitempty"`
	EndsAt     string `json:"ends_at,omitempty"`
}

// ReadHostCopies lists the copies on other servers that were made, changed or
// removed after since, by server and time. One made and removed after it is
// left out: neither side has it. here is this server's own address, whose
// copies are in this database.
func ReadHostCopies(ctx context.Context, db *sql.DB, d Dialect, engine, here string, since time.Time) ([]HostCopy, error) {
	out := []HostCopy{}
	b := &sqlBuilder{d: d}
	at := kernel.Millis(since)
	here = strings.TrimRight(here, "/")
	query := b.finish(`SELECT COALESCE(h.url, ''), COALESCE(h.name, ''), s.owner_id, COALESCE(a.email, ''), s.artifact_id, s.audience, s.to_person, s.link, s.remote_id,
  s.off_at, s.ends_at, s.created_at, s.updated_at, COALESCE(s.removed_at, 0)
FROM sent_copies s LEFT JOIN share_hosts h ON h.id = s.host_id LEFT JOIN accounts a ON a.id = s.owner_id
WHERE s.host_id <> '' AND (h.id IS NULL OR rtrim(h.url, '/') <> ` + b.arg(here) + `) AND (s.created_at > ` + b.arg(at) + ` OR s.updated_at > ` + b.arg(at) + `)
  AND (s.removed_at IS NULL OR s.removed_at > ` + b.arg(at) + ` AND s.created_at <= ` + b.arg(at) + `)
ORDER BY 1, s.updated_at, s.id`)
	err := Snapshot(ctx, db, d, engine, func(q Querier) error {
		return eachRow(ctx, q, query, b.args, func(rows *sql.Rows) error {
			var c HostCopy
			var off, ends, made, changed, removed int64
			if err := rows.Scan(&c.Host, &c.Name, &c.Owner, &c.Email, &c.ArtifactID, &c.Audience, &c.To, &c.Link, &c.RemoteID, &off, &ends, &made, &changed, &removed); err != nil {
				return err
			}
			c.Name = sharingdomain.ShownHostName(c.Name, c.Host)
			when := changed
			switch {
			case removed > 0:
				c.Change, when = HostCopyRemoved, removed
			case made > at:
				c.Change, when = HostCopyMade, made
			default:
				c.Change = HostCopyChanged
			}
			c.At, c.Off = clock(when), off > 0
			if ends > 0 {
				c.EndsAt = clock(ends)
			}
			out = append(out, c)
			return nil
		})
	})
	return out, err
}

func clock(ms int64) string { return kernel.FromMillis(ms).UTC().Format(time.RFC3339) }
