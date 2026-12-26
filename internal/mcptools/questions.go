package mcptools

// Questions sent with a post, as an agent writes them.

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// takeQuestions moves questions written into the data, under "$questions" as
// a data file has them, to Questions, so the rest is the post's content.
func (a *ShowArgs) takeQuestions() error {
	raw, ok := a.Data["$questions"]
	if !ok {
		return nil
	}
	if len(a.Questions) > 0 {
		return kernel.Invalid(`questions come from "questions" or from "$questions" in data, not both`).WithFix("keep one of the two")
	}
	b, err := json.Marshal(raw)
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		err = dec.Decode(&a.Questions)
	}
	if n := PlainQuestion(b); n > 0 {
		return plainQuestion(`"$questions"`, n)
	}
	if err != nil {
		return kernel.Invalid(`"$questions" is not a list of questions: %v`, err).WithFix(`pass "questions": [{"text": "…"}]`)
	}
	delete(a.Data, "$questions")
	return nil
}

// PlainQuestion is the number of the first question in a JSON list that is
// text instead of an object, 0 for none.
func PlainQuestion(list json.RawMessage) int {
	var items []any
	if json.Unmarshal(list, &items) != nil {
		return 0
	}
	return 1 + slices.IndexFunc(items, func(v any) bool { _, text := v.(string); return text })
}

// plainQuestion refuses question n of from, which is text.
func plainQuestion(from string, n int) error {
	return kernel.Invalid("%s: question %d is plain text", from, n).WithFix(`write each question as {"text": "…"}`)
}

// plainQuestionIn is PlainQuestion for the questions of a tool call.
func plainQuestionIn(req mcp.Request) int {
	var in struct {
		Questions json.RawMessage `json:"questions"`
	}
	if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); !ok || json.Unmarshal(p.Arguments, &in) != nil {
		return 0
	}
	return PlainQuestion(in.Questions)
}

// RedactQuestions hides secret-looking text in questions sent with a post.
func RedactQuestions(qs []spec.PostQuestion) []spec.PostQuestion {
	out := make([]spec.PostQuestion, len(qs))
	for i, q := range qs {
		q.Text, q.Reason, q.Proposal, q.Group = media.Redact(q.Text), media.Redact(q.Reason), media.Redact(q.Proposal), media.Redact(q.Group)
		q.Choices, q.Recommend = media.RedactAll(q.Choices), media.Redact(q.Recommend)
		out[i] = q
	}
	return out
}
