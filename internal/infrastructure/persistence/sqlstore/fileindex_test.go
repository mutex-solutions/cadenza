package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// hexID is a made-up file hash.
func hexID(n int) string { return fmt.Sprintf("%064x", n) }

// A server whose content uses files it has no record of using gets the
// records, for the files its versions and replies show and no others.
func TestFileIndexMigration(t *testing.T) {
	eachEngine(t, "cadenza_file_index_test", testFileIndexMigration)
}

func testFileIndexMigration(t *testing.T, d *sql.DB, engine string) {
	ctx := context.Background()
	if err := MigrateTo(ctx, d, engine, 35); err != nil {
		t.Fatal(err)
	}
	const posts = 2*indexBatch + 1 // more than one batch, the last not full
	const (
		posted = iota + 1
		postedPreview
		shown
		replied
		repliedPreview
		onlyInData
		notStored
		othersFile
		recorded
	)
	file := func(n, preview int) string {
		p := ""
		if preview != 0 {
			p = fmt.Sprintf(`,"preview_sha256":"%s"`, hexID(preview))
		}
		return fmt.Sprintf(`{"sha256":"%s","size":1,"type":"image/png","name":"a.png"%s}`, hexID(n), p)
	}
	var ps, as []string
	for i := range posts {
		ps = append(ps, fmt.Sprintf(`('p_%04d', 'o', 't_%d', %d, '', '', '', 's', 'r_%d', 1)`, i, i%2, i, i))
		as = append(as, fmt.Sprintf(`('p_%04d', 0, '', 0, '', '', '%s')`, i, file(1000+i, 0)))
	}
	as = append(as,
		`('p_0000', 1, '', 0, '', '', '`+file(posted, postedPreview)+`')`,
		`('p_0000', 2, 'x', 1, '{"note":`+file(onlyInData, 0)+`}', '{"template":"x","slots":[{"name":"shot","block":"image","value":{"file":`+file(shown, 0)+`}}]}', '')`,
		`('p_0000', 3, '', 0, '', '{"sha256": broken', '{"sha256": broken')`,
		`('p_0000', 4, '', 0, '', '', '`+file(notStored, 0)+`')`,
		`('p_0000', 5, '', 0, '', '', '`+file(othersFile, 0)+`')`,
		`('p_0000', 6, '', 0, '', '', '`+file(recorded, 0)+`')`)
	var fs []string
	for i := range posts {
		fs = append(fs, fmt.Sprintf(`('o', '%s', 1, 'image/png', 'a.png', 1)`, hexID(1000+i)))
	}
	for _, n := range []int{posted, postedPreview, shown, replied, repliedPreview, onlyInData, recorded} {
		fs = append(fs, fmt.Sprintf(`('o', '%s', 1, 'image/png', 'a.png', 1)`, hexID(n)))
	}
	fs = append(fs, fmt.Sprintf(`('o_other', '%s', 1, 'image/png', 'a.png', 1)`, hexID(othersFile)))
	reply := `INSERT INTO replies (id, owner_id, thread_id, post_id, question_id, session_id, kind, choice, text, verdict, spot, files, extra, seq, created_at, agent_reply)
		VALUES ('%s', 'o', 't_1', 'p_0001', '', '', 'note', '', '', '', '', '%s', '', 1, 1, '')`
	exec(t, d, engine,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at) VALUES `+strings.Join(ps, ", "),
		`INSERT INTO attachments (post_id, idx, template, version, data, view, file) VALUES `+strings.Join(as, ", "),
		`INSERT INTO files (owner_id, sha256, size, type, name, created_at) VALUES `+strings.Join(fs, ", "),
		`INSERT INTO artifact_files (owner_id, sha256, thread_id) VALUES ('o', '`+hexID(recorded)+`', 't_0')`,
		fmt.Sprintf(reply, "r_1", `[`+file(replied, repliedPreview)+`]`),
		fmt.Sprintf(reply, "r_2", `[broken`))

	var want []string
	for i := range posts {
		want = append(want, fmt.Sprintf("%s t_%d", hexID(1000+i), i%2))
	}
	for n, thread := range map[int]string{posted: "t_0", postedPreview: "t_0", shown: "t_0", recorded: "t_0", replied: "t_1", repliedPreview: "t_1"} {
		want = append(want, hexID(n)+" "+thread)
	}
	slices.Sort(want)
	for range 2 {
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		if got := fileIndex(t, d); !slices.Equal(got, want) {
			t.Fatalf("%d files on record, want %d; the first few: %v", len(got), len(want), got[:min(12, len(got))])
		}
	}
	if _, err := d.ExecContext(ctx, `SELECT 1 FROM found_files`); err == nil {
		t.Error("the migration left its working table behind")
	}
}

func fileIndex(t *testing.T, d *sql.DB) []string {
	t.Helper()
	var out []string
	err := eachRow(context.Background(), d, `SELECT sha256, thread_id FROM artifact_files WHERE owner_id = 'o'`, nil, func(rows *sql.Rows) error {
		var sha, thread string
		err := rows.Scan(&sha, &thread)
		out = append(out, sha+" "+thread)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}
