package mcphttp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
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
}

type principalKey struct{}

// New returns the /api/mcp handler.
func New(d Deps) http.Handler {
	h := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		p, _ := r.Context().Value(principalKey{}).(*accessdomain.Principal)
		s := mcp.NewServer(&mcp.Implementation{Name: "cadenza", Version: d.Version}, &mcp.ServerOptions{Instructions: mcptools.Instructions})
		mcptools.Register(s, &backend{d: d, p: p}, true)
		return s
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		p, err := d.Access.Authenticate(r.Context(), strings.TrimSpace(token))
		if err != nil || p.Role != accessdomain.RoleSession {
			w.Header().Set("WWW-Authenticate", `Bearer realm="cadenza"`)
			http.Error(w, "a Cadenza session key is required as a Bearer token", http.StatusUnauthorized)
			return
		}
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
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

// maxRequest is the largest MCP request read: a show's data stays far below.
const maxRequest = 4 << 20

// backend runs tools as one agent session, calling the services directly.
type backend struct {
	d Deps
	p *accessdomain.Principal
}

func (b *backend) actor() library.Actor {
	return library.Actor{Owner: b.p.Owner, SessionID: b.p.SessionID, MachineID: b.p.MachineID, MachineName: b.p.MachineName, Agent: b.p.Agent}
}

func (b *backend) Show(ctx context.Context, in mcptools.ShowArgs) (any, error) {
	if len(in.Files) > 0 {
		return nil, kernel.Invalid("this server cannot read files on your machine").
			WithFix("upload them with the upload tool and pass file_refs, or run `cadenza mcp` locally")
	}
	show := spec.ShowInput{ThreadID: in.ThreadID, NewThread: in.NewThread, Title: in.Title, Summary: in.Summary, Notify: in.NotifyTitle,
		Review: in.Review, Questions: in.Questions}
	if in.Template != "" {
		show.Attachments = append(show.Attachments, spec.Attachment{Template: in.Template, Data: media.RedactJSON(in.DataJSON())})
	}
	for i := range in.FileRefs {
		f := in.FileRefs[i]
		show.Attachments = append(show.Attachments, spec.Attachment{File: &f})
	}
	show.RetryID = mcptools.RetryID(in)
	return specmap.Result(specmap.ShowOutputToSpec)(b.d.Library.Show(ctx, b.actor(), specmap.ShowInputFromSpec(show)))
}

func (b *backend) Ask(ctx context.Context, in spec.AskInput) (any, error) {
	return specmap.Result(specmap.AskOutputToSpec)(b.d.Library.Ask(ctx, b.actor(), specmap.AskInputFromSpec(in)))
}

// hold counts a wait against the account's open calls until leave runs.
func (b *backend) hold() (leave func(), err error) {
	if b.d.HoldOpen == nil {
		return func() {}, nil
	}
	return b.d.HoldOpen(b.p.Owner)
}

// Wait checks the question until it changes or d passes, again as soon
// as an event says it changed, and at least every second.
func (b *backend) Wait(ctx context.Context, id string, d time.Duration) (any, error) {
	leave, err := b.hold()
	if err != nil {
		return nil, err
	}
	defer leave()
	deadline := time.Now().Add(d)
	sub := b.subscribe()
	defer sub.close()
	if strings.HasPrefix(id, postPrefix) {
		return b.waitPost(ctx, id, deadline, func(thread string) bool {
			return sub.napFor(ctx, deadline, func(e eventlogdomain.Event) bool {
				return e.Kind == spec.EventQuestionChanged && e.ThreadID == thread
			})
		})
	}
	if strings.HasPrefix(id, spec.PublishRequestPrefix) {
		for {
			out, err := b.d.Sharing.PublishRequestState(ctx, b.actor(), id)
			if err != nil || out.Status != spec.ShareWaiting || !time.Now().Before(deadline) {
				return specmap.AgentShareOutputToSpec(out), err
			}
			if !sub.nap(ctx, deadline, spec.EventPublishDecided, id) {
				return specmap.AgentShareOutputToSpec(out), nil
			}
		}
	}
	for {
		out, err := b.takeAnswer(ctx, id)
		if err != nil || out.Status != spec.QuestionOpen || !time.Now().Before(deadline) {
			return specmap.WaitOutputToSpec(out), err
		}
		if !sub.nap(ctx, deadline, spec.EventQuestionChanged, id) {
			return specmap.WaitOutputToSpec(out), nil
		}
	}
}

// takeAnswer is a question's state; its answer, if any, counts as delivered.
func (b *backend) takeAnswer(ctx context.Context, id string) (library.WaitOutput, error) {
	out, _, err := b.d.Library.QuestionState(ctx, b.actor(), id)
	if err != nil || out.Answer == nil {
		return out, err
	}
	// A cloud agent gets files by signed link itself: delivered now.
	// Taken back at that moment: the question is open again.
	err = b.d.Library.AckReplies(ctx, b.actor(), 0, []string{out.Answer.ID})
	if kernel.Is(err, kernel.KindNotFound) {
		return library.WaitOutput{QuestionID: out.QuestionID, Status: spec.QuestionOpen}, nil
	}
	return out, err
}

// waker wakes a polling wait when an event names what it waits on; without
// a bus it only sleeps.
type waker struct {
	bus *eventlog.Bus
	sub *eventlog.Subscription
}

func (b *backend) subscribe() *waker {
	w := &waker{bus: b.d.Bus}
	if w.bus != nil {
		w.sub = w.bus.Subscribe(64)
	}
	return w
}

func (w *waker) close() {
	if w.sub != nil {
		w.sub.Close()
	}
}

// nap waits up to a second (or until deadline) for an event of kind about
// ref; false when ctx ended.
func (w *waker) nap(ctx context.Context, deadline time.Time, kind, ref string) bool {
	return w.napFor(ctx, deadline, func(e eventlogdomain.Event) bool { return e.Kind == kind && e.RefID == ref })
}

// napFor is nap for the events about says it waits on.
func (w *waker) napFor(ctx context.Context, deadline time.Time, about func(eventlogdomain.Event) bool) bool {
	t := time.NewTimer(min(time.Second, time.Until(deadline)))
	defer t.Stop()
	var events <-chan eventlogdomain.Event
	var lagged <-chan struct{}
	if w.sub != nil {
		events, lagged = w.sub.C, w.sub.Lagged
	}
	for {
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return true
		case <-lagged:
			w.sub.Close()
			w.sub = w.bus.Subscribe(64)
			return true
		case e := <-events:
			if about(e) {
				return true
			}
		}
	}
}

// Responses returns and acknowledges new replies; a cloud agent downloads
// any files from the signed links itself.
func (b *backend) Responses(ctx context.Context) (any, error) {
	out, err := b.d.Library.Responses(ctx, b.actor())
	if err != nil {
		return nil, err
	}
	wire := specmap.ResponsesOutputToSpec(out)
	if len(wire.Items) > 0 || len(wire.Updates) > 0 {
		if err := b.d.Library.Acknowledge(ctx, b.actor(), specmap.AckInputFromSpec(mcptools.Acknowledgement(wire))); err != nil {
			return nil, err
		}
	}
	return wire, nil
}

func (b *backend) Reply(ctx context.Context, id, text string) (any, error) {
	return map[string]bool{"ok": true}, b.d.Library.AgentReply(ctx, b.actor(), id, text)
}

func (b *backend) Done(ctx context.Context, threadID, summary string) (any, error) {
	return specmap.Result(specmap.DoneOutputToSpec)(b.d.Library.Done(ctx, b.actor(), threadID, summary))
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
	out, err := mcptools.Open(ctx, opener{b: b}, in.Artifact, in.Reason, in.Wait())
	if err != nil || out.Content == nil {
		return out, err
	}
	if !in.HTML {
		if err := mcptools.OmitHTML(out.Content.Posts); err != nil {
			return nil, err
		}
	}
	if out.Content.Version == 0 {
		return out, nil
	}
	return out, b.d.Library.Acknowledge(ctx, b.actor(), specmap.AckInputFromSpec(mcptools.OpenedVersion(out.Content)))
}

// opener reaches artifacts through the library as the backend's session.
type opener struct{ b *backend }

func (o opener) List(ctx context.Context) (spec.ArtifactList, error) {
	return specmap.Result(specmap.ArtifactListToSpec)(o.b.d.Library.Artifacts(ctx, o.b.actor()))
}

func (o opener) Read(ctx context.Context, id string) (spec.ArtifactContent, error) {
	return specmap.Result(specmap.ArtifactContentToSpec)(o.b.d.Library.ReadArtifact(ctx, o.b.actor(), id))
}

func (o opener) Request(ctx context.Context, id, reason string) (spec.OpenRequestOutput, error) {
	return specmap.Result(specmap.OpenRequestOutputToSpec)(o.b.d.Library.RequestAccess(ctx, o.b.actor(), id, reason))
}

// RequestState checks the request until the owner answers or d passes,
// again as soon as an event says it was answered.
func (o opener) RequestState(ctx context.Context, id string, d time.Duration) (spec.OpenRequestOutput, error) {
	leave, err := o.b.hold()
	if err != nil {
		return spec.OpenRequestOutput{}, err
	}
	defer leave()
	deadline := time.Now().Add(d)
	sub := o.b.subscribe()
	defer sub.close()
	for {
		out, err := o.b.d.Library.AccessRequestState(ctx, o.b.actor(), id)
		if err != nil || out.Status != spec.OpenWaiting || !time.Now().Before(deadline) {
			return specmap.OpenRequestOutputToSpec(out), err
		}
		if !sub.nap(ctx, deadline, spec.EventAccessDecided, id) {
			return specmap.OpenRequestOutputToSpec(out), nil
		}
	}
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
		return specmap.Result(specmap.TemplateInfoToSpec)(b.d.Catalog.Get(ctx, b.p.Owner, name))
	}
	return specmap.Result(specmap.TemplateListToSpec)(b.d.Catalog.List(ctx, b.p.Owner))
}

func (b *backend) MakeTemplate(ctx context.Context, def json.RawMessage) (any, error) {
	return specmap.Result(specmap.MakeTemplateOutputToSpec)(b.d.Catalog.Make(ctx, b.p.Owner, catalogdomain.SourceAgent, def))
}

func (b *backend) Upload(ctx context.Context, refs []media.FileRef) (any, error) {
	return specmap.Result(specmap.UploadResponseToSpec)(b.d.Library.AgentPrepareUpload(ctx, b.actor(), refs))
}
