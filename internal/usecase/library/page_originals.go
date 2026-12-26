package library

import (
	"maps"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The library's rows for other people's artifacts, beside those of the owner.

// perOwner reads something about the rows that fit, one read for each owner
// of them: most pages have one.
func perOwner[T any](rows []PageRow, fits func(PageRow) bool, read func(owner kernel.OwnerID, ids []string) (map[string]T, error)) (map[string]T, error) {
	var owners []kernel.OwnerID
	ids := map[kernel.OwnerID][]string{}
	for _, r := range rows {
		if !fits(r) {
			continue
		}
		if ids[r.Owner] == nil {
			owners = append(owners, r.Owner)
		}
		ids[r.Owner] = append(ids[r.Owner], r.ID)
	}
	out := map[string]T{}
	for _, o := range owners {
		got, err := read(o, ids[o])
		if err != nil {
			return nil, err
		}
		maps.Copy(out, got)
	}
	return out, nil
}

// memberFacts is f as an invited person may know it: what the artifact itself
// says. Rules, grants, requests, copies, how many it is opened to and who
// archived it are its owner's.
func memberFacts(f RowFacts) RowFacts {
	return RowFacts{Template: f.Template, Files: f.Files, WantsOK: f.WantsOK, AskedBy: f.AskedBy}
}
