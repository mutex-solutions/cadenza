package account

import (
	"bytes"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/jsonlist"
)

// listColumns are the columns that hold lists as JSON text, by table.
var listColumns = map[string][]string{
	"attachments": {"file", "data", "view"},
	"drafts":      {"files"},
	"replies":     {"files"},
	"questions":   {"choices", "details"},
}

// checkLists counts the lists in each row's JSON text before any is decoded.
func checkLists(table string, rows []Row) error {
	for i, r := range rows {
		for _, column := range listColumns[table] {
			text, _ := r[column].(string)
			if jsonlist.Check([]byte(text)) != nil {
				return kernel.Invalid("the export is damaged: %s row %d has too many lists, objects or values", table, i+1).
					WithFix("export it again from the server it came from")
			}
		}
	}
	return nil
}

// countValues is an upper bound on the values a JSON line decodes to: one
// per separator or opening bracket, plus one.
func countValues(line []byte) int {
	return bytes.Count(line, []byte{','}) + bytes.Count(line, []byte{':'}) + bytes.Count(line, []byte{'['}) +
		bytes.Count(line, []byte{'{'}) + 1
}
