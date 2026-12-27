// The index of search inside the content (search_parts): what writes it,
// what builds an artifact's rows again, and the queries that read it. The
// rows of deleted content are removed by triggers (schema 0063).

package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Execer runs statements: a transaction, or the pools.
type Execer interface {
	Querier
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// PartsVector is the Postgres search document of an index row. It must stay
// exactly the expression of the search_parts_words index
// (schema/postgres/0066_search_letters.sql).
const PartsVector = `search_parts_vector(p.words)`

func bind(d Dialect, query string) string { return (&sqlBuilder{d: d}).finish(query) }

// AddSearchParts stores a place's rows for an artifact. The place is stored
// already: an artifact not read yet is read whole.
func AddSearchParts(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, threadID string, parts []SearchPart) error {
	if len(parts) == 0 {
		return nil
	}
	if read, err := isIndexed(ctx, x, d, owner, threadID); err != nil {
		return err
	} else if !read {
		return IndexThread(ctx, x, d, owner, threadID)
	}
	if err := addParts(ctx, x, d, owner, threadID, parts); err != nil {
		return err
	}
	return refreshDoc(ctx, x, d, threadID)
}

// DocsOnce runs a transaction's statements and gathers what search_read has to
// say at its end, in one statement: the new artifacts, which have nothing left
// to read, and those whose row of the SQLite word index is out of date
// (searchwaiting.go). Call Mark before the commit.
type DocsOnce struct {
	Execer
	d            Dialect
	fresh, stale map[string]bool // by the artifact's id
	// A post and its questions add parts separately, under the same lock.
	indexedOwner  kernel.OwnerID
	indexedThread string
}

// NewDocsOnce is for one transaction, tx.
func NewDocsOnce(tx Execer, d Dialect) *DocsOnce {
	return &DocsOnce{Execer: tx, d: d, fresh: map[string]bool{}, stale: map[string]bool{}}
}

// Mark stores the marks.
func (o *DocsOnce) Mark(ctx context.Context) error {
	marks := make([]string, 0, len(o.fresh)+len(o.stale))
	for id := range o.fresh {
		marks = append(marks, id)
	}
	for id := range o.stale {
		marks = append(marks, waitingMark+id)
	}
	return mark(ctx, o.Execer, o.d, marks...)
}

// mark adds rows to search_read.
func mark(ctx context.Context, x Execer, d Dialect, marks ...string) error {
	for part := range slices.Chunk(marks, 500) { // a statement takes only so many arguments
		b := &sqlBuilder{d: d}
		rows := make([]string, len(part))
		for i, m := range part {
			rows[i] = "(" + b.arg(m) + ")"
		}
		q := b.finish(`INSERT INTO search_read (thread_id) VALUES ` + strings.Join(rows, ", ") + ` ON CONFLICT DO NOTHING`)
		if _, err := x.ExecContext(ctx, q, b.args...); err != nil {
			return err
		}
	}
	return nil
}

// NewThread says that the artifact was just created: it has no text yet, so
// there is nothing to read, and what is added is indexed as it comes.
func NewThread(ctx context.Context, x Execer, d Dialect, threadID string) error {
	if once, ok := x.(*DocsOnce); ok {
		once.fresh[threadID] = true
		return nil
	}
	return mark(ctx, x, d, threadID)
}

// FreshThread reports whether this transaction inserted the thread.
func FreshThread(x Execer, id string) bool {
	once, ok := x.(*DocsOnce)
	return ok && once.fresh[id]
}

// refreshDoc sees to it that the artifact's row of the SQLite word index is
// written again. PostgreSQL indexes the places themselves.
func refreshDoc(ctx context.Context, x Execer, d Dialect, threadID string) error {
	if d != SQLite {
		return nil
	}
	if once, ok := x.(*DocsOnce); ok {
		once.stale[threadID] = true
		return nil
	}
	return mark(ctx, x, d, waitingMark+threadID)
}

func addParts(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, threadID string, parts []SearchPart) error {
	for some := range slices.Chunk(parts, 50) {
		b := &sqlBuilder{d: d}
		rows := make([]string, len(some))
		for i, p := range some {
			rows[i] = "(" + b.list([]string{string(owner), threadID, p.Kind, p.Ref, p.PageID, p.PageTitle}) + ", " + b.arg(p.Pos) + ", " + b.arg(p.Words) + ")"
		}
		q := b.finish(`INSERT INTO search_parts (owner_id, thread_id, kind, ref, page_id, page_title, pos, words) VALUES ` + strings.Join(rows, ", "))
		if _, err := x.ExecContext(ctx, q, b.args...); err != nil {
			return err
		}
	}
	return nil
}

// IndexPost stores a new version's places. A version that is not only a
// question replaces the text of the one before it.
func IndexPost(ctx context.Context, x Execer, d Dialect, p *library.Post) error {
	if read, err := isIndexed(ctx, x, d, p.Owner, p.ThreadID); err != nil {
		return err
	} else if !read {
		return IndexThread(ctx, x, d, p.Owner, p.ThreadID)
	}
	if !p.Question && p.Seq > 1 {
		if _, err := x.ExecContext(ctx, bind(d, `DELETE FROM search_parts WHERE owner_id = ? AND thread_id = ? AND kind = ?`),
			string(p.Owner), p.ThreadID, librarydomain.FoundText); err != nil {
			return err
		}
	}
	if err := addParts(ctx, x, d, p.Owner, p.ThreadID, PostParts(p)); err != nil {
		return err
	}
	return refreshDoc(ctx, x, d, p.ThreadID)
}

// IndexAgentReply stores the agent's reply to a reply, in place of an
// earlier one. A reply that is gone gets nothing.
func IndexAgentReply(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, replyID, text string) error {
	rows, err := x.QueryContext(ctx, bind(d, `SELECT r.thread_id, EXISTS (SELECT 1 FROM search_parts p WHERE p.ref = r.id AND p.kind = ?),
  EXISTS (SELECT 1 FROM search_read s WHERE s.thread_id = r.thread_id)
FROM replies r WHERE r.owner_id = ? AND r.id = ?`), librarydomain.FoundReply, string(owner), replyID)
	if err != nil {
		return err
	}
	var threadID string
	var earlier, read bool
	for rows.Next() {
		if err := rows.Scan(&threadID, &earlier, &read); err != nil {
			rows.Close()
			return err
		}
	}
	if err := closeRows(rows); err != nil || threadID == "" {
		return err
	}
	if d == Postgres { // both may have changed until the artifact is locked
		earlier = true
		if read, err = isIndexed(ctx, x, d, owner, threadID); err != nil {
			return err
		}
	}
	if !read {
		return IndexThread(ctx, x, d, owner, threadID)
	}
	if earlier {
		if _, err := x.ExecContext(ctx, bind(d, `DELETE FROM search_parts WHERE ref = ? AND owner_id = ? AND kind = ?`),
			replyID, string(owner), librarydomain.FoundReply); err != nil {
			return err
		}
	}
	if err := addParts(ctx, x, d, owner, threadID, AgentReplyParts(replyID, text)); err != nil {
		return err
	}
	return refreshDoc(ctx, x, d, threadID)
}

// isIndexed tells whether the artifact's words are in the index. It holds the
// artifact's row until the transaction ends, so SearchFill can't read the
// artifact between this answer and the caller's own change.
func isIndexed(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, threadID string) (bool, error) {
	// SearchFill cannot see a row this transaction just inserted.
	once, _ := x.(*DocsOnce)
	if once != nil && (once.fresh[threadID] || (threadID != "" && once.indexedThread == threadID && once.indexedOwner == owner)) {
		return true, nil
	}
	locked := true
	if d == Postgres { // SQLite has one writer
		var err error
		locked, err = lockThread(ctx, x, d, owner, threadID)
		if err != nil {
			return false, err
		}
	}
	read, err := marked(ctx, x, d, threadID)
	if once != nil && locked && read && err == nil {
		once.indexedOwner, once.indexedThread = owner, threadID
	}
	return read, err
}

func marked(ctx context.Context, x Execer, d Dialect, threadID string) (bool, error) {
	return hasRow(ctx, x, bind(d, `SELECT 1 FROM search_read WHERE thread_id = ?`), threadID)
}

// lockThread locks the artifact's row; false when it is gone. SQLite has one
// writer, so there it only looks.
func lockThread(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, threadID string) (bool, error) {
	q := `SELECT 1 FROM threads WHERE owner_id = ? AND id = ?`
	if d == Postgres {
		q += ` FOR UPDATE`
	}
	return hasRow(ctx, x, bind(d, q), string(owner), threadID)
}

// hasRow tells whether the query has a row.
func hasRow(ctx context.Context, x Querier, query string, args ...any) (bool, error) {
	rows, err := x.QueryContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	some := rows.Next()
	return some, closeRows(rows)
}

// IndexThread builds an artifact's rows again from what is stored, and marks
// it as read: its newest version that is not only a question, its question
// posts, its questions and its replies. It gives what the writes above gave
// one by one.
func IndexThread(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, threadID string) error {
	text, err := readThreadText(ctx, x, d, owner, threadID)
	if err != nil {
		return err
	}
	if err := replaceParts(ctx, x, d, owner, threadID, text.parts()); err != nil {
		return err
	}
	return refreshDoc(ctx, x, d, threadID)
}

// replaceParts stores parts as all the rows of an artifact, and marks it as
// read. Its row of the SQLite word index is the caller's to see to.
func replaceParts(ctx context.Context, x Execer, d Dialect, owner kernel.OwnerID, threadID string, parts []SearchPart) error {
	if _, err := x.ExecContext(ctx, bind(d, `DELETE FROM search_parts WHERE owner_id = ? AND thread_id = ?`), string(owner), threadID); err != nil {
		return err
	}
	if err := addParts(ctx, x, d, owner, threadID, parts); err != nil {
		return err
	}
	return mark(ctx, x, d, threadID)
}

// threadText is what an artifact's rows are made of.
type threadText struct {
	posts     []library.Post
	questions []library.Question
	replies   []library.Reply
}

func (t threadText) parts() []SearchPart {
	var out []SearchPart
	for i := range t.posts {
		out = append(out, PostParts(&t.posts[i])...)
	}
	for i := range t.questions {
		out = append(out, QuestionParts(&t.questions[i])...)
	}
	for i := range t.replies {
		r := &t.replies[i]
		out = append(out, ReplyParts(r)...)
		out = append(out, AgentReplyParts(r.ID, r.AgentReply)...)
	}
	return out
}

func readThreadText(ctx context.Context, x Querier, d Dialect, owner kernel.OwnerID, threadID string) (threadText, error) {
	posts, err := indexedPosts(ctx, x, d, owner, threadID)
	if err != nil {
		return threadText{}, err
	}
	t := threadText{posts: posts}
	return t, t.readTalk(ctx, x, d, owner, threadID)
}

// indexedPosts are the posts whose text is indexed, with their attachments:
// every question post, and the newest of the others.
func indexedPosts(ctx context.Context, x Querier, d Dialect, owner kernel.OwnerID, threadID string) ([]library.Post, error) {
	rows, err := x.QueryContext(ctx, bind(d, `SELECT p.id, p.summary, p.question FROM posts p
WHERE p.owner_id = ? AND p.thread_id = ?
  AND (p.question OR p.seq = (SELECT MAX(n.seq) FROM posts n WHERE n.owner_id = p.owner_id AND n.thread_id = p.thread_id AND NOT n.question))
ORDER BY p.seq`), string(owner), threadID)
	if err != nil {
		return nil, err
	}
	var posts []library.Post
	for rows.Next() {
		p := library.Post{Owner: owner, ThreadID: threadID}
		if err := rows.Scan(&p.ID, &p.Summary, &p.Question); err != nil {
			rows.Close()
			return nil, err
		}
		posts = append(posts, p)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	for i := range posts {
		rows, err := x.QueryContext(ctx, bind(d, `SELECT template, data, view FROM attachments WHERE post_id = ? ORDER BY idx`), posts[i].ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a library.Attachment
			var data, view string
			if err := rows.Scan(&a.Template, &data, &view); err != nil {
				rows.Close()
				return nil, err
			}
			a.Data, a.View = json.RawMessage(data), json.RawMessage(view)
			posts[i].Attachments = append(posts[i].Attachments, a)
		}
		if err := closeRows(rows); err != nil {
			return nil, err
		}
	}
	return posts, nil
}

// readTalk reads an artifact's questions and replies.
func (t *threadText) readTalk(ctx context.Context, x Querier, d Dialect, owner kernel.OwnerID, threadID string) error {
	rows, err := x.QueryContext(ctx, bind(d, `SELECT id, text, choices, details FROM questions WHERE owner_id = ? AND thread_id = ? ORDER BY created_at, id`),
		string(owner), threadID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var q library.Question
		var choices, details string
		if err := rows.Scan(&q.ID, &q.Text, &choices, &details); err != nil {
			rows.Close()
			return err
		}
		// What is empty or can't be read has no words.
		_ = json.Unmarshal([]byte(choices), &q.Choices)
		_ = json.Unmarshal([]byte(details), &q.Detail)
		t.questions = append(t.questions, q)
	}
	if err := closeRows(rows); err != nil {
		return err
	}
	rows, err = x.QueryContext(ctx, bind(d, `SELECT id, choice, text, note, agent_reply FROM replies WHERE owner_id = ? AND thread_id = ? ORDER BY seq, id`),
		string(owner), threadID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var r library.Reply
		if err := rows.Scan(&r.ID, &r.Choice, &r.Text, &r.Note, &r.AgentReply); err != nil {
			rows.Close()
			return err
		}
		t.replies = append(t.replies, r)
	}
	return closeRows(rows)
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return err
}

// partMatch is the index row p having, for each piece, a word that starts
// with it. All pieces of a word are in one row (searchtext.IndexParts).
func (b *sqlBuilder) partMatch(pieces []string) string {
	if len(pieces) == 0 {
		return "1 = 0"
	}
	if b.d == Postgres {
		return PartsVector + " @@ CAST(" + b.arg(allStart(b.d, pieces)) + " AS tsquery)"
	}
	// The SQLite index knows artifacts, not places: the words are read.
	return b.startIn("p.words", pieces)
}

// startIn is the words in col having, for each piece, one that starts with
// it.
func (b *sqlBuilder) startIn(col string, pieces []string) string {
	find := "instr"
	if b.d == Postgres {
		find = "strpos"
	}
	starts := func(p string) string { return find + "(' ' || " + col + ", " + b.arg(" "+p) + ") > 0" }
	conds := make([]string, len(pieces))
	for i, p := range pieces {
		conds[i] = starts(p)
		if other := searchtext.OtherTonePosition(p); other != "" {
			conds[i] = "(" + conds[i] + " OR " + starts(other) + ")"
		}
	}
	return strings.Join(conds, " AND ")
}

// LibraryFoundSQL reads, for the given owned and invited artifacts, every place
// that matches at least one of the words, with a 0 or 1 per word after the
// place's columns.
func LibraryFoundSQL(d Dialect, owner string, ids, words []string, originals []library.OriginalKey) (string, []any) {
	b := &sqlBuilder{d: d}
	flags := make([]string, len(words))
	names := make([]string, len(words))
	for i, w := range words {
		names[i] = "m" + strconv.Itoa(i)
		flags[i] = boolean(b.partMatch(searchtext.Pieces(w))) + " AS " + names[i]
	}
	var filter string
	if len(originals) == 0 {
		filter = `p.owner_id = ` + b.arg(owner) + ` AND p.thread_id IN (` + b.list(ids) + `)`
	} else {
		pairs := make([]string, 0, len(ids)+len(originals))
		for _, id := range ids {
			pairs = append(pairs, "("+b.same(owner)+", "+b.arg(id)+")")
		}
		for _, key := range originals {
			pairs = append(pairs, "("+b.same(string(key.Owner))+", "+b.arg(key.ID)+")")
		}
		filter = `(p.owner_id, p.thread_id) IN (VALUES ` + strings.Join(pairs, ", ") + `)`
	}
	query := `SELECT x.thread_id, x.kind, x.ref, x.page_id, x.page_title, x.pos, ` + strings.Join(prefixed("x.", names), ", ") + `
FROM (SELECT p.thread_id, p.kind, p.ref, p.page_id, p.page_title, p.pos, p.key, ` + strings.Join(flags, ", ") + `
  FROM search_parts p WHERE ` + filter + `) x
WHERE ` + strings.Join(prefixed("x.", names), " + ") + ` > 0
ORDER BY x.thread_id, x.key`
	return b.finish(query), b.args
}

func prefixed(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}
