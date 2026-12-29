package account

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// keepAttachmentLimit takes the attachments over their number out of each
// post, the last ones first, and says of which artifacts. It refuses none: a
// server that didn't count them exported them, and its owner still gets the
// rest. The files stay in the account.
func keepAttachmentLimit(tables []Table) []LeftOut {
	byPost := map[string][]Row{}
	for _, r := range rowsOf(tables, "attachments") {
		post, _ := r["post_id"].(string)
		byPost[post] = append(byPost[post], r)
	}
	limits := map[string]int{}
	drop := map[string]map[int]bool{} // by post, the places of what goes
	for post, rows := range byPost {
		if len(rows) <= library.MaxAttachments {
			continue
		}
		slices.SortStableFunc(rows, func(a, b Row) int { return cmp.Compare(rowInt(a["idx"]), rowInt(b["idx"])) })
		limit := rowsLimit(rows)
		if len(rows) <= limit {
			continue
		}
		limits[post], drop[post] = limit, map[int]bool{}
		for _, r := range rows[limit:] {
			drop[post][rowInt(r["idx"])] = true
		}
	}
	if len(drop) == 0 {
		return nil
	}
	for i := range tables {
		if tables[i].Name == "attachments" {
			tables[i].Rows = pruneRows(tables[i].Rows, func(r Row) bool {
				post, _ := r["post_id"].(string)
				return drop[post][rowInt(r["idx"])]
			})
		}
	}
	return leftOutAttachments(tables, limits)
}

// rowsLimit is library.AttachmentLimit for the attachments of one post, in order.
func rowsLimit(rows []Row) int {
	var files []media.FileRef
	for _, r := range rows {
		raw, _ := r["file"].(string)
		var f media.FileRef
		if raw != "" && json.Unmarshal([]byte(raw), &f) == nil {
			files = append(files, f)
		}
	}
	return library.AttachmentLimit(files, len(rows)-len(files))
}

// leftOutAttachments names the artifacts of the posts in limits, once each.
func leftOutAttachments(tables []Table, limits map[string]int) []LeftOut {
	titles, seen := map[string]string{}, map[string]bool{}
	for _, r := range rowsOf(tables, "threads") {
		id, _ := r["id"].(string)
		titles[id], _ = r["title"].(string)
	}
	var out []LeftOut
	for _, r := range rowsOf(tables, "posts") {
		id, _ := r["id"].(string)
		thread, _ := r["thread_id"].(string)
		limit, cut := limits[id]
		if !cut || seen[thread] || len(out) == maxLeftOut {
			continue
		}
		seen[thread] = true
		title := []rune(kernel.CleanName(titles[thread]))
		out = append(out, LeftOut{Kind: "attachments", Name: fmt.Sprintf("after the first %d of %q", limit, string(title[:min(len(title), maxLeftOutName)]))})
	}
	return out
}
