// The pictures of an answer, given to an MCP agent as pictures: it may have no
// other way to look at a file.

package mcptools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const (
	// MaxPictures is the most pictures one tool result holds: each costs the
	// model about as much as a page of text.
	MaxPictures = 4
	// maxTried is how many pictures are read at most when some can't be shown.
	maxTried = 2 * MaxPictures
	// picturesTime is how long the pictures of one result may take: with the
	// longest wait before it, a call still ends before clients give up on it.
	picturesTime = 10 * time.Second
)

const picturesHelp = " Pictures your human sent come with the result, at most 4; other files as links or paths."

// Ready is called with what a tool is about to return, before its answers are
// marked as picked up: making their pictures takes time, and an agent that
// hangs up meanwhile has not got them.
type Ready func(ctx context.Context, out any)

// addSeen is add for a tool whose result may have files your human sent.
func addSeen[In any](s *mcp.Server, b Backend, name, description string, fn func(context.Context, In, Ready) (any, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		p := pictures{b: b, made: map[media.FileRef]picture{}}
		out, err := fn(ctx, in, func(ctx context.Context, out any) { p.follow(ctx, picturesIn(out)) })
		if err != nil {
			return Result(nil, err), nil, nil
		}
		return p.result(ctx, out), nil, nil
	})
}

// pictures are those of one tool call, each made once.
type pictures struct {
	b    Backend
	made map[media.FileRef]picture
}

type picture struct {
	data        []byte
	contentType string
	err         error
}

func (p *pictures) of(ctx context.Context, f spec.ResponseFile) picture {
	got, ok := p.made[f.FileRef]
	if !ok {
		got.data, got.contentType, got.err = p.b.Picture(ctx, f)
		p.made[f.FileRef] = got
	}
	return got
}

// result is the result for out: its JSON first, as without pictures, then the
// first pictures in the order the JSON lists them.
func (p *pictures) result(ctx context.Context, out any) *mcp.CallToolResult {
	all := picturesIn(out)
	if len(all) == 0 {
		return Result(out, nil)
	}
	if o, ok := out.(spec.PostAnswers); ok && o.Status == spec.AnswersOpen {
		return Result(withStep(out, "Its pictures come once every question is answered; the files tool gives those of one answer now."), nil)
	}
	contents, shown := p.follow(ctx, all)
	res := Result(withStep(out, sayingSeen(shown, len(contents), len(all))), nil)
	res.Content = append(res.Content, contents...)
	return res
}

// follow are the contents that go after the JSON, and how many of them are
// pictures. One that can't be read leaves a line of text in its place, so that
// the order still says which is which.
func (p *pictures) follow(ctx context.Context, all []spec.ResponseFile) (contents []mcp.Content, shown int) {
	ctx, cancel := context.WithTimeout(ctx, picturesTime)
	defer cancel()
	for i, f := range all[:min(len(all), maxTried)] {
		if shown == MaxPictures {
			break
		}
		got := p.of(ctx, f)
		if got.err != nil {
			contents = append(contents, &mcp.TextContent{Text: fmt.Sprintf("Picture %d can't be shown here; open its url or path.", i+1)})
			continue
		}
		contents = append(contents, &mcp.ImageContent{Data: got.data, MIMEType: got.contentType})
		shown++
	}
	return contents, shown
}

// picturesIn are the pictures among the files of a tool's result, in order.
func picturesIn(out any) []spec.ResponseFile {
	var pictures []spec.ResponseFile
	take := func(files []spec.ResponseFile) {
		for _, f := range files {
			if media.KindOf(f.Type) == media.KindImage {
				pictures = append(pictures, f)
			}
		}
	}
	switch o := out.(type) {
	case spec.ResponsesOutput:
		for _, it := range o.Items {
			take(it.Files)
		}
	case spec.WaitOutput:
		if o.Answer != nil {
			take(o.Answer.Files)
		}
	case spec.PostAnswers:
		for _, it := range o.Items {
			if it.Answer != nil {
				take(it.Answer.Files)
			}
		}
	case spec.ReplyFiles:
		take(o.Files)
	}
	return pictures
}

// sayingSeen says which pictures follow: shown of all, after tried were read.
func sayingSeen(shown, tried, all int) string {
	say := "The picture follows."
	switch {
	case shown == 0:
		return "No picture can be shown here; open them by url or path."
	case shown < tried:
		say = fmt.Sprintf("%d of %d pictures follow, in the order listed, with a line in place of each that can't be shown.", shown, all)
	case tried < all:
		say = fmt.Sprintf("The first %d of %d pictures follow, in the order listed.", shown, all)
	case all > 1:
		say = fmt.Sprintf("The %d pictures follow, in the order listed.", all)
	}
	if tried < all {
		say += " Get the others with the files tool, one answer at a time, or open them by url or path."
	}
	return say
}

// withStep is out with say added to its next step.
func withStep(out any, say string) any {
	add := func(step *string) { *step = strings.TrimSpace(*step + " " + say) }
	switch o := out.(type) {
	case spec.ResponsesOutput:
		add(&o.NextStep)
		return o
	case spec.WaitOutput:
		add(&o.NextStep)
		return o
	case spec.PostAnswers:
		add(&o.NextStep)
		return o
	case spec.ReplyFiles:
		add(&o.NextStep)
		return o
	}
	return out
}
