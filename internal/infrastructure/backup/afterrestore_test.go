package backup_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

const decisions = "testdata/after_restore.txt"

// A restore brings back what people closed, stopped, took back, removed,
// blocked or signed out since the backup. For every table somebody decided
// what happens to that. This fails for a new table or column until its line in
// testdata/after_restore.txt says so too: open-links closes it again, the docs
// tell the operator to look, it runs out by itself, or nothing can be closed in it.
func TestEveryTableHasADecisionForAfterARestore(t *testing.T) {
	file, err := os.ReadFile(decisions)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "reference", "server-commands.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, byHand, _ := strings.Cut(string(docs), "\nWhat to do by hand afterwards:\n")
	byHand, _, _ = strings.Cut(byHand, "\n## ")
	reads := openLinksSource(t)
	decided := map[string]string{} // table to its columns
	for line := range strings.Lines(string(file)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, " | ")
		if len(parts) != 3 {
			t.Fatalf("%q: write table | decisions | columns", line)
		}
		decided[parts[0]] = parts[2]
		for decision := range strings.SplitSeq(parts[1], "; ") {
			if problem := unfounded(parts[0], decision, reads, byHand); problem != "" {
				t.Errorf("%s: %s: %s", parts[0], decision, problem)
			}
		}
	}
	checkRestoreColumns(t, decided)
}

func checkRestoreColumns(t *testing.T, decided map[string]string) {
	t.Helper()
	version, err := sqlstore.LatestVersion("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	// The list also covers the report and notification columns on newer schemas.
	if version < 90 {
		decided["reports"] = strings.TrimSuffix(decided["reports"], " text_from")
	}
	if version < 91 {
		decided["notifications"] = strings.Replace(decided["notifications"], " due_at ", " ", 1)
	}
	for table, columns := range tablesNow(t, version) {
		if was, ok := decided[table]; !ok {
			t.Errorf("new table: can somebody close, stop, take back, remove or block something in it? Decide what a restore does to that:\n%s | closed, by hand, runs out or nothing: why | %s", table, columns)
		} else if was != columns {
			t.Errorf("%s has other columns: decide what a restore does to them, then write the columns down:\nwas %s\nnow %s", table, was, columns)
		}
		delete(decided, table)
	}
	for table := range decided {
		t.Errorf("%s is gone: remove its line", table)
	}
}

// unfounded is what is wrong with a decision about table, "" for nothing.
func unfounded(table, decision, reads, byHand string) string {
	kind, why, _ := strings.Cut(decision, ": ")
	switch {
	case why == "":
		return "say why"
	case kind == "closed" && !regexp.MustCompile(`(FROM|JOIN|UPDATE|INTO|") ?`+table+`\b`).MatchString(reads):
		return "open-links doesn't read this table"
	case kind == "by hand" && !strings.Contains(byHand, "\n- **"+why):
		return "the docs' list for after a restore has no such point"
	case !slices.Contains([]string{"closed", "by hand", "runs out", "nothing"}, kind):
		return "no such decision"
	}
	return ""
}

// openLinksSource is the code that reads and closes for open-links.
func openLinksSource(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob("../persistence/sqlstore/open*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	var all strings.Builder
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func tablesNow(t *testing.T, version int64) map[string]string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "x.db")+"?_pragma=synchronous(OFF)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlstore.Migrate(ctx, db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	tables, err := sqlstore.TablesAt("sqlite", version)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, table := range tables {
		cols, err := sqlstore.Columns(ctx, db, sqlstore.SQLite, table)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, c := range cols {
			names = append(names, c.Name)
		}
		slices.Sort(names)
		out[table] = strings.Join(names, " ")
	}
	if len(out) < 90 {
		t.Fatal(fmt.Sprint("only ", len(out), " tables"))
	}
	return out
}
