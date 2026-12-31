package sqlstore

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxBlockNames caps a thread's block names, which search reads: past it a
// thread keeps the names it has. It holds the longest titles 64 pages can
// have, with room for those that later versions change.
const MaxBlockNames = 64 << 10

// AttachmentNames is what one attachment adds to its thread's block names:
// its template, the template's slot names (the keys of its data, in order),
// the title of the template, the titles of its pages and its file's name. Pages laid out with no
// template add "pages", their titles and their parts' names. Migration 4
// back-fills the same in SQL for the posts from before pages.
func AttachmentNames(a library.Attachment) string {
	var view struct {
		Pages []template.Page `json:"pages"`
	}
	_ = json.Unmarshal(a.View, &view) // a view that can't be read has no pages
	parts := []string{a.Template}
	if a.Template == template.LayoutName {
		parts[0] = "pages"
	} else if a.Template != "" { // other data has names nobody chose
		parts = append(parts, objectKeys(a.Data)...)
	}
	parts = append(parts, template.ViewTitle(a.View))
	for _, p := range view.Pages {
		parts = append(parts, p.Title)
	}
	if a.Template == template.LayoutName {
		for _, p := range view.Pages {
			parts = append(parts, p.Slots...)
		}
	}
	if a.File != nil {
		parts = append(parts, a.File.Name)
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// objectKeys lists a JSON object's top-level keys in order; anything else,
// valid or not, has none.
func objectKeys(data []byte) []string {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var keys []string
	for dec.More() {
		t, err := dec.Token()
		k, ok := t.(string)
		if err != nil || !ok {
			return keys
		}
		keys = append(keys, k)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return keys
		}
	}
	return keys
}

// MergeBlockNames adds the words of each set that current does not hold yet,
// in order, and reports whether anything was added. A new version of many
// pages adds only the words that are new in it.
func MergeBlockNames(current string, sets []string) (string, bool) {
	held := map[string]bool{}
	for _, w := range strings.Fields(current) {
		held[w] = true
	}
	var b strings.Builder
	b.WriteString(current)
	for _, w := range strings.Fields(strings.Join(sets, " ")) {
		if held[w] {
			continue
		}
		if b.Len()+1+len(w) > MaxBlockNames {
			break
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
		held[w] = true
	}
	return b.String(), b.Len() != len(current)
}
