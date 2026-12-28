package library

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The library's rows for other people's artifacts, beside those of the owner.

// OriginalKey pairs an invited row with its actual owner, not the viewer.
type OriginalKey struct {
	Owner kernel.OwnerID
	ID    string
}

// pageKeys keeps the viewer's own ids separate from invited rows. Received
// copies have no facts, and are found by their title only.
func pageKeys(rows []PageRow, search bool) (owner kernel.OwnerID, ids []string, originals []OriginalKey) {
	for _, r := range rows {
		if r.original() {
			originals = append(originals, OriginalKey{r.Owner, r.ID})
		} else if r.SharedSlug == "" && (!search || r.Author != permissiondomain.AuthorShared) {
			owner = r.Owner
			ids = append(ids, r.ID)
		}
	}
	return owner, ids, originals
}

// memberFacts is f as an invited person may know it: what the artifact itself
// says. Rules, grants, requests, copies, how many it is opened to and who
// archived it are its owner's.
func memberFacts(f RowFacts) RowFacts {
	return RowFacts{Template: f.Template, TemplateTitle: f.TemplateTitle, Files: f.Files, WantsOK: f.WantsOK, AskedBy: f.AskedBy}
}
