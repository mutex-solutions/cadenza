// The stored files the rows of an export point to, for finding those it lacks.

package account

import (
	"encoding/json"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// cleanRowFiles lists the hashes and names an account row points to, including
// previews. Account moves bypass the usual conversion to posts, so fold old
// file names here, both when writing a ZIP and when reading one.
func cleanRowFiles(table string, r Row) []media.FileRef {
	col := func(name string) []byte {
		s, _ := r[name].(string)
		return []byte(s)
	}
	var refs []media.FileRef
	switch table {
	case "files":
		if name, ok := r["name"].(string); ok {
			r["name"] = media.StoredName(name)
		}
	case "artifact_files":
		refs = []media.FileRef{{SHA256: string(col("sha256"))}}
	case "attachments":
		var f media.FileRef
		if json.Unmarshal(col("file"), &f) == nil {
			refs = append(refs, f)
		}
		refs = append(refs, template.ViewFiles(col("view"))...)
		refs = append(refs, template.DataFiles(col("view"), col("data"))...)
		cleanColumns(r, refs, "file", "data", "view")
	case "drafts", "replies":
		if json.Unmarshal(col("files"), &refs) != nil {
			return nil
		}
		cleanColumns(r, refs, "files")
	}
	var out []media.FileRef
	for _, f := range refs {
		f.Name = media.StoredName(f.Name)
		if media.ValidSHA256(f.SHA256) {
			out = append(out, media.FileRef{SHA256: f.SHA256, Name: f.Name})
		}
		if media.ValidSHA256(f.PreviewSHA256) {
			out = append(out, media.FileRef{SHA256: f.PreviewSHA256, Name: "preview of " + f.Name})
		}
	}
	return out
}

func cleanColumns(r Row, refs []media.FileRef, columns ...string) {
	if !slices.ContainsFunc(refs, func(f media.FileRef) bool { return !kernel.OneCleanLine(f.Name) }) {
		return
	}
	for _, column := range columns {
		if raw, ok := r[column].(string); ok && raw != "" {
			r[column] = string(media.StoredNamesJSON([]byte(raw), refs))
		}
	}
}
