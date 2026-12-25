package account

import (
	"encoding/json"
	"net/url"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// OriginsTable is the export's record of which artifacts were opened from a
// file, and from whom: rows of artifact_id and origin, a library.FileOrigin as
// JSON. The server keeps them among its settings, not in a table of that name.
const OriginsTable = "file_origins"

// maxOriginText bounds each text of an origin, above what a file may hold.
const maxOriginText = 300

// checkOrigins holds each origin to what opening a file stores: names on one
// line, and a web address as the source, which apps show as a link. What
// doesn't fit is cut or left out: the account moves all the same.
func checkOrigins(tables []Table) error {
	for _, r := range rowsOf(tables, OriginsTable) {
		id, _ := r["artifact_id"].(string)
		raw, _ := r["origin"].(string)
		var o library.FileOrigin
		if id == "" || len(r) != 2 || json.Unmarshal([]byte(raw), &o) != nil {
			return kernel.Invalid("the export is damaged: where an artifact came from cannot be read").
				WithFix("export it again from the server it came from")
		}
		o.Sender = kernel.ClipChars(kernel.CleanName(o.Sender), maxOriginText)
		o.Fingerprint = kernel.ClipChars(kernel.CleanName(o.Fingerprint), maxOriginText)
		o.Title = kernel.ClipChars(o.Title, maxOriginText)
		if !linkFits(o) {
			o.Source, o.ArtifactID = "", ""
		}
		b, err := json.Marshal(o)
		if err != nil {
			return kernel.Internal(err, "encode origin")
		}
		r["origin"] = string(b)
	}
	return nil
}

// linkFits reports whether the original an origin links to can be one.
func linkFits(o library.FileOrigin) bool {
	if utf8.RuneCountInString(o.Source) > maxOriginText || utf8.RuneCountInString(o.ArtifactID) > maxOriginText {
		return false
	}
	u, err := url.Parse(o.Source)
	return err == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http")
}
