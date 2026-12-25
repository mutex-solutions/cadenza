// The pictures of an answer, given to an MCP agent as pictures: it may have no
// other way to look at a file.

package mcptools

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// MaxPictures is the most pictures one tool result holds: each costs the model
// about as much as a page of text.
const MaxPictures = 4

const picturesHelp = " Pictures your human sent come with the result, at most 4; other files as links or paths."

// addSeen is add for a tool whose result may have files your human sent.
func addSeen[In any](s *mcp.Server, b Backend, name, description string, fn func(context.Context, In) (any, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := fn(ctx, in)
		if err != nil {
			return Result(nil, err), nil, nil
		}
		return withPictures(ctx, b, out), nil, nil
	})
}

// withPictures is the result for out: its JSON first, as without pictures, then
// the first pictures in the order the JSON lists them. One that can't be read
// leaves a line of text in its place, so that the order still says which is which.
func withPictures(ctx context.Context, b Backend, out any) *mcp.CallToolResult {
	pictures := picturesIn(out)
	shown := pictures[:min(len(pictures), MaxPictures)]
	if len(shown) == 0 {
		return Result(out, nil)
	}
	res := Result(sayingSeen(out, len(shown), len(pictures)), nil)
	for i, f := range shown {
		data, contentType, err := b.Picture(ctx, f)
		if err != nil {
			res.Content = append(res.Content, &mcp.TextContent{Text: fmt.Sprintf("Picture %d can't be shown here; open its url or path.", i+1)})
			continue
		}
		res.Content = append(res.Content, &mcp.ImageContent{Data: data, MIMEType: contentType})
	}
	return res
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

// sayingSeen is out with its next step saying which pictures follow.
func sayingSeen(out any, shown, all int) any {
	say := "The picture follows."
	switch {
	case shown < all:
		say = fmt.Sprintf("The first %d of %d pictures follow, in the order listed; open the others by url or path.", shown, all)
	case all > 1:
		say = fmt.Sprintf("The %d pictures follow, in the order listed.", all)
	}
	switch o := out.(type) {
	case spec.ResponsesOutput:
		o.NextStep = strings.TrimSpace(o.NextStep + " " + say)
		return o
	case spec.WaitOutput:
		o.NextStep = strings.TrimSpace(o.NextStep + " " + say)
		return o
	case spec.PostAnswers:
		o.NextStep = strings.TrimSpace(o.NextStep + " " + say)
		return o
	case spec.ReplyFiles:
		o.NextStep = strings.TrimSpace(o.NextStep + " " + say)
		return o
	}
	return out
}
