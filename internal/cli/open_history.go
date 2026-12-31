// Older servers send every post. Decode one at a time, keeping only what
// the CLI and local MCP show: the latest version and any final question.

package cli

import (
	"encoding/json"
	"io"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

type artifactRead struct {
	spec.ArtifactContent
	canEdit *bool
}

func (out *artifactRead) read(body io.Reader) bool {
	limited := &io.LimitedReader{R: body, N: maxAnswerBytes}
	dec := json.NewDecoder(limited)
	if !delimiter(dec, '{') {
		return false
	}
	var result artifactRead
	fields := map[string]any{
		"artifact": &result.Artifact, "version": &result.Version, "can_edit": &result.canEdit, "can_save_note": &result.CanSaveNote,
		"archived":  &result.Archived,
		"decisions": &result.Decisions, "decisions_before": &result.DecisionsBefore,
	}
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return false
		}
		if key == "posts" {
			if !result.readPosts(dec, limited) {
				return false
			}
			continue
		}
		target := fields[key]
		if target == nil {
			target = new(json.RawMessage)
		}
		if dec.Decode(target) != nil {
			return false
		}
	}
	if !delimiter(dec, '}') || dec.Decode(new(json.RawMessage)) != io.EOF || limited.N == 0 {
		return false
	}
	result.CanEdit = result.canEdit != nil && *result.canEdit
	*out = result
	return true
}

func (out *artifactRead) readPosts(dec *json.Decoder, limited *io.LimitedReader) bool {
	start, err := dec.Token()
	if err != nil || start != nil && start != json.Delim('[') {
		return false
	}
	out.Posts = nil
	if start == nil {
		return true
	}
	for dec.More() {
		before := dec.InputOffset()
		var post spec.PostView
		if dec.Decode(&post) != nil {
			return false
		}
		// Return the bytes of each complete post to the read allowance.
		limited.N += dec.InputOffset() - before
		if !post.QuestionOnly {
			out.Posts = []spec.PostView{post}
		} else if n := len(out.Posts); n > 0 && out.Posts[n-1].QuestionOnly {
			out.Posts[n-1] = post
		} else {
			out.Posts = append(out.Posts, post)
		}
	}
	return delimiter(dec, ']')
}

func delimiter(dec *json.Decoder, want json.Delim) bool {
	token, err := dec.Token()
	return err == nil && token == want
}
