package mcptools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// Opening an artifact is one flow for `cadenza open`, `cadenza mcp` and the
// server's /api/mcp: find it by id or title, read it if the level or a grant
// allows, else ask the owner (once; repeats merge) and optionally wait for
// the answer. Each side gives it an Opener that reaches the server its way.

// Opener reaches the artifacts as one agent session.
type Opener interface {
	// List is what the session may see exists.
	List(ctx context.Context) (spec.ArtifactList, error)
	// Read is a readable artifact's content; a listed one it may not read is
	// a Forbidden error, a hidden or missing one NotFound.
	Read(ctx context.Context, id string) (spec.ArtifactContent, error)
	// Request asks the owner to read it.
	Request(ctx context.Context, id, reason string) (spec.OpenRequestOutput, error)
	// RequestState waits up to d for the owner to answer the request.
	RequestState(ctx context.Context, requestID string, d time.Duration) (spec.OpenRequestOutput, error)
}

// WaitWithSeconds is how a waiting open says to wait over MCP; the CLI puts
// its own flag there.
const WaitWithSeconds = "with seconds to wait"

// Opened is the result of opening an artifact: its content, or where the
// access request stands.
type Opened struct {
	Status    string                `json:"status"` // spec.OpenReadable, OpenWaiting or OpenExpired
	RequestID string                `json:"request,omitempty"`
	Content   *spec.ArtifactContent `json:"content,omitempty"`
	Next      string                `json:"next,omitempty"`
}

// Open opens ref (an id, or a title) for o, asking the owner for access if
// needed and waiting up to wait for the answer. A denied request, a hidden or
// missing artifact, a mute or the request limit is an error (exit 3 in the CLI).
func Open(ctx context.Context, o Opener, ref, reason string, wait time.Duration) (Opened, error) {
	id, err := resolve(ctx, o, ref)
	if err != nil {
		return Opened{}, err
	}
	c, err := o.Read(ctx, id)
	if err == nil {
		return Opened{Status: spec.OpenReadable, Content: &c}, nil
	}
	if !kernel.Is(err, kernel.KindForbidden) {
		return Opened{}, err
	}
	req, err := o.Request(ctx, id, reason)
	if err != nil {
		return Opened{}, err
	}
	if req.Status == spec.OpenWaiting && wait > 0 {
		if req, err = o.RequestState(ctx, req.RequestID, wait); err != nil {
			return Opened{}, err
		}
	}
	return settle(ctx, o, id, req)
}

// settle turns where a request stands into the result.
func settle(ctx context.Context, o Opener, id string, req spec.OpenRequestOutput) (Opened, error) {
	switch req.Status {
	case spec.OpenReadable:
		c, err := o.Read(ctx, id)
		if err != nil {
			return Opened{}, err
		}
		return Opened{Status: spec.OpenReadable, RequestID: req.RequestID, Content: &c}, nil
	case spec.OpenDenied:
		return Opened{}, kernel.Forbidden("your human said no to reading %s", id).
			WithFix("carry on without it: asking again gets the same answer until your human changes who can read it")
	case spec.OpenExpired:
		return Opened{Status: spec.OpenExpired, RequestID: req.RequestID,
			Next: "nobody answered within 24 hours; open it again to ask again, or carry on without it"}, nil
	}
	return Opened{Status: spec.OpenWaiting, RequestID: req.RequestID,
		Next: fmt.Sprintf("your human was asked; keep working and open %s again later, "+WaitWithSeconds+" for the answer", id)}, nil
}

// resolve finds the artifact ref names: an id as it is, or a title among
// the listed artifacts (exactly, ignoring case, else as part of a title).
// Several matches return the list to choose from.
func resolve(ctx context.Context, o Opener, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", kernel.Invalid("open needs an artifact id or title").WithFix("run `cadenza list` to see what exists")
	}
	if kernel.HasPrefix(ref, "t") {
		return ref, nil
	}
	list, err := o.List(ctx)
	if err != nil {
		return "", err
	}
	matches := MatchTitle(list.Artifacts, ref)
	switch len(matches) {
	case 0:
		return "", kernel.NotFound("no artifact you can see is titled %q", ref).WithFix("run `cadenza list` to see what exists")
	case 1:
		return matches[0].ID, nil
	}
	names := make([]string, len(matches))
	for i, m := range matches {
		names[i] = fmt.Sprintf("%s %q", m.ID, m.Title)
	}
	return "", kernel.Invalid("%q matches %d artifacts: %s", ref, len(matches), strings.Join(names, ", ")).
		WithFix("open one of them by id")
}

// Acknowledgement acknowledges everything an inbox returned: its replies
// up to the cursor and the new versions it told of.
func Acknowledgement(out spec.ResponsesOutput) spec.AckInput {
	in := spec.AckInput{Cursor: out.Cursor}
	for _, u := range out.Updates {
		in.Versions = append(in.Versions, u.ArtifactVersion)
	}
	return in
}

// MaxAckReplies is how many replies one acknowledgement names.
const MaxAckReplies = 200

// PickedUp are the replies a wait on a post hands over: its answers, except
// those another session has.
func PickedUp(out spec.PostAnswers) []string {
	var ids []string
	for _, it := range out.Items {
		if it.Answer != nil && !it.History {
			ids = append(ids, it.Answer.ID)
		}
	}
	return ids
}

// OmitHTML removes rendered copies only where the post also has Markdown.
func OmitHTML(posts []spec.PostView) error {
	for i := range posts {
		p := &posts[i]
		if p.Summary != "" {
			p.SummaryHTML = ""
		}
		for j, a := range p.Attachments {
			if len(a.Data) == 0 {
				continue
			}
			data, err := template.WithoutHTML(a.Data)
			if err != nil {
				return kernel.Internal(err, "open: reading template %q", a.Template)
			}
			p.Attachments[j].Data = data
		}
	}
	return nil
}

// OpenedVersion acknowledges the version of an artifact the agent opened,
// so the inbox tells it of newer ones.
func OpenedVersion(c *spec.ArtifactContent) spec.AckInput {
	return spec.AckInput{Versions: []spec.ArtifactVersion{{ArtifactID: c.Artifact.ID, Version: c.Version}}}
}

// MatchTitle returns the artifacts titled title, ignoring case; with none,
// those whose title contains it.
func MatchTitle(list []spec.ArtifactEntry, title string) []spec.ArtifactEntry {
	want := strings.ToLower(strings.TrimSpace(title))
	var exact, partial []spec.ArtifactEntry
	for _, e := range list {
		got := strings.ToLower(e.Title)
		switch {
		case got == want:
			exact = append(exact, e)
		case strings.Contains(got, want):
			partial = append(partial, e)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}
