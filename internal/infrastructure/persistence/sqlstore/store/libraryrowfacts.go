package store

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// LibraryRowFacts reads what the rows say about each of ids in one
// statement for the whole page (see library.RowFacts): each fact is a
// branch of a UNION ALL, tagged with its kind and sorted within it.
func (a libraryStore) LibraryRowFacts(ctx context.Context, owner kernel.OwnerID, ids []string,
	now time.Time, originals ...library.OriginalKey) (map[string]library.RowFacts, error) {
	out := make(map[string]library.RowFacts, len(ids))
	level := int(permissiondomain.DefaultLevel)
	args := make([]any, 0, len(ids)+2+2*len(originals))
	if len(ids) > 0 {
		args = append(args, string(owner))
		for _, id := range ids {
			args = append(args, id)
		}
		args = append(args, ms(now))
	}
	for _, key := range originals {
		args = append(args, string(key.Owner), key.ID)
	}
	if len(args) == 0 {
		return out, nil
	}
	rows, err := a.s.p.QueryContext(ctx, RowFactsSQL(a.s.dialect, len(ids), len(originals)), args...)
	if err != nil {
		return nil, wrap(err, "read library row facts")
	}
	defer rows.Close()
	for rows.Next() {
		var kind int
		var id string
		var c [4]string
		var order int64
		var tie string
		if err := rows.Scan(&kind, &id, &c[0], &c[1], &c[2], &c[3], &order, &tie); err != nil {
			return nil, wrap(err, "read library row fact")
		}
		if kind == -1 { // Applies even to owned rows with no other facts.
			level = int(order)
			continue
		}
		if kind < 0 || kind >= len(rowFactScans) {
			continue
		}
		f := out[id]
		if err := rowFactScans[kind](c, &f); err != nil {
			return nil, err
		}
		out[id] = f
	}
	for _, id := range ids {
		f := out[id]
		f.Level = level
		out[id] = f
	}
	return out, wrap(rows.Err(), "read library row facts")
}

// arg is the n-th argument by number ("?n" or "$n"), so one statement can
// use the owner and the ids in every branch.
func arg(d sqlstore.Dialect, n int) string {
	if d == sqlstore.Postgres {
		return "$" + strconv.Itoa(n)
	}
	return "?" + strconv.Itoa(n)
}

// RowFactsSQL takes an owner, n ids and now (omitted if n is zero),
// then one owner and id pair per invited row. Only attachments and
// questions may use the combined set of keys.
func RowFactsSQL(d sqlstore.Dialect, n, invited int) string {
	owner, now := arg(d, 1), arg(d, n+2)
	list := make([]string, n)
	for i := range list {
		list[i] = arg(d, i+2)
	}
	in := strings.Join(list, ", ")
	const empty = "CAST('' AS TEXT)"
	var branches []string
	var prefix string
	posts := "p.owner_id = " + owner + " AND t.id IN (" + in + ")"
	questions := "q.owner_id = " + owner + " AND t.id IN (" + in + ")"
	if invited > 0 {
		prefix = pageKeysSQL(d, owner, list, invited)
		const keys = "(t.owner_id, t.id) IN (SELECT * FROM page_keys)"
		posts = keys + " AND p.owner_id = t.owner_id"
		questions = keys + " AND q.owner_id = t.owner_id"
	}
	if n > 0 {
		branches = []string{
			`SELECT -1, '', '', '', '', '', level, '' FROM access_levels WHERE owner_id = ` + owner,
			`SELECT 1, aa.artifact_id, CAST(aa.rule AS TEXT), CAST(COALESCE(m.name, '') AS TEXT), CAST(aa.hidden AS TEXT), ` + empty + `,
CAST(0 AS BIGINT), ` + empty + ` FROM artifact_access aa LEFT JOIN machines m ON m.id = aa.machine_id
WHERE aa.owner_id = ` + owner + ` AND aa.artifact_id IN (` + in + `)`,
			`SELECT 2, g.artifact_id, CAST(COALESCE(s.agent, '') AS TEXT), CAST(COALESCE(m.name, '') AS TEXT), ` + empty + `, ` + empty + `,
CAST(g.created_at AS BIGINT), CAST(g.id AS TEXT) FROM grants g
LEFT JOIN agent_sessions s ON g.scope = '` + permissiondomain.ScopeSession + `' AND s.id = g.subject_id
LEFT JOIN machines m ON g.scope = '` + permissiondomain.ScopeMachine + `' AND m.id = g.subject_id
WHERE g.owner_id = ` + owner + ` AND g.artifact_id IN (` + in + `)`,
			`SELECT 3, sc.artifact_id, CAST(sc.ends_at AS TEXT), CAST(CASE WHEN sc.host_id <> '' AND sc.remote_id = '' THEN '' ELSE sc.sent_by END AS TEXT),
CAST(sc.created_at AS TEXT), ` + empty + `, CAST(sc.created_at AS BIGINT), CAST(sc.id AS TEXT) FROM sent_copies sc
WHERE sc.owner_id = ` + owner + ` AND sc.artifact_id IN (` + in + `) AND ` + sqlstore.OpenPageSQL(now),
			`SELECT 4, ar.artifact_id, CAST(COALESCE(s.agent, '') AS TEXT), ` + empty + `, ` + empty + `, ` + empty + `,
CAST(ar.created_at AS BIGINT), CAST(ar.id AS TEXT) FROM access_requests ar LEFT JOIN agent_sessions s ON s.id = ar.session_id
WHERE ar.owner_id = ` + owner + ` AND ar.artifact_id IN (` + in + `) AND ar.status = '` + permissiondomain.RequestOpen + `'
AND ar.expires_at > ` + now,
			`SELECT 5, artifact_id, CAST(agent AS TEXT), ` + empty + `, ` + empty + `, ` + empty + `,
CAST(created_at AS BIGINT), CAST(id AS TEXT) FROM publish_requests
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `) AND status = '` + sharingdomain.RequestOpen + `'`,
			`SELECT 7, artifact_id, CAST(agent AS TEXT), CAST(archived_at AS TEXT), ` + empty + `, ` + empty + `,
CAST(archived_at AS BIGINT), ` + empty + ` FROM agent_archives
WHERE owner_id = ` + owner + ` AND artifact_id IN (` + in + `)`,
			// Who can open it now, as ListSharePeople tells with closed.
			`SELECT 8, sp.artifact_id, CAST(COUNT(*) AS TEXT), ` + empty + `, ` + empty + `, ` + empty + `,
CAST(0 AS BIGINT), ` + empty + ` FROM share_people sp JOIN accounts m ON m.id = sp.person_id AND m.suspended_at IS NULL
WHERE sp.owner_id = ` + owner + ` AND sp.artifact_id IN (` + in + `) AND sp.state = '` + librarydomain.ShareIn + `'
AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = sp.owner_id AND b.person_id = sp.person_id)
AND NOT EXISTS (SELECT 1 FROM share_blocks b WHERE b.owner_id = sp.person_id AND b.person_id = sp.owner_id)
GROUP BY sp.artifact_id`,
			`SELECT 10, sc.artifact_id, CAST(COUNT(*) AS TEXT), ` + empty + `, ` + empty + `, ` + empty + `,
CAST(0 AS BIGINT), ` + empty + ` FROM sent_copies sc
WHERE sc.owner_id = ` + owner + ` AND sc.artifact_id IN (` + in + `) AND sc.audience <> '` + sharingdomain.AudiencePublic + `'
AND sc.removed_at IS NULL AND sc.taken_down = 0
GROUP BY sc.artifact_id`,
		}
		branches = append(branches, invitedFacts(owner, in, now)...)
	}
	// Start with the page IDs, not the history of each artifact. Seek to
	// the last version once per thread and skip questions when none are open.
	branches = append(branches,
		`SELECT 0, p.thread_id, CAST(a.template AS TEXT), CAST(a.file AS TEXT), CAST(SUBSTR(a.view, 1, `+strconv.Itoa(template.ViewTitleBytes)+`) AS TEXT), `+empty+`,
CAST(a.idx AS BIGINT), `+empty+` FROM threads t
JOIN posts p ON p.thread_id = t.id AND p.seq = (SELECT MAX(p2.seq) FROM posts p2 WHERE p2.thread_id = t.id)
JOIN attachments a ON a.post_id = p.id
WHERE (`+posts+`)`,
		`SELECT 6, q.thread_id, CAST(COALESCE(s.agent, '') AS TEXT), CASE WHEN q.review THEN 'review' ELSE '' END, `+empty+`, `+empty+`,
CAST(q.created_at AS BIGINT), CAST(q.id AS TEXT) FROM threads t JOIN questions q ON q.thread_id = t.id
LEFT JOIN agent_sessions s ON s.id = q.session_id
WHERE (`+questions+`) AND t.open_questions > 0 AND q.status = '`+librarydomain.QuestionOpen+`'`,
	)
	query := strings.Join(branches, "\nUNION ALL\n")
	if prefix != "" {
		// Keep SELECT outermost so the pool recognizes a read.
		query = "SELECT * FROM (" + prefix + query + ") facts"
	}
	return query + "\nORDER BY 1, 2, 7, 8"
}

// pageKeysSQL keeps the owner paired with each artifact on a mixed page.
func pageKeysSQL(d sqlstore.Dialect, owner string, list []string, invited int) string {
	n := len(list)
	offset := 0
	pairs := make([]string, 0, n+invited)
	if n > 0 {
		offset = n + 2
		for _, id := range list {
			pairs = append(pairs, "("+owner+", "+id+")")
		}
	}
	for i := range invited {
		pairs = append(pairs, "("+arg(d, offset+2*i+1)+", "+arg(d, offset+2*i+2)+")")
	}
	return "WITH page_keys(owner_id, thread_id) AS (VALUES " + strings.Join(pairs, ", ") + ") "
}

// invitedFacts count who is invited as the owner's list has them: a decline too,
// which the owner is never told of, and an address by its link alone.
func invitedFacts(owner, in, now string) []string {
	const rest = `CAST(COUNT(*) AS TEXT), CAST('' AS TEXT), CAST('' AS TEXT), CAST('' AS TEXT), CAST(0 AS BIGINT), CAST('' AS TEXT)`
	return []string{
		`SELECT 9, sp.artifact_id, ` + rest + ` FROM share_people sp
WHERE sp.owner_id = ` + owner + ` AND sp.artifact_id IN (` + in + `)
AND sp.state IN ('` + librarydomain.ShareInvited + `', '` + librarydomain.ShareDeclined + `') AND (sp.ends_at = 0 OR sp.ends_at > ` + now + `)
AND NOT (sp.came_by = '` + sharing.CameByEmail + `' AND sp.link_id <> '')
GROUP BY sp.artifact_id`,
		`SELECT 9, l.artifact_id, ` + rest + ` FROM share_links l
WHERE l.owner_id = ` + owner + ` AND l.artifact_id IN (` + in + `) AND l.sent_to_sealed <> '' AND l.deleted_at = 0
AND l.used_at = 0 AND (l.ends_at = 0 OR l.ends_at > ` + now + `)
GROUP BY l.artifact_id`,
	}
}

// rowFactScans apply one row of each fact kind (RowFactsSQL) to the facts.
var rowFactScans = []func(c [4]string, f *library.RowFacts) error{
	func(c [4]string, f *library.RowFacts) error { // the latest post's attachments, in order
		if f.Template == "" {
			f.Template, f.TemplateTitle = c[0], template.ViewTitle([]byte(c[2]))
		}
		ref, err := fromJSON[*media.FileRef](c[1])
		if err != nil {
			return kernel.Internal(err, "decode attachment file")
		}
		if ref != nil {
			f.Files = append(f.Files, *ref)
		}
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the artifact's access rule
		f.Rule, f.RuleMachine, f.Hidden = c[0], c[1], c[2] != "0" && c[2] != "false"
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // grants, oldest first
		f.Grants = append(f.Grants, library.Grantee{Agent: c[0], Machine: c[1]})
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // open public pages, oldest first
		ends, err := strconv.ParseInt(c[0], 10, 64)
		if err != nil {
			return kernel.Internal(err, "read page end")
		}
		// One page without an end keeps it public for good, else the last to end.
		if until := tm(ends); ends == 0 {
			f.PublicUntil = time.Time{}
		} else if !f.Public || !f.PublicUntil.IsZero() && until.After(f.PublicUntil) {
			f.PublicUntil = until
		}
		f.Public = true
		if c[1] != "" {
			at, err := strconv.ParseInt(c[2], 10, 64)
			if err != nil {
				return kernel.Internal(err, "read copy time")
			}
			f.PublishedBy, f.PublishedAt = c[1], tm(at)
		}
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the first open read request
		if f.WantsRead == "" {
			f.WantsRead = c[0]
		}
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the first open publish request
		if f.WantsPublish == "" {
			f.WantsPublish = c[0]
		}
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // open questions, oldest first; a review goes before them
		review := c[1] != ""
		if f.AskedBy == "" || review && !f.WantsOK {
			f.AskedBy = c[0]
		}
		f.WantsOK = f.WantsOK || review
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the agent that archived it
		at, err := strconv.ParseInt(c[1], 10, 64)
		if err != nil {
			return kernel.Internal(err, "read archive time")
		}
		f.ArchivedBy, f.ArchivedAt = c[0], tm(at)
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the people it is opened to
		n, err := strconv.Atoi(c[0])
		if err != nil {
			return kernel.Internal(err, "read how many people can open it")
		}
		f.SharedWith = n
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // who is invited, by name and by address
		n, err := strconv.Atoi(c[0])
		if err != nil {
			return kernel.Internal(err, "read how many people are invited")
		}
		f.Invited += n
		return nil
	},
	func(c [4]string, f *library.RowFacts) error { // the copies sent to people
		n, err := strconv.Atoi(c[0])
		if err != nil {
			return kernel.Internal(err, "read how many copies were sent")
		}
		f.Sent = n
		return nil
	},
}
