package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// importChunk is how many ids one existence check names.
const importChunk = 200

// ImportRows writes an export's tables to owner's account in tx. Every row
// gets the owner's id; machines and sessions arrive removed and revoked,
// with no working key. Rows whose ids this server has already refuse the
// whole import. A setting the export doesn't carry (the source never changed
// it from its default) resets the account's to the default too, so an import
// always leaves the account with the export's settings.
func ImportRows(ctx context.Context, tx *sql.Tx, d Dialect, owner kernel.OwnerID, tables []account.Table, now int64) error {
	byName := map[string][]account.Row{}
	for _, t := range tables {
		if !archived(t.Name) {
			return kernel.Invalid("the export has %s, which this server doesn't know", t.Name).WithFix("upgrade this server first")
		}
		byName[t.Name] = append(byName[t.Name], t.Rows...)
	}
	indexImport(byName)
	in := importTarget{tx: tx, d: d, owner: owner, now: now}
	for _, t := range ArchiveTables {
		rows := byName[t.Name]
		if len(rows) == 0 {
			if t.Replace {
				if err := clearSetting(ctx, tx, d, t.Name, owner); err != nil {
					return err
				}
			}
			continue
		}
		if err := importTable(ctx, in, t, rows); err != nil {
			return err
		}
	}
	// The export carries no search index: the server reads the artifacts
	// after the import (SearchFill).
	return importOrigins(ctx, in, byName[account.OriginsTable])
}

// clearSetting removes owner's row of a setting table: the setting is then
// its default until a row is written.
func clearSetting(ctx context.Context, tx *sql.Tx, d Dialect, table string, owner kernel.OwnerID) error {
	del := "DELETE FROM " + table + " WHERE owner_id = " + placeholder(d, 1) //nolint:gosec // table comes from the fixed archive table list
	if _, err := tx.ExecContext(ctx, del, string(owner)); err != nil {
		return kernel.Internal(err, "import %s", table)
	}
	return nil
}

func archived(name string) bool {
	for _, t := range ArchiveTables {
		if t.Name == name {
			return true
		}
	}
	return name == account.OriginsTable
}

type importTarget struct {
	tx    *sql.Tx
	d     Dialect
	owner kernel.OwnerID
	now   int64
}

func importTable(ctx context.Context, in importTarget, t ArchiveTable, rows []account.Row) error {
	tx, d, owner, now := in.tx, in.d, in.owner, in.now
	all, err := Columns(ctx, tx, d, t.Name)
	if err != nil {
		return err
	}
	cols := map[string]Column{}
	for _, c := range t.kept(all) {
		cols[c.Name] = c
	}
	if t.carriesCredit() {
		cols["author_id"] = Column{Name: "author_id"}
	}
	if _, ok := cols["id"]; ok {
		if err := checkIDsFree(ctx, tx, d, t.Name, rows); err != nil {
			return err
		}
	}
	if t.Replace {
		if err := clearSetting(ctx, tx, d, t.Name, owner); err != nil {
			return err
		}
	}
	if t.Name == "threads" {
		cols["title_words"], cols["block_words"] = Column{Name: "title_words"}, Column{Name: "block_words"}
	}
	if t.Name == "files" {
		// In one order, so that two imports can't wait for each other.
		slices.SortFunc(rows, func(a, b account.Row) int { return strings.Compare(text(a, "sha256"), text(b, "sha256")) })
	}
	for _, r := range rows {
		if err := insertRow(ctx, in, t, cols, prepareRow(t, cols, r, owner, now)); err != nil {
			return err
		}
	}
	if t.Name == "threads" {
		// Now nobody else can take these ids, or delete an artifact that has one.
		return checkIDs(ctx, tx, d, "deleted_artifacts", "artifact_id", rows)
	}
	return nil
}

// prepareRow sets what the importing server decides: the owner, counts the
// triggers keep, the words search finds a thread by, and a place's dead key.
func prepareRow(t ArchiveTable, cols map[string]Column, r account.Row, owner kernel.OwnerID, now int64) account.Row {
	out := make(account.Row, len(r))
	for k, v := range r {
		if !contains(t.Skip, k) {
			out[k] = v
		}
	}
	// Never take an account id from the archive, even for a local account.
	if t.carriesCredit() && out[otherAuthor] == true {
		delete(out, otherAuthor)
		out["author_id"] = string(library.AnonymousAuthor)
	}
	if _, ok := cols["owner_id"]; ok {
		out["owner_id"] = string(owner)
	}
	for _, c := range t.Zero {
		out[c] = int64(0)
	}
	if t.Name == "threads" {
		title, _ := out["title"].(string)
		blocks, _ := out["block_names"].(string)
		out["title_words"], out["block_words"] = searchtext.Index(title), searchtext.Index(blocks)
	}
	if t.Place != "" {
		id, _ := out["id"].(string)
		out["key_hash"] = "moved:" + id
		if out[t.Place] == nil {
			out[t.Place] = now
		}
	}
	return out
}

func insertRow(ctx context.Context, in importTarget, t ArchiveTable, cols map[string]Column, r account.Row) error {
	d := in.d
	names := make([]string, 0, len(r))
	for k := range r {
		if _, ok := cols[k]; !ok {
			return kernel.Invalid("the export has a column %s.%s this server doesn't know", t.Name, k).WithFix("upgrade this server first")
		}
		names = append(names, k)
	}
	sort.Strings(names)
	marks := make([]string, len(names))
	args := make([]any, len(names))
	for i, n := range names {
		marks[i] = placeholder(d, i+1)
		v, err := importValue(d, r[n], cols[n].Bool)
		if err != nil {
			return kernel.Invalid("the export is damaged: %s.%s: %v", t.Name, n, err)
		}
		args[i] = v
	}
	q := "INSERT INTO " + t.Name + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(marks, ", ") + ") ON CONFLICT " + onConflict(t) //nolint:gosec // table and column names come from the fixed archive table list; values are bound
	res, err := in.tx.ExecContext(ctx, q, args...)
	if err != nil {
		return kernel.Invalid("the export doesn't fit this server: %s: %v", t.Name, err)
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return checkNotOthers(ctx, in, t.Name, cols, text(r, "id"))
}

// checkNotOthers refuses an import whose row wasn't written because another
// account got its id since checkIDsFree looked.
func checkNotOthers(ctx context.Context, in importTarget, table string, cols map[string]Column, id string) error {
	_, hasID := cols["id"]
	_, hasOwner := cols["owner_id"]
	if !hasID || !hasOwner {
		return nil
	}
	var others int64
	q := "SELECT COUNT(*) FROM " + table + " WHERE id = " + placeholder(in.d, 1) + " AND owner_id <> " + placeholder(in.d, 2)
	if err := in.tx.QueryRowContext(ctx, q, id, string(in.owner)).Scan(&others); err != nil {
		return kernel.Internal(err, "import %s", table)
	}
	if others != 0 {
		return errIDsTaken()
	}
	return nil
}

// onConflict is what an import does with a row the account has already. A file
// record it has is held until the import ends, so a purge can't forget it
// before the import's use of it shows.
func onConflict(t ArchiveTable) string {
	if t.Name == "files" {
		return "(owner_id, sha256) DO UPDATE SET size = files.size"
	}
	return "DO NOTHING"
}

// importValue turns a decoded JSON value into what the engine stores.
func importValue(d Dialect, v any, isBool bool) (any, error) {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return nil, fmt.Errorf("%s is not a whole number", x)
		}
		if isBool {
			return boolValue(d, n != 0), nil
		}
		return n, nil
	case bool:
		if !isBool {
			return nil, fmt.Errorf("unexpected true or false")
		}
		return boolValue(d, x), nil
	case string, nil, int64:
		return x, nil
	}
	return nil, fmt.Errorf("unexpected value %T", v)
}

func boolValue(d Dialect, b bool) any {
	if d == Postgres {
		return b
	}
	if b {
		return int64(1)
	}
	return int64(0)
}

// checkIDsFree refuses rows whose ids exist on this server already: the
// same export imported twice, or into the server it came from. Ids are
// primary keys, so an id another account holds can't be taken either. Every
// case gets the same answer with no count or table, so an import can't be
// used to learn how much another account holds.
func checkIDsFree(ctx context.Context, tx *sql.Tx, d Dialect, table string, rows []account.Row) error {
	return checkIDs(ctx, tx, d, table, "id", rows)
}

// checkIDs refuses rows whose id is in table's column. A deleted artifact
// keeps its id until it is removed for good: it can be brought back.
func checkIDs(ctx context.Context, tx *sql.Tx, d Dialect, table, column string, rows []account.Row) error {
	for start := 0; start < len(rows); start += importChunk {
		end := min(start+importChunk, len(rows))
		marks := make([]string, 0, end-start)
		args := make([]any, 0, end-start)
		for _, r := range rows[start:end] {
			id, _ := r["id"].(string)
			args = append(args, id)
			marks = append(marks, placeholder(d, len(args)))
		}
		var taken int64
		q := "SELECT CASE WHEN EXISTS (SELECT 1 FROM " + table + " WHERE " + column + " IN (" + strings.Join(marks, ", ") + ")) THEN 1 ELSE 0 END"
		if err := tx.QueryRowContext(ctx, q, args...).Scan(&taken); err != nil {
			return kernel.Internal(err, "import %s", table)
		}
		if taken != 0 {
			return errIDsTaken()
		}
	}
	return nil
}

func errIDsTaken() error {
	return kernel.Conflict("this export can't be imported here: what it holds is already on this server").
		WithFix("an export can be imported once per server")
}
