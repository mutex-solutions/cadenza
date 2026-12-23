package account

import "github.com/mutex-solutions/cadenza/internal/kernel"

// renameDrafts gives imported drafts new ids: an editor still open on a draft
// this account had before must not take an imported one for it. Nothing else
// in an export names a draft.
func renameDrafts(tables []Table) {
	for _, r := range rowsOf(tables, "drafts") {
		r["id"] = kernel.NewID("d")
	}
}
