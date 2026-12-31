package mcptools

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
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
	// Request asks the owner to read it, or with edit to edit it.
	Request(ctx context.Context, id, reason string, edit bool) (spec.OpenRequestOutput, error)
	// RequestState waits up to d for the owner to answer the request.
	RequestState(ctx context.Context, requestID string, d time.Duration) (spec.OpenRequestOutput, error)
}

// WaitWithSeconds is how a waiting open says to wait over MCP; the CLI puts
// its own flag there.
const WaitWithSeconds = "with seconds to wait"

// Opened is the result of opening an artifact: its content, or where the
// access request stands.
type Opened struct {
	Status    string `json:"status"` // spec.OpenReadable, OpenEditable, OpenWaiting or OpenExpired
	RequestID string `json:"request,omitempty"`
	// Drawing lists the shapes of a drawing with the ids the draw tool takes.
	Drawing string                `json:"drawing,omitempty"`
	Content *spec.ArtifactContent `json:"content,omitempty"`
	Next    string                `json:"next,omitempty"`
}

// Ask is what opening an artifact asks for.
type Ask struct {
	Ref    string // an id, or a title
	Reason string
	// Edit asks to add versions to it, not only to read it.
	Edit bool
	Wait time.Duration
}

// OpenFor opens in.Ref (an id, or a title) for o, asking the owner for access
// if needed and waiting up to in.Wait for the answer. With Edit it asks to
// edit the artifact: reading it is not enough then. A denied request, View
// only on a request to edit, a hidden or missing artifact, a mute, the request
// limit or a server from before agents could edit together is an error (exit 3
// in the CLI).
func OpenFor(ctx context.Context, o Opener, in Ask) (Opened, error) {
	if !in.Edit {
		return openToRead(ctx, o, in.Ref, in.Reason, in.Wait)
	}
	id, err := resolve(ctx, o, in.Ref)
	if err != nil {
		return Opened{}, err
	}
	req, err := o.Request(ctx, id, in.Reason, true)
	if err != nil {
		return Opened{}, err
	}
	if req.Wants != spec.WantsEdit {
		return Opened{}, kernel.Forbidden("this server can't let agents edit together yet").
			WithFix("it needs Cadenza 0.3.5 or newer; until then post without --artifact, which starts a new artifact")
	}
	if req.Status == spec.OpenWaiting && in.Wait > 0 {
		if req, err = o.RequestState(ctx, req.RequestID, in.Wait); err != nil {
			return Opened{}, err
		}
	}
	switch req.Status {
	case spec.OpenEditable:
		c, err := o.Read(ctx, id)
		if err != nil {
			return Opened{}, err
		}
		if c.Archived {
			return readable(req.RequestID, c), nil
		}
		next := fmt.Sprintf("you can edit it: build on version %d and post yours with artifact %s", c.Version, hintID(id))
		if c.Version == 0 {
			next = fmt.Sprintf("you can edit it: it has only a question so far; post the first version with artifact %s", hintID(id))
		}
		return Opened{Status: spec.OpenEditable, RequestID: req.RequestID, Content: &c, Next: next}, nil
	case spec.OpenDenied:
		return Opened{}, kernel.Forbidden("your human said no to editing %s", id).
			WithFix("put your changes in an artifact of your own: asking again gets the same answer")
	case spec.OpenReadable:
		return Opened{}, kernel.Forbidden("your human didn't allow editing: you can read %s, not edit it", id).
			WithFix("open it without asking to edit, and put your changes in an artifact of your own")
	}
	return settle(ctx, o, id, req)
}

func openToRead(ctx context.Context, o Opener, ref, reason string, wait time.Duration) (Opened, error) {
	id, err := resolve(ctx, o, ref)
	if err != nil {
		return Opened{}, err
	}
	c, err := o.Read(ctx, id)
	if err == nil {
		return readable("", c), nil
	}
	if !kernel.Is(err, kernel.KindForbidden) {
		return Opened{}, err
	}
	req, err := o.Request(ctx, id, reason, false)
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

// readable is the result for content the session may read. A shared note says
// how its text is saved: can_edit is only about posting versions. An archived
// one says that nothing can be added.
func readable(requestID string, c spec.ArtifactContent) Opened {
	out := Opened{Status: spec.OpenReadable, RequestID: requestID, Content: &c}
	if c.Archived {
		out.Next = "it is archived, so nothing can be added to it; put new work in a new artifact"
	}
	if c.CanSaveNote != nil && *c.CanSaveNote {
		out.Next = fmt.Sprintf("to change this shared note, save its whole text with note-save and version %d; post can't", c.Version)
	}
	return out
}

// settle turns where a request stands into the result.
func settle(ctx context.Context, o Opener, id string, req spec.OpenRequestOutput) (Opened, error) {
	switch req.Status {
	case spec.OpenReadable:
		c, err := o.Read(ctx, id)
		if err != nil {
			return Opened{}, err
		}
		return readable(req.RequestID, c), nil
	case spec.OpenDenied:
		return Opened{}, kernel.Forbidden("your human said no to reading %s", id).
			WithFix("carry on without it: asking again gets the same answer until your human changes who can read it")
	case spec.OpenExpired:
		return Opened{Status: spec.OpenExpired, RequestID: req.RequestID,
			Next: "nobody answered within 24 hours; open it again to ask again, or carry on without it"}, nil
	}
	return Opened{Status: spec.OpenWaiting, RequestID: req.RequestID,
		Next: fmt.Sprintf("your human was asked; keep working and open %s again later, "+WaitWithSeconds+" for the answer", hintID(id))}, nil
}

// hintID is id for a next step, which an agent may put into a command: only
// one word is repeated there.
func hintID(id string) string {
	if !kernel.HintWord(id) {
		return "<id>"
	}
	return id
}

// maxNamedMatches is how many artifacts with a title like the one asked for
// are named.
const maxNamedMatches = 10

// resolve finds the artifact ref names: an id as it is, or a title among
// the listed artifacts (MatchTitle).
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
	names := make([]string, min(len(matches), maxNamedMatches))
	for i, m := range matches[:len(names)] {
		names[i] = fmt.Sprintf("%s %q", m.ID, m.Title)
		if m.Notice != "" {
			names[i] = m.Notice + " " + names[i]
		}
	}
	if more := len(matches) - len(names); more > 0 {
		names = append(names, fmt.Sprintf("and %d more", more))
	}
	return "", kernel.Invalid("%q matches %d artifacts: %s", ref, len(matches), strings.Join(names, ", ")).
		WithFix("open one of them by id")
}

// Acknowledgement acknowledges everything an inbox returned: its replies
// up to the cursor and the new versions it told of.
func Acknowledgement(out spec.ResponsesOutput) spec.AckInput {
	in := spec.AckInput{Cursor: out.Cursor}
	// Files take a while to get. Naming the replies then says when your human
	// took one back meanwhile, which a cursor doesn't.
	hasFiles := func(r spec.Response) bool { return len(r.Files) > 0 }
	if len(out.Items) <= MaxAckRepliesOld && slices.ContainsFunc(out.Items, hasFiles) {
		for i := range out.Items {
			in.ReplyIDs = append(in.ReplyIDs, out.Items[i].ID)
		}
	}
	for _, u := range out.Updates {
		in.Versions = append(in.Versions, u.ArtifactVersion)
	}
	return in
}

// InboxReads is how often one call reads the inbox at most, when a reply was
// taken back before it was picked up.
const InboxReads = 5

// How many replies one acknowledgement names, and how many an older server
// takes.
const (
	MaxAckReplies    = 2000
	MaxAckRepliesOld = 200
)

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

// OpenedVersion acknowledges what an agent opened up to its last post, also
// one that is only a question, so the inbox tells it of newer ones.
func OpenedVersion(c *spec.ArtifactContent) spec.AckInput {
	last := c.Version
	for i := range c.Posts {
		last = max(last, c.Posts[i].Seq)
	}
	return spec.AckInput{Versions: []spec.ArtifactVersion{{ArtifactID: c.Artifact.ID, Version: last}}}
}

// MatchTitle returns the artifacts titled title, ignoring case and how its
// accents were typed; with none, those whose title contains it. With none of
// these either, it looks the same way without accents, as library search does.
func MatchTitle(list []spec.ArtifactEntry, title string) []spec.ArtifactEntry {
	want := searchtext.Lower(strings.TrimSpace(title))
	for _, fold := range []func(string) string{searchtext.Lower, searchtext.Plain} {
		var exact, partial []spec.ArtifactEntry
		for _, e := range list {
			got := fold(e.Title)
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
		if len(partial) > 0 {
			return partial
		}
	}
	return nil
}
