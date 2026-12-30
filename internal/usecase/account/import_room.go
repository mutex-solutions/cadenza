package account

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// checkImportQuota refuses an import that takes the account over its limits.
// It runs before the files are written and again under the account's lock
// when the rows are added.
func (s *Service) checkImportQuota(ctx context.Context, r Repo, owner kernel.OwnerID, tables []Table) error {
	hasCatalog := len(rowsOf(tables, "catalog_heads"))+len(rowsOf(tables, "templates"))+len(rowsOf(tables, "blocks")) > 0
	return s.allowImport(ctx, r, owner, hasCatalog, func(stored map[StoredKey]bool) (Usage, error) {
		if hasCatalog {
			if err := checkCatalogRoom(ctx, r, owner, tables, stored); err != nil {
				return Usage{}, err
			}
		}
		return importUsage(tables, stored)
	})
}

// allowNewFiles refuses an export whose files, by hash with their declared
// sizes, take the account over its storage limit.
func (s *Service) allowNewFiles(ctx context.Context, owner kernel.OwnerID, sizes map[string]int64) error {
	if len(sizes) == 0 {
		return nil
	}
	return s.allowImport(ctx, s.d.Store, owner, false, func(stored map[StoredKey]bool) (Usage, error) {
		var add Usage
		for sha, n := range sizes {
			if !stored[fileKey(sha)] {
				add.Bytes += n
			}
		}
		return add, nil
	})
}

// allowImport refuses what takes the account over its limits, where adds says
// how much is new beside what is stored. A catalog has limits even without a storage quota.
// Usage is read first: a file that is forgotten in between is then counted as
// still stored, never as free room.
func (s *Service) allowImport(ctx context.Context, r Repo, owner kernel.OwnerID, hasCatalog bool, adds func(stored map[StoredKey]bool) (Usage, error)) error {
	if q := s.Limits(owner); !hasCatalog && q.MaxBytes <= 0 && q.MaxArtifacts <= 0 {
		return nil
	}
	used, err := r.Usage(ctx, owner)
	if err != nil {
		return err
	}
	stored, err := r.Stored(ctx, owner)
	if err != nil {
		return err
	}
	add, err := adds(stored)
	if err != nil {
		return err
	}
	return s.allowBeside(owner, used, add)
}

func fileKey(sha string) StoredKey { return StoredKey{Kind: "file", Name: sha} }

// importUsage is what Repo.Usage counts more once the tables, checked and
// rendered, are in an account that has stored: a file or definition that is
// there already stays as it is, and of two rows for one the first goes in. A
// change to what Usage counts needs one here: the storage tests compare the two.
func importUsage(tables []Table, stored map[StoredKey]bool) (Usage, error) {
	add := Usage{Artifacts: int64(len(rowsOf(tables, "threads")))}
	for _, draft := range rowsOf(tables, "drafts") {
		if id, _ := draft["artifact_id"].(string); id == "" {
			add.Artifacts++
		}
	}
	counted := map[StoredKey]bool{}
	isNew := func(k StoredKey) bool {
		if stored[k] || counted[k] {
			return false
		}
		counted[k] = true
		return true
	}
	for _, file := range rowsOf(tables, "files") {
		sha, _ := file["sha256"].(string)
		if n, ok := file["size"].(json.Number); ok && isNew(fileKey(sha)) {
			v, err := n.Int64()
			if err != nil {
				return Usage{}, kernel.Invalid("the export is damaged: files size %v", n)
			}
			add.Bytes += v
		}
	}
	for table, kind := range catalogTables {
		for _, r := range rowsOf(tables, table) {
			name, _ := r["name"].(string)
			if isNew(StoredKey{Kind: kind, Name: name, Version: rowInt(r["version"])}) {
				add.Definitions += storedText(r["definition"])
			}
		}
	}
	add.Bytes += add.Definitions + openedText(tables)
	return add, nil
}

// openedText is the bytes of the versions, and what they attach, of the
// artifacts that were opened from a file.
func openedText(tables []Table) int64 {
	opened, posts := map[string]bool{}, map[string]bool{}
	for _, r := range rowsOf(tables, OriginsTable) {
		id, _ := r["artifact_id"].(string)
		opened[id] = true
	}
	var n int64
	for _, r := range rowsOf(tables, "posts") {
		if thread, _ := r["thread_id"].(string); opened[thread] {
			id, _ := r["id"].(string)
			posts[id] = true
			n += storedText(r["summary"]) + storedText(r["summary_html"])
		}
	}
	for _, r := range rowsOf(tables, "attachments") {
		if post, _ := r["post_id"].(string); posts[post] {
			n += storedText(r["data"]) + storedText(r["view"])
		}
	}
	return n
}

// storedText is the bytes a value takes in a text column. A number in an
// edited export is stored as its digits.
func storedText(v any) int64 {
	switch x := v.(type) {
	case string:
		return int64(len(x))
	case json.Number:
		return int64(len(x))
	}
	return 0
}
