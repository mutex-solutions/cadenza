// Which of an account's files count: those that something of the account still
// needs. This is the only place that says so, for the usage page, the list for
// admins and every refusal.

package sqlstore

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// FileSums are the bytes of an account's files on record.
type FileSums struct {
	// Needed is what an artifact, a draft, a held copy, a template or a block
	// names, also one that is deleted and can still be brought back.
	Needed int64
	// Kept is the rest: stored, and used by nothing.
	Kept int64
	// Texts is what counts beside the files, and Definitions the part of it that
	// is templates and blocks. Only the sums of every account have them.
	Texts, Definitions int64
}

// FileBytes adds up the files of one account, or with owner "" of every one, by
// account. It asks what is stored now, so a file counts from the moment
// something names it and stops when nothing does any more. One statement reads
// it all at one moment: a file that moves from a draft to its artifact is seen
// in one of them.
func FileBytes(ctx context.Context, q Querier, d Dialect, owner string) (map[string]FileSums, error) {
	type file struct{ owner, sha256 string }
	all, loose, named := map[string]int64{}, map[file]int64{}, map[file]bool{}
	sums := map[string]FileSums{}
	query, args := fileBytesSQL(d, owner)
	err := eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
		var kind, of string
		var text sql.RawBytes
		var size int64
		err := rows.Scan(&kind, &of, &text, &size)
		if err != nil {
			return err
		}
		switch kind {
		case "all":
			all[of] = size
		case "texts":
			sum := sums[of]
			sum.Texts = size
			sum.Definitions, err = strconv.ParseInt(string(text), 10, 64)
			sums[of] = sum
			return err
		case "file":
			loose[file{of, string(text)}] = size
		case "text":
			eachNamed(string(text), func(sha string) { named[file{of, sha}] = true })
		}
		return nil
	})
	if err != nil {
		return nil, Fault(err, "add up the files")
	}
	for of, size := range all {
		sum := sums[of]
		sum.Needed = size
		sums[of] = sum
	}
	for f, size := range loose {
		if !named[f] {
			sum := sums[f.owner]
			sum.Needed, sum.Kept = sum.Needed-size, sum.Kept+size
			sums[f.owner] = sum
		}
	}
	return sums, nil
}

// matchInMemory gives the rest of the statement 16 MB to match files in, unless
// the server gives more: with the usual 4 MB many files go through temporary
// files, which wait for a busy disk. Postgres also reads a statement that sets
// something in one process. Several would share memory, of which a container has
// 64 MB unless told otherwise.
const matchInMemory = `set_config('work_mem', CAST(GREATEST(16384, pg_size_bytes(current_setting('work_mem')) / 1024) AS TEXT), true)`

// fileBytesSQL gives the sum of all files on record, each one that no version
// or reply uses, and the texts that can name one of those. Of a draft that is
// its list of files: its body shows only what is on that list. A purge looks at
// the same of drafts, deleted artifacts and copies (FileReferenced, searchCopies).
func fileBytesSQL(d Dialect, owner string) (string, []any) {
	var args []any
	of := func(cond string) string {
		if owner == "" {
			return cond
		}
		args = append(args, owner)
		return cond + ` AND owner_id = ` + placeholder(d, len(args))
	}
	var parts []string
	if d == Postgres {
		parts = append(parts, `SELECT 'memory', '', `+matchInMemory+`, 0`) // the first part runs first
	}
	parts = append(parts,
		`SELECT 'all', owner_id, '', CAST(SUM(size) AS BIGINT) FROM files WHERE `+of(`1 = 1`)+` GROUP BY owner_id`,
		`SELECT 'file', owner_id, sha256, size FROM files WHERE `+
			of(`NOT EXISTS (SELECT 1 FROM artifact_files a WHERE a.owner_id = files.owner_id AND a.sha256 = files.sha256)`))
	for _, text := range [][2]string{{"drafts", "files"}, {"templates", "definition"}, {"blocks", "definition"}} {
		parts = append(parts, `SELECT 'text', owner_id, `+text[1]+`, 0 FROM `+text[0]+` WHERE `+of(`octet_length(`+text[1]+`) >= 64`))
	}
	// These hold whole texts, so those without a file stay in the database.
	for _, text := range [][2]string{{"deleted_artifacts", "snapshot"}, {"copies", "content"}} {
		parts = append(parts, `SELECT 'text', owner_id, `+text[1]+`, 0 FROM `+text[0]+` WHERE `+of(`(`+hasFileKey(d, text[1])+`)`))
	}
	if owner == "" {
		parts = append(parts, `SELECT 'texts', owner_id, CAST(definitions AS TEXT), n FROM (`+TextBytesByAccountSQL(d)+`) AS texts`)
	}
	return strings.Join(parts, ` UNION ALL `), args
}

// hasFileKey is mayName as a plain search for the digits of a key that means
// "sha256" or for an escape, which is quick on long texts.
func hasFileKey(d Dialect, col string) string {
	find := `instr`
	if d == Postgres {
		find = `strpos`
	}
	return find + `(` + col + `, '256') > 0 OR ` + find + `(` + col + `, '\u00') > 0`
}
