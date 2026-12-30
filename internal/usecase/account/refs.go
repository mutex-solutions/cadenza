package account

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// refColumns name what each reference column points at: the table whose
// "id" (or sha256, for files) it must be among in the same import. An
// import is someone's own file, so it may say anything; checked this way it
// can only point at what it brings, never at another account's rows.
var refColumns = map[string]string{
	"thread_id":   "threads",
	"artifact_id": "threads",
	"post_id":     "posts",
	"question_id": "questions",
	"reply_id":    "replies",
	"grant_id":    "grants",
	"session_id":  "agent_sessions",
	"machine_id":  "machines",
	"sha256":      "files",
}

// keyColumn is the column a table's rows are referred to by.
func keyColumn(table string) string {
	if table == "files" {
		return "sha256"
	}
	return "id"
}

// CheckRefs refuses an import whose rows point outside it. An empty
// reference means none (an owner's post has no session).
func CheckRefs(tables []Table) error {
	keys := map[string]map[string]bool{}
	for _, t := range tables {
		if _, dup := keys[t.Name]; dup {
			return kernel.Invalid("the export has two %s tables", t.Name).
				WithFix("export it again from the server it came from")
		}
		col := keyColumn(t.Name)
		set := map[string]bool{}
		for i, r := range t.Rows {
			if v, ok := r[col].(string); ok && v != "" {
				if set[v] {
					return kernel.Invalid("the export is damaged: %s row %d: %s %q appears twice", t.Name, i+1, col, v).
						WithFix("export it again from the server it came from")
				}
				set[v] = true
			}
		}
		keys[t.Name] = set
	}
	for _, t := range tables {
		own := keyColumn(t.Name)
		for i, r := range t.Rows {
			if err := checkRow(t.Name, own, r, keys); err != nil {
				return kernel.Invalid("the export is damaged: %s row %d: %v", t.Name, i+1, err).
					WithFix("export it again from the server it came from")
			}
		}
	}
	return nil
}

// checkAttached holds each reply to the artifacts one may attach: whoever opens
// its artifact looks every one of them up.
func checkAttached(tables []Table) error {
	threads := map[string]bool{}
	for _, row := range rowsOf(tables, "threads") {
		if id, _ := row["id"].(string); id != "" {
			threads[id] = true
		}
	}
	for i, r := range rowsOf(tables, "replies") {
		raw, _ := r["artifacts"].(string)
		if raw == "" {
			continue
		}
		var ids []string
		if json.Unmarshal([]byte(raw), &ids) != nil || len(ids) > library.MaxReplyArtifacts {
			return kernel.Invalid("the export is damaged: replies row %d attaches more than %d artifacts, or unreadable ones", i+1, library.MaxReplyArtifacts).
				WithFix("export it again from the server it came from")
		}
		kept := slices.DeleteFunc(ids, func(id string) bool { return !threads[id] })
		if len(kept) != len(ids) {
			data, err := json.Marshal(kept)
			if err != nil {
				return err
			}
			r["artifacts"] = string(data)
		}
	}
	return nil
}

func checkRow(table, own string, r Row, keys map[string]map[string]bool) error {
	for col, target := range refColumns {
		if col == own && target == table {
			continue // the row's own key
		}
		v, present := r[col]
		if !present || v == nil || v == "" {
			continue
		}
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s is not text", col)
		}
		if !keys[target][s] {
			return fmt.Errorf("%s %q is not in the export", col, s)
		}
	}
	return nil
}
