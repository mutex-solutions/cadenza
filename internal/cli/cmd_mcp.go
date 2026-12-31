package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// cmdMCP serves the tools on stdin/stdout. The session key is resolved per
// call, so a session id that changes (e.g. after /clear) is picked up. A
// client that names no session gets one for as long as this process runs.
func cmdMCP(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("mcp", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "mcp"); err != nil {
		return err
	}
	if f.bool("remote") {
		return printRemoteMCP(ctx, a, f)
	}
	s := mcptools.NewServer(a.Version)
	mcptools.Register(s, &localBackend{a: a, f: f}, false)
	// Many clients end the program with a signal, not by closing its input.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	s.AddReceivingMiddleware(a.ownSession, stopWith(ctx))
	err = s.Run(ctx, mcptools.Stdio(io.NopCloser(a.Stdin), nopWriteCloser{a.Stdout}))
	if ctx.Err() != nil {
		err = nil // told to stop, and it did
	}
	stop() // a second signal ends it at once
	a.endOwnSession(context.WithoutCancel(ctx))
	return err
}

// nopWriteCloser leaves stdout open when the transport closes.
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// remoteMCP is what a client needs to reach the server's /api/mcp as this
// agent session.
type remoteMCP struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// printRemoteMCP prints the server's /api/mcp address and this session's key.
func printRemoteMCP(ctx context.Context, a *App, f *flags) error {
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out := remoteMCP{URL: strings.TrimRight(c.server, "/") + "/api/mcp", Headers: map[string]string{"Authorization": "Bearer " + c.sessionKey}}
	return json.NewEncoder(jsonText{a.Stdout}).Encode(out)
}

type priorMCPRetry struct{}

// localBackend runs MCP tools through the same code as the CLI commands.
type localBackend struct {
	a *App
	f *flags
}

func (b *localBackend) client(ctx context.Context) (*client, error) {
	c, err := b.a.agentClient(ctx, b.f)
	if err == nil {
		c.within = mcptools.MaxWait
	}
	return c, err
}

func (b *localBackend) Show(ctx context.Context, in mcptools.ShowArgs) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	f := &flags{values: map[string][]string{}, bools: map[string]bool{"new": in.NewThread, "review": in.Review}, pos: in.Files}
	set := func(k, v string) {
		if v != "" {
			f.values[k] = []string{v}
		}
	}
	set("title", in.Title)
	set("summary", in.Summary)
	set("lang", in.Lang)
	set("template", in.Template)
	set("artifact", in.ThreadID)
	set("notify-title", in.NotifyTitle)
	if d := in.DataJSON(); d != nil {
		set("data", string(d))
	}
	if err := c.canAsk(ctx, in.Questions); err != nil {
		return nil, err
	}
	show, warnings, cleanup, err := b.a.buildShow(ctx, c, f, in.FileRefs)
	defer cleanup()
	if err != nil {
		return nil, err
	}
	c.withQuestions(&show, in.Questions, true)
	// Local paths can hold different bytes on the next call and cannot
	// be used remotely. Only portable posts have an old remote identity.
	if len(c.sent) == 0 && len(in.Files) == 0 {
		ctx = context.WithValue(ctx, priorMCPRetry{}, mcptools.RetryID(in))
	}
	out, err := c.sendPost(ctx, show, in.BaseVersion)
	if err != nil {
		return nil, err
	}
	return withWarnings(out, mcptools.ToolWarnings(append(warnings, out.Warnings...)))
}

func (b *localBackend) Withdraw(ctx context.Context, ids []string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.withdraw(ctx, ids)
}

func (b *localBackend) Ask(ctx context.Context, in spec.AskInput) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.canAskThis(ctx, in); err != nil {
		return nil, err
	}
	var out spec.AskOutput
	return out, c.call(ctx, "ask", nil, nil, in, &out)
}

func (b *localBackend) Wait(ctx context.Context, id string, d time.Duration, ready mcptools.Ready) (any, error) {
	c, d, err := b.a.waitClient(ctx, b.f, d, false)
	if err != nil {
		return nil, err
	}
	c.ready = ready
	if strings.HasPrefix(id, spec.PublishRequestPrefix) {
		return c.waitShare(ctx, id, d, false)
	}
	if isPost(id) {
		return c.waitAnswers(ctx, id, d, false)
	}
	return c.waitAnswer(ctx, id, d, false)
}

func (b *localBackend) Responses(ctx context.Context, ready mcptools.Ready) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	c.ready = ready
	return c.responses(ctx, true)
}

func (b *localBackend) Reply(ctx context.Context, id, text string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return mcptools.ReplyAnswer(text), c.call(ctx, "reply", map[string]string{"id": id}, nil, spec.AgentReplyInput{Text: text}, nil)
}

func (b *localBackend) Done(ctx context.Context, threadID, summary string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	id := orDefault(threadID, spec.LatestThread)
	out := spec.DoneOutput{OK: true}
	return out, c.call(ctx, "done", map[string]string{"id": id}, nil, spec.DoneInput{Summary: media.Redact(summary)}, &out)
}

func (b *localBackend) Archive(ctx context.Context, id string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, c.archive(ctx, id)
}

func (b *localBackend) Threads(ctx context.Context) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	var out spec.ThreadList
	return out, c.call(ctx, "threads", nil, nil, nil, &out)
}

func (b *localBackend) Hosts(ctx context.Context) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return cliSharer{c: c}.Hosts(ctx)
}

func (b *localBackend) Share(ctx context.Context, in mcptools.ShareArgs) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return cliSharer{c: c}.Share(ctx, in)
}

func (b *localBackend) List(ctx context.Context) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return newOpener(c, 0, "").List(ctx)
}

// Open reads an artifact, saving its files as `cadenza open` does, or asks
// the owner for it.
func (b *localBackend) Open(ctx context.Context, in mcptools.OpenArgs) (any, error) {
	ask := in.Ask()
	c, wait, err := b.a.openClient(ctx, b.f, ask.Wait)
	if err != nil {
		return nil, err
	}
	ask.Wait, c.within = wait, mcptools.MaxWait
	o := newOpener(c, wait, in.DecisionsBefore)
	res, err := mcptools.OpenFor(ctx, o, ask)
	if err != nil || res.Content == nil {
		return res, err
	}
	return b.a.showOpened(ctx, o, res, in.HTML)
}

func (b *localBackend) Templates(ctx context.Context, name string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	if name != "" {
		var out spec.TemplateInfo
		return out, c.call(ctx, "template", map[string]string{"name": name}, nil, nil, &out)
	}
	var out spec.TemplateList
	return out, c.call(ctx, "templates", nil, nil, nil, &out)
}

func (b *localBackend) MakeTemplate(ctx context.Context, def json.RawMessage) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	var out spec.MakeTemplateOutput
	return out, c.call(ctx, "add-template", nil, nil, spec.MakeTemplateInput{Definition: redactJSON(def)}, &out)
}

func (b *localBackend) Upload(context.Context, []media.FileRef) (any, error) {
	return nil, kernel.Invalid("upload is not needed locally").WithFix(`pass the paths to post as "files"`)
}
