package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OpenShare identifies one person (including a pending invitation) or one
// link on an original. Only the mark of a link leaves the store.
type OpenShare struct {
	Owner    string `json:"owner"`
	Artifact string `json:"artifact"`
	Person   string `json:"person,omitempty"`
	Link     string `json:"link,omitempty"`
	UsedBy   string `json:"used_by,omitempty"`
	Mark     string `json:"mark,omitempty"`
	State    string `json:"state,omitempty"`
	OwnerSet bool   `json:"owner_set,omitempty"`
	Absent   bool   `json:"-"`
	Role     string `json:"role"`
	Ends     int64  `json:"ends,omitempty"`
	Created  int64  `json:"-"`
	Remove   bool   `json:"-"`
}

// Before 0070 there are no originals to check. Like copies, include shares
// of suspended accounts: they become usable again when the account does.
func openShares(ctx context.Context, q Querier, d Dialect, down map[string][]string, out *OpenThings) error {
	cols, err := Columns(ctx, q, d, "share_people")
	if err != nil || len(cols) == 0 {
		return err
	}
	out.Shares = []OpenShare{}
	err = eachRow(ctx, q, `SELECT p.owner_id, p.artifact_id, p.person_id, p.state, p.role, p.ends_at, p.created_at, p.owner_set <> 0
		FROM share_people p JOIN threads t ON t.id = p.artifact_id AND t.owner_id = p.owner_id
		WHERE p.state = 'removed' OR (NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = p.artifact_id)
		AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.owner_id AND b.person_id = p.person_id)
		AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = p.person_id AND b.person_id = p.owner_id))
		ORDER BY p.artifact_id, p.person_id`, nil, func(rows *sql.Rows) error {
		var s OpenShare
		if err := rows.Scan(&s.Owner, &s.Artifact, &s.Person, &s.State, &s.Role, &s.Ends, &s.Created, &s.OwnerSet); err != nil {
			return err
		}
		// An invitation's end no longer applies after acceptance.
		if s.State != "invited" && s.State != "declined" {
			s.Ends = 0
		}
		out.Shares = append(out.Shares, s)
		return nil
	})
	if err != nil {
		return kernel.Internal(err, "read who can open shared artifacts")
	}
	// Someone who used a one-person link can still return through it after leaving.
	// Once their account is deleted, used_at stays but nobody may use it.
	err = eachRow(ctx, q, `SELECT l.owner_id, l.artifact_id, l.id, l.token_hash, l.used_by, l.role, l.ends_at, l.created_at
		FROM share_links l JOIN threads t ON t.id = l.artifact_id AND t.owner_id = l.owner_id
		WHERE l.deleted_at = 0 AND l.off_at = 0 AND (l.used_at = 0 OR l.used_by <> '')
		AND NOT EXISTS (SELECT 1 FROM artifact_takedowns d WHERE d.artifact_id = l.artifact_id)
		ORDER BY l.id`, nil, func(rows *sql.Rows) error {
		var s OpenShare
		var hash string
		if err := rows.Scan(&s.Owner, &s.Artifact, &s.Link, &hash, &s.UsedBy, &s.Role, &s.Ends, &s.Created); err != nil {
			return err
		}
		if len(down["/l/"+s.Link]) == 0 {
			mark := sha256.Sum256([]byte(hash))
			s.Mark = hex.EncodeToString(mark[:])
			out.Shares = append(out.Shares, s)
		}
		return nil
	})
	if err != nil {
		return kernel.Internal(err, "read share links")
	}
	return nil
}

// A restriction may have no matching row in the backup. Only
// consider adding it if the account and the original both survived.
func missingPeople(ctx context.Context, q Querier, d Dialect, limits []OpenShare, out *OpenThings) error {
	for batch := range slices.Chunk(limits, 250) {
		args := make([]any, 0, 3*len(batch))
		for _, s := range batch {
			args = append(args, s.Owner, s.Artifact, s.Person)
		}
		values := strings.Repeat("(?,?,?),", len(batch))
		query := `WITH limits(o,a,p) AS (VALUES ` + strings.TrimSuffix(values, ",") + `)
			SELECT o,a,p FROM limits JOIN accounts m ON m.id = p JOIN threads t ON t.id = a AND t.owner_id = o
			WHERE NOT EXISTS (SELECT 1 FROM share_people WHERE artifact_id = a AND person_id = p)
			ORDER BY a,p`
		err := eachRow(ctx, q, bind(d, query), args, func(rows *sql.Rows) error {
			s := OpenShare{Absent: true}
			if err := rows.Scan(&s.Owner, &s.Artifact, &s.Person); err != nil {
				return err
			}
			out.Shares = append(out.Shares, s)
			return nil
		})
		if err != nil {
			return kernel.Internal(err, "check who has a restriction but no share")
		}
	}
	return nil
}

func closeShare(s OpenShare, now int64, d Dialect, run func(string, ...any) error) error {
	switch {
	case s.Link != "" && s.Remove:
		return run(bind(d, "UPDATE share_links SET deleted_at = ? WHERE id = ?"), now, s.Link)
	case s.Link != "":
		return run(bind(d, "UPDATE share_links SET role = ?, ends_at = ? WHERE id = ?"), s.Role, s.Ends, s.Link)
	case s.Absent:
		if s.State == "declined" {
			s.Ends = now // No pending request and no answer to undo.
		}
		return run(bind(d, `INSERT INTO share_people (owner_id, artifact_id, person_id, role, state, came_by, created_at, ends_at, owner_set)
			VALUES (?, ?, ?, 'view', ?, 'link', ?, ?, CASE WHEN ? THEN 1 ELSE 0 END)`), s.Owner, s.Artifact, s.Person, s.State, now, s.Ends, s.OwnerSet)
	default:
		return run(bind(d, `UPDATE share_people SET state = ?, role = ?, ends_at = ?, owner_set = CASE WHEN ? THEN 1 ELSE 0 END,
			accepted_at = CASE WHEN ? THEN 0 ELSE accepted_at END WHERE artifact_id = ? AND person_id = ?`),
			s.State, s.Role, s.Ends, s.OwnerSet, s.Remove, s.Artifact, s.Person)
	}
}
