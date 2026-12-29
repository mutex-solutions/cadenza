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

// sideHashes are the fields of a reference that name another file by its hash
// alone; it stays without them.
var sideHashes = []string{"preview_sha256", "svg", "svg_dark", "png"}

// lacking are the hashes an account row points to and the export doesn't
// bring, those of nested pictures included.
func lacking(table string, r Row, brought map[string]bool) []string {
	var out []string
	see := func(f media.FileRef) {
		for _, h := range f.Hashes() {
			if media.ValidSHA256(h) && !brought[h] {
				out = append(out, h)
			}
		}
	}
	col := func(name string) []byte {
		s, _ := r[name].(string)
		return []byte(s)
	}
	switch table {
	case "artifact_files":
		see(media.FileRef{SHA256: string(col("sha256"))})
	case "attachments":
		var f media.FileRef
		if json.Unmarshal(col("file"), &f) == nil {
			see(f)
		}
		template.EachFile(col("view"), col("data"), see)
	case "drafts", "replies":
		var refs []media.FileRef
		if json.Unmarshal(col("files"), &refs) == nil {
			for _, f := range refs {
				see(f)
			}
		}
	}
	return out
}

// checkFiles refuses an export of which a row still points to a file it
// doesn't bring, once those references were left out and every view was made
// again. Only a reference written to be read in two ways does.
func checkFiles(tables []Table, brought map[string]bool) error {
	for _, t := range tables {
		for i, r := range t.Rows {
			if len(lacking(t.Name, r, brought)) > 0 {
				return kernel.Invalid("the export is damaged: %s row %d points to a file it does not bring", t.Name, i+1).
					WithFix("export it again from the server it came from")
			}
		}
	}
	return nil
}

// broughtFiles are the hashes of the files an export brings.
func broughtFiles(tables []Table) map[string]bool {
	out := map[string]bool{}
	for _, r := range rowsOf(tables, "files") {
		if sha, _ := r["sha256"].(string); sha != "" {
			out[sha] = true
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
