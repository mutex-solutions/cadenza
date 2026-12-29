package sqlstore

import (
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The queries for what a person was sent. A person can hold several copies
// of one original, sent to their handle and to their email. Each keeps its
// own state; these queries show one row for them, and choose it before they
// count or limit.

// received joins what a person was sent (r) to the heads of the copies (h).
// The queries read a copy's content only for the rows they return whole.
const received = "copy_recipients r JOIN copy_heads h ON h.copy_id = r.copy_id"

// shown is the condition, over received, that keeps one copy of each original
// person sees, from one sender or from anyone (""): the one no other goes
// before. An accepted copy goes before a request, and of accepted copies the
// newest version. Then the first received wins, and then the lowest id: a
// request keeps its id whatever is sent or updated after it. A copy whose
// original isn't known stands for itself.
func (b *sqlBuilder) shown(person, from string) string {
	sql := "r.person_id = " + b.arg(person) + " AND " + seen("h", "r") + " AND " + senderActive("h")
	if from != "" {
		sql += " AND h.owner_id = " + b.arg(from)
	}
	// The other copies have the same sender, so whether that one is suspended
	// is known already.
	return sql + ` AND NOT EXISTS (
  SELECT 1 FROM copy_heads o JOIN copy_recipients q ON q.copy_id = o.copy_id AND q.person_id = r.person_id
  WHERE h.artifact_id <> '' AND o.artifact_id = h.artifact_id AND ` + b.anotherHead("o", "h") + ` AND o.owner_id = h.owner_id AND o.key_id = h.key_id AND o.source = h.source
    AND ` + seen("o", "q") + ` AND ` + b.place("o", "q") + ` < ` + b.place("h", "r") + `) AND ` + b.personActive(person)
}

// senderActive is whether the sender of a copy isn't suspended.
func senderActive(head string) string {
	return "NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = " + head + ".owner_id AND a.suspended_at IS NOT NULL)"
}

// personActive is whether the person who reads isn't suspended.
func (b *sqlBuilder) personActive(person string) string {
	return "NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = " + b.arg(person) + " AND a.suspended_at IS NOT NULL)"
}

// anotherHead is whether two rows of copy_heads are not the same one. Most
// copies are the only one of their original: SQLite sees that in the index,
// which holds the rowid, without reading the row.
func (b *sqlBuilder) anotherHead(one, other string) string {
	if b.d == SQLite {
		return one + ".rowid <> " + other + ".rowid"
	}
	return one + ".copy_id <> " + other + ".copy_id"
}

// seen is whether the person sees a copy whose sender isn't suspended. One an
// admin took down is not seen until that ends.
func seen(head, recipient string) string {
	return head + ".removed_at IS NULL AND " + recipient + ".state IN ('" + sharingdomain.ShareRequest + "', '" + sharingdomain.ShareAccepted + `')
    AND ` + head + `.slug NOT IN (` + slugsDownSQL("/s/") + `)`
}

// place orders the copies of one original, the one to show first.
func (b *sqlBuilder) place(head, recipient string) string {
	accepted := recipient + ".state = '" + sharingdomain.ShareAccepted + "'"
	return "(CASE WHEN " + accepted + " THEN 0 ELSE 1 END, CASE WHEN " + accepted + " THEN -" + head + ".version ELSE 0 END, " +
		recipient + ".created_at, " + b.byteOrder(head+".copy_id") + ")"
}

// SharedRevisionSQL changes in the transaction that changes a copy list.
// Read it in the same statement as the rows that may be reused.
const SharedRevisionSQL = "SELECT COALESCE(MAX(revision), 0) FROM shared_revision"

// SharedInboxSQL is one page of the requests and accepted copies person
// sees, last received first.
func SharedInboxSQL(d Dialect, person, from string, after *sharing.SharedCursor, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	sql := `SELECT h.copy_id, h.owner_id, h.slug, c.audience, h.title, h.kind, h.posts, h.updated_at, c.ends_at, c.off_at,
  r.state, r.created_at, (` + SharedRevisionSQL + `)
FROM ` + received + ` JOIN copies c ON c.id = r.copy_id
WHERE ` + b.shown(person, from)
	return b.finish(sql + b.lastReceived(after, limit)), b.args
}

// SharedPagesSQL is SharedInboxSQL for the public pages person was told about.
func SharedPagesSQL(d Dialect, person, from string, after *sharing.SharedCursor, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	sql := `SELECT h.copy_id, h.owner_id, h.slug, c.audience, h.title, h.kind, h.posts, h.updated_at, c.ends_at, c.off_at,
  r.state, r.created_at, 0
FROM shared_pages r JOIN copy_heads h ON h.copy_id = r.copy_id JOIN copies c ON c.id = r.copy_id
WHERE r.person_id = ` + b.arg(person) + " AND " + b.personActive(person) + " AND r.state IN ('" + sharingdomain.ShareRequest + "', '" + sharingdomain.ShareAccepted + "') AND c.removed_at IS NULL"
	if from != "" {
		sql += " AND r.from_id = " + b.arg(from)
	}
	return b.finish(sql + b.lastReceived(after, limit)), b.args
}

// lastReceived is the end of a query for one page of what a person was sent
// (r) with the copies (c), last received first.
func (b *sqlBuilder) lastReceived(after *sharing.SharedCursor, limit int) string {
	sql := ""
	if after != nil {
		at := kernel.Millis(after.ReceivedAt)
		sql = " AND (r.created_at < " + b.arg(at) + " OR (r.created_at = " + b.arg(at) +
			" AND " + b.byteOrder("c.id") + " < " + b.byteOrderArg(after.ID) + "))"
	}
	return sql + `
ORDER BY r.created_at DESC, ` + b.byteOrder("c.id") + ` DESC
LIMIT ` + b.arg(limit)
}

// SharedCountSQL counts the accepted copies person sees, for the library's
// Shared with you counts.
func SharedCountSQL(d Dialect, person string) (string, []any) {
	b := &sqlBuilder{d: d}
	return b.finish("SELECT COUNT(*) FROM " + received + " WHERE " + b.shown(person, "") + " AND r.state = '" + sharingdomain.ShareAccepted + "'"), b.args
}

// SharedPageSQL reads the accepted copies person sees after the cursor as
// library rows with who sent them, by the handle and name person knows, newest first.
// Limit 0 reads them all, for a search, which counts them itself. A first page has beside each row how many there are in
// all, else 0; it counts before it reads the rows, so that it keeps only
// their ids while it does.
func SharedPageSQL(d Dialect, person string, after *library.Cursor, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	cols := "SELECT h.copy_id, h.slug, h.title, h.kind, h.posts, h.created_at, h.updated_at, h.owner_id, " +
		knownHandle(b.arg(person), "h.owner_id", "pr") + ", " + knownName(b.arg(person), "h.owner_id", "pr") + ", "
	const sender = " LEFT JOIN share_profiles pr ON pr.owner_id = h.owner_id"
	order := "\nORDER BY h.updated_at DESC, " + b.byteOrder("h.copy_id") + " DESC"
	where := " WHERE " + b.shown(person, "") + " AND r.state = '" + sharingdomain.ShareAccepted + "'"
	if after != nil {
		where += " AND (h.updated_at < " + b.arg(after.UpdatedAt) + " OR (h.updated_at = " + b.arg(after.UpdatedAt) +
			" AND " + b.byteOrder("h.copy_id") + " < " + b.byteOrderArg(after.ID) + "))"
	}
	sql := cols + "0\nFROM " + received + sender + where + order
	switch {
	case limit > 0 && after == nil:
		sql = cols + "p.total FROM (SELECT h.copy_id AS id, COUNT(*) OVER () AS total\nFROM " + received + where + order + " LIMIT " + b.arg(limit) +
			") p JOIN copy_heads h ON h.copy_id = p.id" + sender + order
	case limit > 0:
		sql += " LIMIT " + b.arg(limit)
	}
	return b.finish(sql), b.args
}

// SharedPicturesSQL reads only the pictures of accepted drawings on the
// final page. Searching and counting copies need only their heads.
func SharedPicturesSQL(d Dialect, person string, ids []string) (string, []any) {
	b := &sqlBuilder{d: d}
	picture := "json_extract(c.content, '$.post.attachments[0].file')"
	if d == Postgres {
		picture = "copy_json(c.content) #>> '{post,attachments,0,file}'"
	}
	query := "SELECT h.copy_id, " + picture + " FROM " + received + " JOIN copies c ON c.id = h.copy_id WHERE r.person_id = " + b.arg(person) +
		" AND r.state = '" + sharingdomain.ShareAccepted + "' AND h.kind = 'drawing' AND h.copy_id IN (" + b.list(ids) + ") AND " + seen("h", "r") + " AND " + senderActive("h")
	return b.finish(query), b.args
}
