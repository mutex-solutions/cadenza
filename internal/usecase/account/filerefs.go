// The stored files the rows of an export point to, for finding those it lacks.

package account

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// rowFiles are the files one row of an export's table points to, previews
// included: only their hash and a name to list them by.
func rowFiles(table string, r Row) []media.FileRef {
	col := func(name string) []byte {
		s, _ := r[name].(string)
		return []byte(s)
	}
	var refs []media.FileRef
	switch table {
	case "artifact_files":
		refs = []media.FileRef{{SHA256: string(col("sha256"))}}
	case "attachments":
		var f media.FileRef
		if json.Unmarshal(col("file"), &f) == nil {
			refs = append(refs, f)
		}
		refs = append(refs, template.ViewFiles(col("view"))...)
		refs = append(refs, template.DataFiles(col("view"), col("data"))...)
	case "drafts", "replies":
		if json.Unmarshal(col("files"), &refs) != nil {
			return nil
		}
	}
	var out []media.FileRef
	for _, f := range refs {
		if media.ValidSHA256(f.SHA256) {
			out = append(out, media.FileRef{SHA256: f.SHA256, Name: f.Name})
		}
		if media.ValidSHA256(f.PreviewSHA256) {
			out = append(out, media.FileRef{SHA256: f.PreviewSHA256, Name: "preview of " + f.Name})
		}
	}
	return out
}
