package mcphttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Deps are the services the tools call.
type Deps struct {
	Access  *access.Service
	Library *library.Service
	Files   *files.Service
	Catalog *catalog.Service
	Sharing *sharing.Service
	Bus     *eventlog.Bus
	Version string
	// HoldOpen counts a wait against its account's open calls until leave
	// runs, or refuses it; nil doesn't count.
	HoldOpen func(kernel.OwnerID) (leave func(), err error)
	// AllowWrite counts a write of an agent session against its minute, or
	// refuses it; nil doesn't count.
	AllowWrite func(sessionID string) error
	// AllowAccount counts a call against the minute of the session's account,
	// under the name of the API's endpoint; nil doesn't count.
	AllowAccount func(owner kernel.OwnerID, endpoint string) error
	// StreamContext ends a wait's context when the server stops, too; nil
	// leaves it.
	StreamContext func(context.Context) (ctx context.Context, stop func())
}

type callerKey struct{}

// New returns the /api/mcp handler.
func New(d Deps) http.Handler {
	var calls runningCalls
	decoding := newDecoding()
	s := mcptools.NewServer(d.Version)
	// Stateless gives each request its own SDK session and context. Only
	// the tool definitions are shared, never the authenticated backend.
	mcptools.RegisterFor(s, func(ctx context.Context) mcptools.Backend {
		b, _ := ctx.Value(callerKey{}).(mcptools.Backend)
		return b
	}, true)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true,
		// A proxy on this computer passes on the public host name, which the
		// library would refuse. The app checks host names, and every call needs
		// a session key, which no web page has.
		DisableLocalhostProtection: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		token = strings.TrimSpace(token)
		p, err := d.Access.Authenticate(r.Context(), token)
		if kernel.Is(err, kernel.KindUnavailable) {
			// The key wasn't looked at: a 401 would have the agent drop a good one.
			http.Error(w, unavailable(err), http.StatusServiceUnavailable)
			return
		}
		if err != nil || p.Role != accessdomain.RoleSession {
			w.Header().Set("WWW-Authenticate", `Bearer realm="cadenza"`)
			http.Error(w, sessionAdvice(token, err), http.StatusUnauthorized)
			return
		}
		ctx := r.Context()
		size := 0
		if r.Method == http.MethodPost {
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
			if err != nil {
				http.Error(w, "the request is larger than 4 MB or could not be read", http.StatusRequestEntityTooLarge)
				return
			}
			if kernel.JSONHasNUL(raw) {
				// No store can hold a NUL in text: refuse it here rather
				// than fail deep in a tool.
				http.Error(w, "the request contains a NUL character (\\u0000); remove it from the text", http.StatusBadRequest)
				return
			}
			if !batchFits(raw) {
				http.Error(w, "invalid or oversized batch; send one call per request", http.StatusBadRequest)
				return
			}
			if longID(raw) {
				http.Error(w, "a request id is longer than 1 KB; use a short one, such as a number", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(raw))
			size = len(raw)
			var end func()
			ctx, end = calls.track(ctx, p.SessionID, raw)
			defer end()
		}
		b := counted{&backend{d: d, p: p, key: token, client: ctx, size: size, decoding: decoding}}
		h.ServeHTTP(w, r.WithContext(context.WithValue(ctx, callerKey{}, b)))
	})
}

// unavailable is err without its cause, which may name where the database is.
func unavailable(err error) string {
	var e *kernel.Error
	if !errors.As(err, &e) || e.Fix == "" {
		return "the server can't check the key right now; try again shortly"
	}
	return e.Msg + "; " + e.Fix
}

func sessionAdvice(token string, err error) string {
	var e *kernel.Error
	if strings.HasPrefix(token, accessdomain.PrefixSession) && errors.As(err, &e) && e.Kind == kernel.KindUnauthorized {
		return e.Msg + ". To reconnect, ask your person to run `cadenza mcp --remote` in a new session on a paired machine."
	}
	return "a Cadenza session key is required as a Bearer token"
}

// maxRequest is the largest MCP request read: a show's data stays far below.
const maxRequest = 4 << 20

// backend runs tools as one agent session, calling the services directly.
type backend struct {
	d   Deps
	p   *accessdomain.Principal
	key string
	// client ends when the client hangs up or cancels the call; the library
	// ends a tool's own context for neither.
	client context.Context //nolint:containedctx // a backend serves one request
	// size is the request's, in bytes.
	size     int
	decoding *decoding
}

func (b *backend) actor() library.Actor {
	return library.Actor{Originals: true, Owner: b.p.Owner, SessionID: b.p.SessionID, MachineID: b.p.MachineID, MachineName: b.p.MachineName, Agent: b.p.Agent}
}

func (b *backend) Show(ctx context.Context, in mcptools.ShowArgs) (any, error) {
	if len(in.Files) > 0 {
		return nil, kernel.Invalid("this server cannot read files on your machine").
			WithFix("upload them with the upload tool and pass file_refs")
	}
	show := spec.ShowInput{Lang: in.Lang, ThreadID: in.ThreadID, NewThread: in.NewThread, Title: in.Title, Summary: in.Summary, Notify: in.NotifyTitle,
		Review: in.Review, Questions: in.Questions, BaseVersion: in.BaseVersion}
	name := in.Template
	if in.Pages() {
		name = template.LayoutName
	}
	if name != "" {
		// Pin the same template version that a local client builds into its
		// post. If the template is gone, still allow replay by the old id.
		version := template.LayoutVersion
		if !in.Pages() {
			def, _, err := b.d.Catalog.Lookup(ctx, b.p.Owner, name, 0)
			if err != nil && !kernel.Is(err, kernel.KindNotFound) {
				return nil, err
			}
			version = def.Version
		}
		show.Attachments = append(show.Attachments, spec.Attachment{Template: name, Version: version, Data: media.RedactJSON(in.DataJSON())})
	}
	for i := range in.FileRefs {
		f := in.FileRefs[i]
		show.Attachments = append(show.Attachments, spec.Attachment{File: &f})
	}
	post := specmap.MCPPost(show, b.p.ExternalID, mcptools.RetryID(in))
	out, err := b.d.Library.Show(ctx, b.actor(), post)
	if err != nil {
		return nil, b.templateRefused(ctx, in.Template, err)
	}
	posted := mcptools.PostAnswer(specmap.ShowOutputToSpec(out, b.d.Sharing.PostMentions(ctx, b.actor(), out)))
	posted.Warnings = mcptools.ToolWarnings(posted.Warnings)
	return posted, nil
}

// templateRefused is err of a post with the named template, and says when the
// version it may be made for still waits.
func (b *backend) templateRefused(ctx context.Context, name string, err error) error {
	if name == "" || !kernel.Is(err, kernel.KindInvalid) && !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	info, gerr := b.d.Catalog.Get(ctx, b.p.Owner, name)
	if kernel.Is(gerr, kernel.KindNotFound) {
		return gerr
	}
	return mcptools.TemplateRefusal(err, specmap.TemplateInfoToSpec(info))
}

func (b *backend) Ask(ctx context.Context, in spec.AskInput) (any, error) {
	return specmap.Result(specmap.AskOutputToSpec)(b.d.Library.Ask(ctx, b.actor(), specmap.AskInputFromSpec(in)))
}

// Responses returns and acknowledges new replies; a cloud agent downloads
// any files from the signed links itself. When the owner took one back before
// it was picked up, the inbox is read again.
func (b *backend) Responses(ctx context.Context, ready mcptools.Ready) (any, error) {
	for try := 1; ; try++ {
		out, err := b.d.Library.Responses(ctx, b.actor())
		if err != nil {
			return nil, err
		}
		wire := specmap.ResponsesOutputToSpec(out)
		if len(wire.Items) == 0 && len(wire.Updates) == 0 {
			return wire, nil
		}
		ready(ctx, wire)
		// With the client's context: what nobody listens for any more stays new.
		err = b.acknowledge(b.client, mcptools.Acknowledgement(wire)) //nolint:contextcheck // see client
		if err == nil {
			return wire, nil
		}
		if !kernel.Is(err, kernel.KindNotFound) || try == mcptools.InboxReads {
			return nil, err
		}
	}
}

func (b *backend) Reply(ctx context.Context, id, text string) (any, error) {
	return mcptools.ReplyAnswer(text), b.d.Library.AgentReply(ctx, b.actor(), id, text)
}

func (b *backend) Done(ctx context.Context, threadID, summary string) (any, error) {
	return specmap.Result(specmap.DoneOutputToSpec)(b.d.Library.Done(ctx, b.actor(), threadID, summary))
}

func (b *backend) Archive(ctx context.Context, id string) (any, error) {
	return map[string]bool{"ok": true}, b.d.Library.Archive(ctx, b.actor(), id)
}

func (b *backend) Threads(ctx context.Context) (any, error) {
	return specmap.Result(specmap.ThreadListToSpec)(b.d.Library.AgentThreads(ctx, b.actor()))
}

func (b *backend) List(ctx context.Context) (any, error) {
	return specmap.Result(specmap.ArtifactListToSpec)(b.d.Library.Artifacts(ctx, b.actor()))
}

// Open reads an artifact or asks for it; a cloud agent gets its files by
// signed link itself, so the version it read is acknowledged at once.
func (b *backend) Open(ctx context.Context, in mcptools.OpenArgs) (any, error) {
	o := &opener{b: b, before: in.DecisionsBefore}
	out, err := mcptools.OpenFor(ctx, o, in.Ask())
	if err != nil || out.Content == nil {
		return out, err
	}
	if out.Drawing, err = b.d.Library.DescribeDrawing(ctx, o.read); err != nil {
		return nil, err
	}
	if !in.HTML {
		if err := mcptools.OmitHTML(out.Content.Posts); err != nil {
			return nil, err
		}
	}
	// Keep the full history and request id for existing remote readers.
	shown := struct {
		mcptools.ShownOpen
		RequestID string                `json:"request,omitempty"`
		Content   *spec.ArtifactContent `json:"content"`
	}{out.Shown(), out.RequestID, out.Content}
	if len(out.Content.Posts) == 0 || out.Content.Artifact.SharedBy != "" {
		return shown, nil
	}
	return shown, b.acknowledge(ctx, mcptools.OpenedVersion(out.Content))
}

// opener reaches artifacts through the library as the backend's session.
type opener struct {
	b *backend
	// before is the decisions_before the agent passed.
	before string
	// read is what the last Read gave.
	read library.ArtifactContent
}

func (o *opener) List(ctx context.Context) (spec.ArtifactList, error) {
	return specmap.Result(specmap.ArtifactListToSpec)(o.b.d.Library.Artifacts(ctx, o.b.actor()))
}

func (o *opener) Read(ctx context.Context, id string) (spec.ArtifactContent, error) {
	var err error
	o.read, err = o.b.d.Library.ReadArtifact(ctx, o.b.actor(), id, o.before)
	return specmap.ArtifactContentToSpec(o.read), err
}

func (o *opener) Request(ctx context.Context, id, reason string, edit bool) (spec.OpenRequestOutput, error) {
	if err := o.b.countWrite(); err != nil {
		return spec.OpenRequestOutput{}, err
	}
	return specmap.Result(specmap.OpenRequestOutputToSpec)(o.b.d.Library.RequestAccess(ctx, o.b.actor(), id, reason, edit))
}

func (b *backend) Hosts(ctx context.Context) (any, error) {
	return specmap.Result(specmap.AgentHostListToSpec)(b.d.Sharing.AgentHosts(ctx, b.p.Owner))
}

func (b *backend) Share(ctx context.Context, in mcptools.ShareArgs) (any, error) {
	out, err := b.d.Sharing.AgentShare(ctx, b.actor(), in.Artifact, specmap.AgentShareInputFromSpec(in.Input()))
	return specmap.AgentShareOutputToSpec(out), err
}

func (b *backend) Templates(ctx context.Context, name string) (any, error) {
	if name != "" {
		if err := b.countAccount("template"); err != nil {
			return nil, err
		}
		return specmap.Result(specmap.TemplateInfoToSpec)(b.d.Catalog.Get(ctx, b.p.Owner, name))
	}
	return specmap.Result(specmap.TemplateListToSpec)(b.d.Catalog.List(ctx, b.p.Owner))
}

func (b *backend) MakeTemplate(ctx context.Context, def json.RawMessage) (any, error) {
	if err := b.countAccount("add-template"); err != nil {
		return nil, err
	}
	return specmap.Result(specmap.MakeTemplateOutputToSpec)(b.d.Catalog.Make(ctx, b.p.Owner, catalogdomain.SourceAgent, def))
}

func (b *backend) Upload(ctx context.Context, refs []media.FileRef) (any, error) {
	return specmap.Result(specmap.UploadResponseToSpec)(b.d.Library.AgentPrepareUpload(ctx, b.actor(), refs))
}

func (b *backend) sharedEditor(ctx context.Context, id string) (library.Reach, error) {
	return b.d.Library.Resolve(ctx, library.Caller{Account: b.p.Owner, SessionID: b.p.SessionID,
		MachineID: b.p.MachineID, MachineName: b.p.MachineName, Agent: b.p.Agent}, id, spec.RoleEdit)
}

func (b *backend) Comment(ctx context.Context, id string, in spec.SharedCommentInput) (any, error) {
	x, err := b.sharedEditor(ctx, id)
	if err != nil {
		return nil, err
	}
	reply, err := b.d.Library.SharedComment(ctx, x, in.Text)
	return mcptools.CommentAnswer(spec.SharedCommentOutput{Mentions: &[]spec.MentionResult{}, ReplyID: reply}, in.Text), err
}

func (b *backend) SaveNote(ctx context.Context, id string, in spec.SharedNoteInput) (any, error) {
	x, err := b.sharedEditor(ctx, id)
	if err != nil {
		return nil, err
	}
	return specmap.Result(specmap.NoteSavedToSpec)(b.d.Library.SharedNoteSave(ctx, x, in.BaseVersion, *in.Body))
}

func (b *backend) People(ctx context.Context, id string) (any, error) {
	return specmap.Result(specmap.ArtifactPeopleToSpec)(b.d.Sharing.AgentPeople(ctx, b.actor(), id))
}

func (b *backend) Trace(ctx context.Context, id string, before int64) (any, error) {
	return specmap.Result(specmap.TraceToSpec)(b.d.Sharing.AgentTrace(ctx, b.actor(), id, before, 0))
}

func (b *backend) Draw(ctx context.Context, id string, in spec.DrawInput) (any, error) {
	return specmap.Result(specmap.NoteSavedToSpec)(b.d.Library.Draw(ctx, b.actor(), id, specmap.DrawFromSpec(in)))
}
