package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func cmdResponses(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("inbox", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "inbox"); err != nil {
		return err
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	if f.bool("peek") {
		a.deprecated("--peek", "--no-ack")
	}
	out, err := c.responses(ctx, !f.bool("no-ack") && !f.bool("peek"))
	if err != nil {
		return err
	}
	return a.print(out)
}

// responses fetches new replies, saves their files, then acknowledges them,
// so nothing is lost if this process dies halfway. A reply whose files this
// computer can't save is still printed and acknowledged; a file that didn't
// come, or is tooBig, leaves all of them for the next time.
// When one was taken back while its files were saved, the inbox is read again.
func (c *client) responses(ctx context.Context, ack bool) (spec.ResponsesOutput, error) {
	for try := 1; ; try++ {
		out, err := c.readInbox(ctx, ack)
		if !errors.Is(err, errTakenBack) {
			return out, err
		}
		if try == mcptools.InboxReads {
			return out, kernel.Unavailable("the inbox changed while it was read").WithFix("run the same command again")
		}
	}
}

// errTakenBack says a reply was gone before it was acknowledged.
var errTakenBack = errors.New("a reply was taken back")

func (c *client) readInbox(ctx context.Context, ack bool) (spec.ResponsesOutput, error) {
	var out spec.ResponsesOutput
	if err := c.call(ctx, "inbox", nil, nil, nil, &out); err != nil {
		return out, err
	}
	var transient, large error
	var files []string
	saved := make([]pickedUp, len(out.Items))
	for i := range out.Items {
		files = append(files, media.SentBy(out.Items[i].From, len(out.Items[i].Files))...)
		if err := saved[i].save(ctx, c, &out.Items[i]); err != nil {
			if isTooBig(err) {
				large = cmp.Or(large, err)
			} else {
				transient = cmp.Or(transient, err)
			}
		}
	}
	if err := cmp.Or(large, transient); err != nil {
		return out, err
	}
	out.NextStep = media.WithFilesStep(out.NextStep, files) // an older server doesn't say it
	if ack && (len(out.Items) > 0 || len(out.Updates) > 0) {
		c.isReady(ctx, out)
		in := mcptools.Acknowledgement(out)
		err := c.acknowledgeUntilBack(ctx, in)
		if kernel.Is(err, kernel.KindInvalid) && len(in.ReplyIDs) > mcptools.MaxAckRepliesOld {
			// An older server takes fewer at once. In parts, some would count as
			// read when another one is gone, so it gets the cursor alone.
			in.ReplyIDs = nil
			err = c.acknowledgeUntilBack(ctx, in)
		}
		if kernel.Is(err, kernel.KindNotFound) && len(in.ReplyIDs) > 0 {
			for _, r := range saved { // which one is gone isn't said
				c.removeTakenBack(ctx, r.id, r.created)
			}
			return out, errTakenBack
		}
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func cmdReply(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("reply", args)
	if err != nil {
		return err
	}
	if len(f.pos) < 2 {
		return kernel.Invalid("reply needs a reply id and text").WithFix(`cadenza reply r_… "fixed in round 2"`)
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	text := media.Redact(strings.Join(f.pos[1:], " "))
	if err := c.call(ctx, "reply", map[string]string{"id": f.pos[0]}, nil, spec.AgentReplyInput{Text: text}, nil); err != nil {
		return err
	}
	return a.print(mcptools.ReplyAnswer(text))
}

func cmdDone(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("done", args)
	if err != nil {
		return err
	}
	if len(f.pos) > 1 {
		return kernel.Invalid("done takes at most one artifact id").WithFix("cadenza done [artifact-id] [--summary S]")
	}
	threadID := a.artifactFlag(f)
	if len(f.pos) == 1 {
		if threadID != "" {
			return kernel.Invalid("give the artifact id once").WithFix("cadenza done [artifact-id] [--summary S]")
		}
		threadID = f.pos[0]
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	id := orDefault(threadID, spec.LatestThread)
	out := spec.DoneOutput{OK: true} // a server before 0.3.5 answers nothing
	if err := c.call(ctx, "done", map[string]string{"id": id}, nil, spec.DoneInput{Summary: media.Redact(f.str("summary"))}, &out); err != nil {
		return err
	}
	return a.print(out)
}

func cmdArchive(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("archive", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 || strings.TrimSpace(f.pos[0]) == "" {
		return kernel.Invalid("archive needs one artifact id").WithFix("cadenza archive <artifact-id>; see `cadenza artifacts`")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	if err := c.archive(ctx, f.pos[0]); err != nil {
		return err
	}
	return a.print(map[string]bool{"ok": true})
}

func (c *client) archive(ctx context.Context, id string) error {
	return c.call(ctx, "archive", map[string]string{"id": id}, nil, nil, nil)
}

func cmdThreads(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("artifacts", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "artifacts"); err != nil {
		return err
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	var out spec.ThreadList
	if err := c.call(ctx, "threads", nil, nil, nil, &out); err != nil {
		return err
	}
	return a.print(out)
}

func cmdTemplates(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("templates", args)
	if err != nil {
		return err
	}
	start, starts := f.str("start"), len(f.all("start")) > 0
	if starts && (len(f.pos) == 0 || strings.TrimSpace(start) == "") {
		return kernel.Invalid("--start needs a template and a file to write").WithFix("cadenza templates web-page --start page.html")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	if len(f.pos) > 0 {
		var out spec.TemplateInfo
		if err := c.call(ctx, "template", map[string]string{"name": f.pos[0]}, nil, nil, &out); err != nil {
			return err
		}
		if starts {
			return a.writeStart(out, start)
		}
		if a.JSON {
			return a.print(mcptools.ShownTemplateOf(out))
		}
		return a.print(out)
	}
	var out spec.TemplateList
	if err := c.call(ctx, "templates", nil, nil, nil, &out); err != nil {
		return err
	}
	return a.print(out)
}

// writeStart writes the page a template's guide starts from to file, so the
// agent needs not type it again. It never writes over a file.
func (a *App) writeStart(t spec.TemplateInfo, file string) error {
	var def struct {
		Guide string `json:"guide"`
	}
	if err := json.Unmarshal(t.Definition, &def); err != nil {
		return err
	}
	_, page, found := strings.Cut(def.Guide, "```html\n")
	page, _, ends := strings.Cut(page, "```")
	if !found || !ends {
		refused := kernel.Invalid("template %s has no page to start from", t.Name)
		if !hintID(t.Name) {
			return refused.WithFix("only web-page has one")
		}
		return refused.WithFix("only web-page has one; `cadenza templates %s` shows this one's slots and example", t.Name)
	}
	out, err := os.OpenFile(a.abs(file), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // the agent names its own file
	if errors.Is(err, fs.ErrExist) {
		return kernel.Invalid("%s exists already; nothing was written", file).WithFix("name a file that doesn't exist yet")
	}
	if err != nil {
		return kernel.Invalid("writing the page: %v", err)
	}
	_, err = out.WriteString(page)
	if err = errors.Join(err, out.Close()); err != nil {
		return kernel.Invalid("writing the page: %v", err)
	}
	word, ok := prepare.QuotePath(a.Self.GOOS, file)
	if !ok {
		word = "<the file>"
	}
	return a.print(map[string]string{"file": file, "next": "write your page between <body> and </body>, then run `cadenza post --title \"…\" -- " + word + "`"})
}

func cmdMakeTemplate(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("add-template", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return kernel.Invalid("add-template needs a JSON file, or - for stdin").WithFix("cadenza add-template ./template.json")
	}
	var b []byte
	if f.pos[0] == "-" {
		b, err = io.ReadAll(io.LimitReader(a.Stdin, 1<<20))
	} else {
		b, err = a.readToSend(f.pos[0])
	}
	if err != nil {
		return notRead(err, "reading the template", "")
	}
	if b, err = utf8JSON("the template", b); err != nil {
		return err
	}
	if !json.Valid(b) {
		return kernel.Invalid("the template is not valid JSON")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(b, &obj) == nil && obj["html"] != nil {
		v, err := c.version(ctx)
		if err != nil {
			return err
		}
		if !slices.Contains(v.Features, spec.FeatureTemplates) {
			return kernel.Invalid("this server is older; ask your human to update")
		}
	}
	var out spec.MakeTemplateOutput
	if err := c.call(ctx, "add-template", nil, nil, spec.MakeTemplateInput{Definition: redactJSON(b)}, &out); err != nil {
		return err
	}
	return a.print(mcptools.TemplateAnswer(out))
}

func cmdVersion(_ context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("version", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "version"); err != nil {
		return err
	}
	return a.print(map[string]string{"cadenza": a.Version})
}

func cmdStatus(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("status", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "status"); err != nil {
		return err
	}
	cfg, mk, err := a.loadConfig(f.str("server"))
	if err != nil {
		return err
	}
	out := map[string]any{"cli": a.Version, "server": cfg.Server, "machine": cfg.MachineName}
	var v spec.Version
	if err := a.do(ctx, cfg.Server, "version", nil, nil, "", nil, &v); err != nil {
		return err
	}
	out["server_version"] = v.Server
	if note := versionNote(a.Version, v); note != "" {
		out["update"] = note
	}
	sessionKey := ""
	sess, err := a.resolveSession(f)
	if err == nil {
		out["agent"], out["agent_session"] = sess.Agent, sess.ID
		sessionKey = a.loadSessionKey(cfg.Server, sess.Agent, sess.ID)
	} else {
		out["agent_session"] = "none: an agent gives --session <id> and --agent-name <name> with every command; a person needs none"
		if a.Getenv(opencodeEnv) != "" {
			out["agent_session"] = "none: run `" + opencodeSetup + "`, then quit OpenCode and start it again"
		}
	}
	// Ask the server one thing, so a computer that was removed hears it here
	// and not on its next post.
	if sessionKey != "" {
		c := &client{a: a, server: cfg.Server, machineKey: mk, sess: sess, sessionKey: sessionKey}
		var usage spec.SessionUsage
		err = c.call(ctx, "session-usage", nil, nil, nil, &usage)
		if err == nil {
			out["usage"] = usage
		} else if kernel.Is(err, kernel.KindNotFound) {
			// Older servers have no usage call for an agent.
			err = c.call(ctx, "templates", nil, nil, nil, nil)
		}
	} else {
		err = a.checkPaired(ctx, cfg.Server, mk)
		if sess.ID != "" {
			out["usage_note"] = "usage shows here after this session's first post"
		}
	}
	if err != nil {
		return err
	}
	return a.print(out)
}

// checkPaired fails when the server no longer takes this computer's key, or
// when something in between, such as a proxy, answers in its place. The
// key can only ask for a session key, so it asks for one without naming a
// session: the server checks the key first, then refuses the request as
// invalid and creates nothing.
func (a *App) checkPaired(ctx context.Context, server, machineKey string) error {
	err := a.do(ctx, server, "session-key", nil, nil, machineKey, spec.SessionKeyInput{}, nil)
	var foreign *foreignAnswer
	if kernel.Is(err, kernel.KindUnauthorized) || kernel.Is(err, kernel.KindUnavailable) || kernel.Is(err, kernel.KindRateLimited) || errors.As(err, &foreign) {
		return err
	}
	return nil
}
