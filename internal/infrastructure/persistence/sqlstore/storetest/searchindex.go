package storetest

// The index behind search inside the content: what is deleted leaves it, an
// upgrade fills it and an import builds it.

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// SearchIndex checks the index itself, on the database x of a store: what
// is deleted leaves it, and it always holds what building it again gives.
// Each deletion begins with every row written: only it can leave one out of
// date then.
func SearchIndex(t *testing.T, open func(t *testing.T) (Store, sqlstore.Execer, sqlstore.Dialect)) {
	t.Run("DeletedContentLeaves", func(t *testing.T) {
		s, x, d := open(t)
		lib := libraryOver(s.Library())
		c := newContent(t, s, owner, "Gone")
		c.version("harbour", `{"body": "lighthouse"}`)
		c.question("which quay?")
		keep := c.reply(librarydomain.ReplyNote, "", "the pilot knows")
		must(t, s.Library().SetAgentReply(ctx, owner, keep, "noted", t0))
		back := c.reply(librarydomain.ReplyAnswer, "", "taken back")
		if n := len(indexRows(t, x, d)); n != 6 {
			t.Fatalf("%d index rows, want 6: %v", n, indexRows(t, x, d))
		}
		catchUp(t, s)
		if _, err := s.Library().TakeBackReply(ctx, owner, back); err != nil {
			t.Fatal(err)
		}
		if rows := indexRows(t, x, d); len(rows) != 5 || strings.Contains(fmt.Sprint(rows), "taken") {
			t.Fatalf("after taking a reply back: %v", rows)
		}
		wantPlaces(t, s, owner, "taken", map[string][]string{})
		catchUp(t, s)
		must(t, lib.Delete(ctx, owner, c.th.ID))
		if rows := indexRows(t, x, d); len(rows) != 0 {
			t.Fatalf("a deleted artifact left %v", rows)
		}
		if n := ftsWords(t, x, d); n != 0 {
			t.Fatalf("a deleted artifact left %d words in the word index", n)
		}
		must(t, lib.Restore(ctx, owner, c.th.ID))
		if rows := indexRows(t, x, d); len(rows) != 5 {
			t.Fatalf("after undoing the delete: %v", rows)
		}
	})
	t.Run("DeletedPostAndQuestionLeave", func(t *testing.T) {
		s, x, _ := open(t)
		deletedPostAndQuestionLeave(t, s, x)
	})
	t.Run("EqualsBuildingAgain", func(t *testing.T) {
		s, x, d := open(t)
		equalsBuildingAgain(t, s, x, d)
	})
	t.Run("DeletedAccountLeaves", func(t *testing.T) {
		s, x, d := open(t)
		w := newFileWorld(s)
		w.member(t)
		c := newContent(t, s, owner, "Mine")
		c.version("harbour", `{"body": "lighthouse"}`)
		c.reply(librarydomain.ReplyNote, "", "pilot")
		const stranger = kernel.OwnerID("o_2")
		theirs := newContent(t, s, stranger, "Theirs")
		theirs.version("quay", `{}`)
		catchUp(t, s)
		_, err := s.Archive().DeleteAccount(ctx, deletion)
		must(t, err)
		rows := indexRows(t, x, d)
		if len(rows) != 1 || !strings.Contains(rows[0], string(stranger)) {
			t.Fatalf("after deleting the account the index holds %v", rows)
		}
	})
}

// AnswersTogether stores three answers of one artifact and one of another in
// one transaction, inside around, and checks each is found.
func AnswersTogether(t *testing.T, s Store, around func(store func())) {
	one, two := newContent(t, s, owner, "One"), newContent(t, s, owner, "Two")
	one.version("plan", `{}`)
	two.version("plan", `{}`)
	around(func() {
		must(t, s.Library().InTx(ctx, func(r library.Repo) error {
			for i, a := range []struct {
				of   *content
				text string
			}{{one, "harbour"}, {one, "lighthouse"}, {two, "quay"}, {one, "pilot"}} {
				if err := r.CreateReply(ctx, &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: a.of.th.ID, SessionID: a.of.th.SessionID,
					Kind: librarydomain.ReplyAnswer, Text: a.text, Seq: int64(900 + i), CreatedAt: t0}); err != nil {
					return err
				}
			}
			return nil
		}))
	})
	for q, title := range map[string]string{"harbour": "One", "lighthouse": "One", "pilot": "One", "quay": "Two"} {
		wantPlaces(t, s, owner, q, map[string][]string{title: {librarydomain.FoundAnswer}})
	}
}

// equalsBuildingAgain writes every kind of place one by one, then builds the
// index again: the rows are the same.
func equalsBuildingAgain(t *testing.T, s Store, x sqlstore.Execer, d sqlstore.Dialect) {
	c := newContent(t, s, owner, "One")
	c.version("first", `{"body": "old"}`)
	c.question("which quay?", "north", "south")
	c.post(library.Post{Question: true, Summary: "choose", Attachments: []library.Attachment{{Template: "options", Version: 1, Data: []byte(`{"options": ["a1", "b2"]}`)}}})
	rep := c.reply(librarydomain.ReplyAnswer, "north", "tide")
	must(t, s.Library().CreateQuestion(ctx, &library.Question{ID: kernel.NewID("q"), Owner: owner, ThreadID: c.th.ID, SessionID: c.th.SessionID, Text: "agreed?",
		Detail: library.QuestionDetail{Group: "Harbour", Proposal: "paint the buoy", Reason: "it rusts"}, Status: librarydomain.QuestionOpen,
		RetryID: kernel.NewID("retry"), CreatedAt: t0}))
	must(t, s.Library().CreateReply(ctx, &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: c.th.ID, SessionID: c.th.SessionID,
		Kind: librarydomain.ReplyAnswer, Decision: librarydomain.DecisionApprove, Note: "only in green", Seq: 9000, CreatedAt: t0}))
	must(t, s.Library().SetAgentReply(ctx, owner, rep, "first reply", t0))
	must(t, s.Library().SetAgentReply(ctx, owner, rep, "second reply", t0))
	c.version("second", `{"$pages": [{"id": "p1", "title": "Page one", "blocks": [{"value": "text one"}]}, {"id": "p2", "title": "Page two", "blocks": [{"value": "text two"}]}]}`)
	c.post(library.Post{Attachments: []library.Attachment{{File: &media.FileRef{SHA256: sha('c'), Size: 1, Type: media.TypePNG, Name: "shot.png"}}}})
	drawn := newContent(t, s, owner, "Drawn")
	drawn.post(library.Post{Summary: "how a parcel travels", Attachments: []library.Attachment{{Data: []byte(`{"drawing_words": "station"}`),
		File: &media.FileRef{SHA256: sha('d'), Size: 1, Type: media.TypeOctetStream, Name: "way.excalidraw"}}}})
	two := newContent(t, s, owner, "Two")
	two.reply(librarydomain.ReplySketch, "", "")
	before := indexRows(t, x, d)
	if len(before) == 0 {
		t.Fatal("nothing was indexed")
	}
	for _, id := range []string{c.th.ID, drawn.th.ID, two.th.ID} {
		must(t, sqlstore.IndexThread(ctx, x, d, owner, id))
	}
	if after := indexRows(t, x, d); !slices.Equal(before, after) {
		t.Errorf("the index\n %v\nis not what building it again gives\n %v", strings.Join(before, "\n "), strings.Join(after, "\n "))
	}
}

// deletedPostAndQuestionLeave deletes a version, then a question, of an
// artifact that stays: only their own words leave.
func deletedPostAndQuestionLeave(t *testing.T, s Store, x sqlstore.Execer) {
	c := newContent(t, s, owner, "Kept")
	c.version("lighthouse", `{}`)
	c.question("which quay?")
	c.question("which pilot?")
	c.reply(librarydomain.ReplyNote, "", "ask the harbour")
	found := func(q string, in ...string) {
		t.Helper()
		want := map[string][]string{}
		if len(in) > 0 {
			want["Kept"] = in
		}
		wantPlaces(t, s, owner, q, want)
	}
	remove := func(stmt string) {
		t.Helper()
		catchUp(t, s)
		_, err := x.ExecContext(ctx, stmt)
		must(t, err)
	}
	found("lighthouse", librarydomain.FoundText)
	found("quay", librarydomain.FoundQuestion)
	remove(`DELETE FROM posts WHERE thread_id = '` + c.th.ID + `'`)
	found("lighthouse")
	found("quay", librarydomain.FoundQuestion)
	remove(`DELETE FROM questions WHERE text = 'which quay?'`)
	found("quay")
	found("pilot", librarydomain.FoundQuestion)
	found("harbour", librarydomain.FoundAnswer)
}

// indexRows are the rows of the search index, each as one line, in a fixed order.
func indexRows(t *testing.T, x sqlstore.Execer, _ sqlstore.Dialect) []string {
	t.Helper()
	rows, err := x.QueryContext(ctx, `SELECT owner_id, thread_id, kind, ref, page_id, page_title, pos, words FROM search_parts`)
	must(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var o, th, kind, ref, page, title, words string
		var pos int64
		must(t, rows.Scan(&o, &th, &kind, &ref, &page, &title, &pos, &words))
		out = append(out, fmt.Sprintf("%s %s %s %s %q %q %d %s", o, th, kind, ref, page, title, pos, words))
	}
	must(t, rows.Err())
	slices.Sort(out)
	return out
}

// ftsWords counts the words SQLite's word index holds; Postgres keeps its
// index with the rows.
func ftsWords(t *testing.T, x sqlstore.Execer, d sqlstore.Dialect) int {
	t.Helper()
	if d != sqlstore.SQLite {
		return 0
	}
	rows, err := x.QueryContext(ctx, `SELECT count(*) FROM threads_search WHERE threads_search MATCH '"a"* OR "h"* OR "l"* OR "p"* OR "q"* OR "t"* OR "n"* OR "w"*'`)
	must(t, err)
	defer rows.Close()
	var n int
	for rows.Next() {
		must(t, rows.Scan(&n))
	}
	must(t, rows.Err())
	return n
}

// beforeSearchParts is the last released schema version without search inside the content.
const beforeSearchParts = 60

// SeedOldContent brings the empty db to the schema before search inside the
// content and adds an artifact with text to it.
func SeedOldContent(t *testing.T, db *sql.DB, engine string) {
	t.Helper()
	must(t, sqlstore.MigrateTo(ctx, db, engine, beforeSearchParts))
	no := "FALSE"
	for _, stmt := range []string{
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at) VALUES
  ('t_1', 'o_1', 's', 'm', 'Old plan', 'active', 3, 1, 1), ('t_2', 'o_1', 's', 'm', 'Old canvas', 'active', 2, 2, 2), ('t_3', 'o_2', 's', 'm', 'Theirs', 'active', 2, 3, 3)`,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at, question) VALUES
  ('p_1', 'o_1', 't_1', 1, 't', 'first harbour', '', 's', 'r1', 1, ` + no + `), ('p_2', 'o_1', 't_1', 2, 't', 'second', '', 's', 'r2', 2, ` + no + `),
  ('p_3', 'o_1', 't_2', 1, 't', 'Ghi chú về cảng', '', 's', 'r3', 3, ` + no + `), ('p_4', 'o_2', 't_3', 1, 't', 'lighthouse', '', 's', 'r4', 4, ` + no + `)`,
		`INSERT INTO attachments (post_id, idx, template, version, data, view, file) VALUES
  ('p_2', 0, 'notes', 1, '{"body": "the lighthouse keeper"}', '{}', 'null'),
  ('p_2', 1, '@pages', 1, '{"$pages": [{"id": "plan", "title": "Plan", "blocks": [{"value": "dredge"}]}]}', '{}', 'null')`,
		`INSERT INTO questions (id, owner_id, thread_id, post_id, session_id, text, text_html, choices, waiting, notify_title, status, replaced_by, retry_id, created_at) VALUES
  ('q_1', 'o_1', 't_1', 'p_2', 's', 'which quay?', '', '["north","south"]', ` + no + `, '', 'open', '', 'rq', 5)`,
		`INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files, extra, seq, created_at, agent_reply) VALUES
  ('r_1', 'o_1', 't_1', 'p_2', 'q_1', 's', 'answer', 'north', 'with the tide', '', 'null', 'null', '', 1, 6, 'booked the berth')`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
}

// CheckOldContent checks search finds the text SeedOldContent added, once
// upgraded.
func CheckOldContent(t *testing.T, s Store) {
	t.Helper()
	catchUp(t, s)
	for q, want := range map[string]map[string][]string{
		"harbour":    {},
		"lighthouse": {"Old plan": {librarydomain.FoundText}},
		"dredge":     {"Old plan": {"text:plan:Plan"}},
		"quay":       {"Old plan": {librarydomain.FoundQuestion}},
		"tide":       {"Old plan": {librarydomain.FoundAnswer}},
		"berth":      {"Old plan": {librarydomain.FoundReply}},
		"cang":       {"Old canvas": {librarydomain.FoundText}},
		"chú":        {"Old canvas": {librarydomain.FoundText}},
	} {
		wantPlaces(t, s, owner, q, want)
	}
}

// ContentAfterImport checks an imported account's text is found.
func ContentAfterImport(t *testing.T, from, to Store) {
	c := newContent(t, from, owner, "Moved")
	c.version("harbour", `{"body": "Đà Nẵng lighthouse"}`)
	c.question("which quay?")
	c.reply(librarydomain.ReplyNote, "", "the pilot knows")
	last := to.LastWrite()
	must(t, to.Archive().ImportRows(ctx, mover, nil, tablesOf(export(t, from, owner))))
	if !to.LastWrite().After(last) {
		t.Error("import did not count as a write")
	}
	last = to.LastWrite()
	catchUp(t, to)
	if !to.LastWrite().After(last) {
		t.Error("search fill did not count as a write")
	}
	last = to.LastWrite()
	catchUp(t, to)
	if !to.LastWrite().Equal(last) {
		t.Error("empty search fill counted as a write")
	}
	for q, want := range map[string]map[string][]string{
		"da nang": {"Moved": {librarydomain.FoundText}}, "quay": {"Moved": {librarydomain.FoundQuestion}}, "pilot": {"Moved": {librarydomain.FoundAnswer}},
	} {
		wantPlaces(t, to, mover, q, want)
	}
}
