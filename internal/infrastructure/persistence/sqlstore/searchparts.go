// What search inside the content indexes: the places of an artifact where
// text is, each as the words searchtext makes of it. Nothing here reads or
// writes the database (searchindex.go does).

package sqlstore

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MaxPartWords is the most bytes of words one index row holds; a longer
// place continues in the next row. Far under what one Postgres search
// document may hold.
const MaxPartWords = 30000

// SearchPart is one index row to be: a place and its words.
type SearchPart struct {
	Kind      string
	Ref       string // the post, question or reply
	PageID    string
	PageTitle string
	Pos       int
	Words     string
}

// place is a part before its text became words.
type place struct {
	pageID, pageTitle string
	text              []string
}

// PostParts are the places of a version: its summary (a canvas's whole
// text), then each filled template, page by page when it has pages. A post
// that is only a question counts as a question.
func PostParts(p *library.Post) []SearchPart {
	kind := librarydomain.FoundText
	if p.Question {
		kind = librarydomain.FoundQuestion
	}
	places := []place{{text: []string{p.Summary}}}
	for _, a := range p.Attachments {
		places = append(places, attachmentPlaces(a)...)
	}
	return parts(kind, p.ID, places)
}

// QuestionParts are what a question shows: its heading, text and choices,
// what it proposes, and why the agent recommends what it does.
func QuestionParts(q *library.Question) []SearchPart {
	text := append([]string{q.Detail.Group, q.Text}, q.Choices...)
	return parts(librarydomain.FoundQuestion, q.ID, []place{{text: append(text, q.Detail.Proposal, q.Detail.Reason)}})
}

// ReplyParts are what the owner wrote in a reply.
func ReplyParts(r *library.Reply) []SearchPart {
	return parts(librarydomain.FoundAnswer, r.ID, []place{{text: []string{r.Choice, r.Text, r.Note}}})
}

// AgentReplyParts are the agent's reply to what the owner wrote.
func AgentReplyParts(replyID, text string) []SearchPart {
	return parts(librarydomain.FoundReply, replyID, []place{{text: []string{text}}})
}

// parts turns places into rows, numbered in order; a place with no word has
// none, and a long one is cut into several.
func parts(kind, ref string, places []place) []SearchPart {
	var out []SearchPart
	for _, pl := range places {
		for _, words := range cut(searchtext.Index(strings.Join(pl.text, " ")), MaxPartWords) {
			out = append(out, SearchPart{Kind: kind, Ref: ref, PageID: pl.pageID, PageTitle: pl.pageTitle, Pos: len(out), Words: words})
		}
	}
	return out
}

// cut splits words at spaces into pieces of at most limit bytes. No word is
// longer than a piece (searchtext.MaxWordRunes).
func cut(words string, limit int) []string {
	var out []string
	for len(words) > limit {
		at := strings.LastIndexByte(words[:limit+1], ' ')
		if at <= 0 {
			break
		}
		out = append(out, words[:at])
		words = words[at+1:]
	}
	if words != "" {
		out = append(out, words)
	}
	return out
}

// attachmentPlaces are the places of one filled template. A plain file has
// none: its bytes are not in the database. Data that is not what a template
// stores is taken as one place, or as nothing when it is no JSON.
func attachmentPlaces(a library.Attachment) []place {
	if a.Template == "" || len(a.Data) == 0 {
		return nil
	}
	var data map[string]any
	dec := json.NewDecoder(bytes.NewReader(a.Data))
	dec.UseNumber() // a number is indexed as it is written
	if dec.Decode(&data) != nil {
		return nil
	}
	if pages, ok := data["$pages"].([]any); ok {
		return writtenPages(pages)
	}
	return slotPlaces(data, a.View)
}

// writtenPages are the pages an agent wrote directly: each with its title,
// group, and its blocks' labels and words.
func writtenPages(pages []any) []place {
	out := make([]place, 0, len(pages))
	for _, x := range pages {
		pg, ok := x.(map[string]any)
		if !ok {
			continue
		}
		pl := place{pageID: str(pg["id"]), pageTitle: str(pg["title"])}
		pl.text = append(pl.text, pl.pageTitle, str(pg["group"]))
		blocks, _ := pg["blocks"].([]any)
		for _, b := range blocks {
			if block, ok := b.(map[string]any); ok {
				pl.text = append(pl.text, str(block["label"]))
				pl.text = blockText(template.Block(str(block["block"])), block["value"], pl.text)
			}
		}
		out = append(out, pl)
	}
	return out
}

// slotPlaces are the places of a template's data. The stored view says which
// block each slot is and, for a saved template with pages, which slots are on
// which page. Slots on no page come last, as a place without a page.
func slotPlaces(data map[string]any, view json.RawMessage) []place {
	var v struct {
		Slots []struct {
			Name  string         `json:"name"`
			Block template.Block `json:"block"`
		} `json:"slots"`
		Pages []struct {
			ID    string   `json:"id"`
			Title string   `json:"title"`
			Group string   `json:"group"`
			Slots []string `json:"slots"`
		} `json:"pages"`
	}
	_ = json.Unmarshal(view, &v) // without a view, no page and no block is known
	blocks := make(map[string]template.Block, len(v.Slots))
	for _, s := range v.Slots {
		blocks[s.Name] = s.Block
	}
	rest := make(map[string]any, len(data))
	names := make([]string, 0, len(data))
	for k, x := range data {
		rest[k] = x
		names = append(names, k)
	}
	sort.Strings(names)
	take := func(slots []string, text []string) []string {
		for _, slot := range slots {
			if x, ok := rest[slot]; ok {
				text = blockText(blocks[slot], x, text)
				delete(rest, slot)
			}
		}
		return text
	}
	out := make([]place, 0, len(v.Pages)+1)
	for _, pg := range v.Pages {
		out = append(out, place{pageID: pg.ID, pageTitle: pg.Title, text: take(pg.Slots, []string{pg.Title, pg.Group})})
	}
	return append(out, place{text: take(names, nil)})
}

// texts adds every string in a JSON value to out, in a fixed order. Keys are
// names, not content, and a file reference holds no text.
func texts(v any, out []string) []string {
	switch x := v.(type) {
	case string:
		out = append(out, x)
	case []any:
		for _, e := range x {
			out = texts(e, out)
		}
	case map[string]any:
		if isFile(x) {
			return out
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = texts(x[k], out)
		}
	}
	return out
}

// isFile says whether an object is a stored file reference (media.FileRef).
func isFile(m map[string]any) bool {
	return str(m["sha256"]) != "" && str(m["name"]) != "" && str(m["type"]) != ""
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
