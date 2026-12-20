package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// expand turns each artifact with repeat into that many, numbered: {n} in
// the title becomes 1, 2, …, and the keys get -1, -2, ….
func expand(arts []Artifact) []Artifact {
	var out []Artifact
	for _, a := range arts {
		if a.Repeat <= 1 {
			a.Title = strings.ReplaceAll(a.Title, "{n}", "1")
			out = append(out, a)
			continue
		}
		for i := 1; i <= a.Repeat; i++ {
			c := a
			c.Key = a.Key + "-" + strconv.Itoa(i)
			c.Title = strings.ReplaceAll(a.Title, "{n}", strconv.Itoa(i))
			c.Repeat = 0
			out = append(out, c)
		}
	}
	return out
}

// exampleData is a template's example with its file paths swapped for
// generated files of the same name.
func exampleData(info spec.TemplateInfo) (json.RawMessage, error) {
	var v any
	if err := json.Unmarshal(info.Example, &v); err != nil {
		return nil, fmt.Errorf("template %s example: %w", info.Name, err)
	}
	v = walkFiles(v, func(p string) string {
		name := path.Base(p)
		switch path.Ext(name) {
		case ".png", ".jpg", ".pdf", ".mp4", ".html", ".csv", ".txt":
			return name
		}
		return strings.TrimSuffix(name, path.Ext(name)) + ".png"
	})
	return json.Marshal(v)
}

type postOut struct {
	Thread   string `json:"thread"`
	Post     string `json:"post"`
	Question string `json:"question"`
}

// postArtifacts posts every agent artifact, oldest first, as its session.
func (s *seeder) postArtifacts(ctx context.Context) error {
	examples := map[string]json.RawMessage{}
	for _, a := range expand(s.world.Artifacts) {
		if err := s.postArtifact(ctx, a, examples); err != nil {
			return fmt.Errorf("artifact %s (%s): %w", a.Key, a.Title, err)
		}
	}
	return nil
}

func (s *seeder) postArtifact(ctx context.Context, a Artifact, examples map[string]json.RawMessage) error {
	sess := s.sessions[a.Session]
	m := s.machines[sess.Machine]
	var out postOut
	for i, r := range a.Rounds {
		data, err := s.roundData(ctx, a.Template, r, examples)
		if err != nil {
			return err
		}
		local, names, err := localFiles(data)
		if err != nil {
			return err
		}
		if err := m.writeFiles(sess, append(names, r.Files...)); err != nil {
			return err
		}
		last := i == len(a.Rounds)-1
		if err := m.agent(ctx, sess, &out, postArgs(a, i, out.Thread, string(local), last && a.Review != nil && a.Review.Text == "")...); err != nil {
			return err
		}
		if r.Note != "" {
			if err := s.owner.do(ctx, request{"POST", "/replies", spec.ReplyInput{PostID: out.Post, Kind: spec.ReplyNote, Text: r.Note}}, nil); err != nil {
				return err
			}
		}
	}
	s.result.Artifacts[a.Key] = out.Thread
	s.posts[a.Key] = out.Post
	if err := s.questions(ctx, a, m, out); err != nil {
		return err
	}
	return s.finishArtifact(ctx, a, m, out)
}

// roundData is the round's data, or the template's example when it has none.
func (s *seeder) roundData(ctx context.Context, tpl string, r Round, examples map[string]json.RawMessage) (json.RawMessage, error) {
	if tpl == "" || len(r.Data) > 0 {
		return r.Data, nil
	}
	if ex, ok := examples[tpl]; ok {
		return ex, nil
	}
	var info spec.TemplateInfo
	if err := s.owner.do(ctx, request{"GET", "/templates/" + tpl, nil}, &info); err != nil {
		return nil, err
	}
	ex, err := exampleData(info)
	examples[tpl] = ex
	return ex, err
}

// questions asks the artifact's question and its review, and answers them as the world says.
func (s *seeder) questions(ctx context.Context, a Artifact, m *machine, out postOut) error {
	sess := s.sessions[a.Session]
	// A post's own question is its review, unless the options template asked
	// it (plan and some others ask for a review by default).
	review, own := "", out.Question
	if own != "" && a.Template != "options" {
		review, own = own, ""
	}
	if a.Review != nil && a.Review.Text != "" {
		var asked spec.AskOutput
		if err := m.agent(ctx, sess, &asked, "ask", a.Review.Text, "--review", "--thread", out.Thread, "--about", out.Post); err != nil {
			return err
		}
		review = asked.QuestionID
	}
	if review != "" {
		s.result.Questions[a.Key+".review"] = review
		if a.Review != nil && a.Review.Verdict != "" {
			in := spec.AnswerInput{Verdict: a.Review.Verdict, PostID: out.Post, Text: a.Review.Note}
			if err := s.owner.do(ctx, request{"POST", "/questions/" + review + "/answer", in}, nil); err != nil {
				return err
			}
		}
	}
	if a.Ask == nil {
		return nil
	}
	if own == "" {
		var asked spec.AskOutput
		if err := m.agent(ctx, sess, &asked, askArgs(*a.Ask, out.Thread, out.Post)...); err != nil {
			return err
		}
		own = asked.QuestionID
	}
	s.result.Questions[a.Key] = own
	if ans := a.Ask.Answer; ans != nil {
		in := spec.AnswerInput{Choice: ans.Choice, Text: ans.Text}
		return s.owner.do(ctx, request{"POST", "/questions/" + own + "/answer", in}, nil)
	}
	return nil
}

// finishArtifact: the owner's comments, then done, approved or archived, the star and read.
func (s *seeder) finishArtifact(ctx context.Context, a Artifact, m *machine, out postOut) error {
	for _, c := range a.Comments {
		in := spec.ReplyInput{PostID: out.Post, Kind: spec.ReplyComment, Text: c, Spot: &spec.Spot{Attachment: 0}}
		if err := s.owner.do(ctx, request{"POST", "/replies", in}, nil); err != nil {
			return err
		}
	}
	switch a.State {
	case "done":
		if err := m.agent(ctx, s.sessions[a.Session], nil, "done", "--thread", out.Thread, "--summary", "Ready for your review"); err != nil {
			return err
		}
	case "approved":
		if err := s.owner.do(ctx, request{"POST", "/threads/" + out.Thread + "/status", spec.ThreadStatusInput{Status: "approved", PostID: out.Post}}, nil); err != nil {
			return err
		}
	case "archived":
		if err := s.owner.do(ctx, request{"POST", "/threads/" + out.Thread + "/status", spec.ThreadStatusInput{Status: "archived"}}, nil); err != nil {
			return err
		}
	}
	return s.markArtifact(ctx, out.Thread, a.Star, a.Read)
}

// markArtifact stars an artifact and marks it read.
func (s *seeder) markArtifact(ctx context.Context, id string, star, read bool) error {
	if star {
		if err := s.owner.do(ctx, request{"POST", "/artifacts/" + id + "/star", nil}, nil); err != nil {
			return err
		}
	}
	if read {
		return s.owner.do(ctx, request{"POST", "/threads/" + id + "/read", nil}, nil)
	}
	return nil
}
