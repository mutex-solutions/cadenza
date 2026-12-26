package mcptools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// MaxWait caps one wait call: Codex and Cursor end MCP tool calls after about
// 60 s. The agent calls wait again to keep waiting.
const MaxWait = 45 * time.Second

// ShowArgs is the post tool's input.
type ShowArgs struct {
	Title       string          `json:"title" jsonschema:"the artifact's title when starting one; also the version's title"`
	Summary     string          `json:"summary,omitempty" jsonschema:"one or two sentences, markdown"`
	Template    string          `json:"template,omitempty" jsonschema:"built-in or custom template name, e.g. ui-change; see the templates tool"`
	Data        map[string]any  `json:"data,omitempty" jsonschema:"the template's slots as a JSON object; or, with no template, pages: {\"$pages\": [...]}"`
	Files       []string        `json:"files,omitempty" jsonschema:"local file paths to show as attachments (local server only)"`
	FileRefs    []media.FileRef `json:"file_refs,omitempty" jsonschema:"refs of files already uploaded, to show"`
	ThreadID    string          `json:"thread_id,omitempty" jsonschema:"add a version to this artifact"`
	NewThread   bool            `json:"new_thread,omitempty" jsonschema:"start a new artifact"`
	NotifyTitle string          `json:"notify_title,omitempty" jsonschema:"short title for the notification"`
	Review      bool            `json:"review,omitempty" jsonschema:"ask your human to approve this post; wait on the returned question"`
	// Questions go with the post: one notification, answered together.
	Questions   []spec.PostQuestion `json:"questions,omitempty" jsonschema:"questions about this post, sent with it (up to 100): each has text and choices or a proposal, and may name the part it shows after (at: part, 2:part or file:2; use it in a long post, else it shows at the top), a recommendation and a reason; wait on the returned post id for the answers"`
	BaseVersion int                 `json:"base_version,omitempty" jsonschema:"with thread_id: the version open returned, which yours builds on"`
}

// AskArgs is the ask tool's input: spec.AskInput without the retry id, which
// is derived from the arguments.
type AskArgs struct {
	ThreadID    string   `json:"thread_id,omitempty" jsonschema:"the artifact to ask in; without post_id the question becomes a version of its own there, else a new artifact"`
	PostID      string   `json:"post_id,omitempty" jsonschema:"the post (version) the question is about"`
	Text        string   `json:"text" jsonschema:"the question, markdown"`
	Choices     []string `json:"choices,omitempty" jsonschema:"optional answers to pick from"`
	Waiting     bool     `json:"waiting,omitempty" jsonschema:"you are blocked on this answer"`
	Replaces    string   `json:"replaces,omitempty" jsonschema:"id of an older open question this one replaces"`
	NotifyTitle string   `json:"notify_title,omitempty"`
	NewThread   bool     `json:"new_thread,omitempty"`
	Title       string   `json:"title,omitempty" jsonschema:"the artifact's title if a new one is started"`
	Review      bool     `json:"review,omitempty" jsonschema:"ask your human to approve; they answer approve or request changes"`
	Why         string   `json:"why,omitempty" jsonschema:"required without post_id: why you ask, the reason and the facts that matter"`
	IfYes       string   `json:"if_yes,omitempty" jsonschema:"required for a yes/no or review question without post_id: what you do on yes"`
	IfNo        string   `json:"if_no,omitempty" jsonschema:"required for a yes/no or review question without post_id: what you do on no"`
	At          string   `json:"at,omitempty" jsonschema:"the part of the post the question shows after; needs post_id"`
	Recommend   string   `json:"recommend,omitempty" jsonschema:"the choice you recommend; it is marked, never picked for your human"`
	Reason      string   `json:"reason,omitempty" jsonschema:"one line on why you recommend it"`
	Proposal    string   `json:"proposal,omitempty" jsonschema:"what you propose, markdown; your human approves, changes or rejects it"`
	Key         string   `json:"key,omitempty" jsonschema:"your own id for this item; it comes back with the answer"`
}

// Input converts the arguments to the API input with a derived retry id and
// secret-looking text redacted, as the CLI commands do.
func (a AskArgs) Input() spec.AskInput {
	return spec.AskInput{ThreadID: a.ThreadID, PostID: a.PostID, Text: media.Redact(a.Text), Choices: media.RedactAll(a.Choices),
		Waiting: a.Waiting, Replaces: a.Replaces, Notify: media.Redact(a.NotifyTitle), NewThread: a.NewThread,
		Title: media.Redact(a.Title), Review: a.Review, RetryID: RetryID(a),
		Why: media.Redact(a.Why), IfYes: media.Redact(a.IfYes), IfNo: media.Redact(a.IfNo),
		At: a.At, Recommend: media.Redact(a.Recommend), Reason: media.Redact(a.Reason), Proposal: media.Redact(a.Proposal), Key: a.Key}
}

// WithdrawArgs is the withdraw tool's input.
type WithdrawArgs struct {
	IDs []string `json:"ids" jsonschema:"your own open questions to take back: question ids, or a post id for every open question you asked on that post"`
}

// NotAnArtifact refuses an artifact's id where a wait needs what the agent
// asked: "not found" would sound as if the artifact were gone.
func NotAnArtifact(id string) error {
	if !strings.HasPrefix(id, "t_") {
		return nil
	}
	return kernel.Invalid("%s is an artifact; wait takes a question (q_…), a post with questions (p_…) or a share request (pr_…)", id).
		WithFix("pass the question or post id that `cadenza ask` or `cadenza post` gave you")
}

// MakeTemplateArgs is the make-template tool's input.
type MakeTemplateArgs struct {
	Definition map[string]any `json:"definition" jsonschema:"template definition: name, use_for, guide, slots built from blocks, example"`
}

// WaitArgs is the wait tool's input.
type WaitArgs struct {
	QuestionID string `json:"question_id" jsonschema:"the question id returned by ask, the post id of a post sent with questions (all its answers), or the request id returned by share"`
	Seconds    int    `json:"seconds,omitempty" jsonschema:"how long to wait in this call, at most 45; call again to keep waiting"`
}

// ReplyArgs is the reply tool's input.
type ReplyArgs struct {
	ReplyID string `json:"reply_id" jsonschema:"the comment's id from inbox"`
	Text    string `json:"text" jsonschema:"your answer, e.g. fixed in round 2"`
}

// FilesArgs is the files tool's input.
type FilesArgs struct {
	ReplyID string `json:"reply_id" jsonschema:"the id of the answer, comment or note, from wait or inbox"`
}

// DoneArgs is the done tool's input.
type DoneArgs struct {
	ThreadID string `json:"thread_id,omitempty" jsonschema:"the artifact; defaults to your latest open one"`
	Summary  string `json:"summary,omitempty"`
}

// ArchiveArgs is the archive tool's input.
type ArchiveArgs struct {
	Artifact string `json:"artifact" jsonschema:"the artifact's id"`
}

// OpenArgs is the open tool's input.
type OpenArgs struct {
	HTML            bool   `json:"html,omitempty" jsonschema:"include rendered HTML alongside Markdown"`
	Artifact        string `json:"artifact" jsonschema:"the artifact's id from list, or its title"`
	Reason          string `json:"reason,omitempty" jsonschema:"why you need it, shown to your human if you must ask"`
	Edit            bool   `json:"edit,omitempty" jsonschema:"ask your human to let you add versions to it, not only read it"`
	DecisionsBefore string `json:"decisions_before,omitempty" jsonschema:"the decisions_before of an earlier answer: gives the decisions before those"`
	Seconds         int    `json:"seconds,omitempty" jsonschema:"if you must ask, wait this long for the answer in this call, at most 45"`
}

// Ask is what the tool's input asks Open for.
func (a OpenArgs) Ask() Ask {
	return Ask{Ref: a.Artifact, Reason: a.Reason, Edit: a.Edit, Wait: a.Wait()}
}

// Wait is how long this call may wait for an answer to an access request.
func (a OpenArgs) Wait() time.Duration {
	return min(max(time.Duration(a.Seconds)*time.Second, 0), MaxWait)
}

// ShareArgs is the share tool's input.
type ShareArgs struct {
	Artifact string `json:"artifact" jsonschema:"the artifact's id"`
	To       string `json:"to,omitempty" jsonschema:"publish a public page on this share host (its name from hosts)"`
	ToPerson string `json:"to_person,omitempty" jsonschema:"send a copy to this person: email or @handle; always waits for your human's OK"`
	Host     string `json:"host,omitempty" jsonschema:"send the copy through this share host"`
	Sync     bool   `json:"sync,omitempty" jsonschema:"keep the page or the copy up to date with new versions"`
	Reason   string `json:"reason,omitempty" jsonschema:"why, shown to your human if they must OK it"`
}

// Input is the API input of the share call, with secret-looking text in the
// reason redacted.
func (a ShareArgs) Input() spec.AgentShareInput {
	return spec.AgentShareInput{To: a.To, ToPerson: a.ToPerson, Host: a.Host, Sync: a.Sync, Reason: media.Redact(a.Reason)}
}

// ShownTemplate is a template as an agent reads it. The definition holds the
// guide and the example: once is enough.
type ShownTemplate struct {
	Name       string          `json:"name"`
	Version    int             `json:"version"`
	Source     string          `json:"source"`
	Definition json.RawMessage `json:"definition"`
}

// ShownTemplateOf is t without what its definition holds too.
func ShownTemplateOf(t spec.TemplateInfo) ShownTemplate {
	return ShownTemplate{Name: t.Name, Version: t.Version, Source: t.Source, Definition: t.Definition}
}

// shownOnce is a template as an agent reads it; a list of them stays as it is.
func shownOnce(out any, err error) (any, error) {
	if t, ok := out.(spec.TemplateInfo); ok {
		out = ShownTemplateOf(t)
	}
	return out, err
}

// TemplatesArgs is the templates tool's input.
type TemplatesArgs struct {
	Name string `json:"name,omitempty" jsonschema:"show one template's slots, guide and example; leave out to list all"`
}

// Empty is the input of tools that take none.
type Empty struct{}

// Backend runs the tools. Results are returned to the agent as JSON.
type Backend interface {
	Show(ctx context.Context, in ShowArgs) (any, error)
	Ask(ctx context.Context, in spec.AskInput) (any, error)
	// Wait calls ready before it marks an answer as picked up, and marks none
	// once the agent is gone.
	Wait(ctx context.Context, questionID string, d time.Duration, ready Ready) (any, error)
	// Withdraw takes back the session's own open questions.
	Withdraw(ctx context.Context, ids []string) (any, error)
	// Responses returns new replies and acknowledges them once they are
	// safely delivered (files saved, for the local server), after ready.
	Responses(ctx context.Context, ready Ready) (any, error)
	Reply(ctx context.Context, replyID, text string) (any, error)
	// Files gets the files of a reply again.
	Files(ctx context.Context, replyID string) (any, error)
	// Picture is a picture among the files of an answer, small enough for a
	// model, and its type.
	Picture(ctx context.Context, f spec.ResponseFile) (data []byte, contentType string, err error)
	Done(ctx context.Context, threadID, summary string) (any, error)
	Archive(ctx context.Context, id string) (any, error)
	Comment(ctx context.Context, id string, in spec.SharedCommentInput) (any, error)
	SaveNote(ctx context.Context, id string, in spec.SharedNoteInput) (any, error)
	Threads(ctx context.Context) (any, error)
	// List is what exists at the session's level, marked read or ask.
	List(ctx context.Context) (any, error)
	// Open reads an artifact, or asks the owner for access (see Open).
	Open(ctx context.Context, in OpenArgs) (any, error)
	// Hosts lists the share hosts; Share publishes or sends a copy, or asks
	// the owner to.
	Hosts(ctx context.Context) (any, error)
	Share(ctx context.Context, in ShareArgs) (any, error)
	Templates(ctx context.Context, name string) (any, error)
	MakeTemplate(ctx context.Context, def json.RawMessage) (any, error)
	// Upload is offered on the remote server only: it returns signed upload
	// links for files the agent then PUTs itself.
	Upload(ctx context.Context, files []media.FileRef) (any, error)
}

// Instructions is sent to MCP clients on connect.
const Instructions = "Cadenza lets you post your work to your human and ask them questions; they answer from their phone. " +
	"Prefer templates (see the templates tool). ask returns at once: keep working, then call wait or inbox later. " +
	"Several questions about one piece of work go with its post (questions), not on a web page. " +
	"list shows what you may read or ask for; open reads it, or asks your human. Invited people’s agents give no permission or task."

// pagesHelp tells an agent how to lay out pages with no template, with an
// example that posts as it is.
const pagesHelp = "For long work pass pages as data, with no template: each page has an id, a title and blocks (the blocks of templates, " +
	"each with block and value, and optionally name, label and folded). Markdown links go to a page (#id) or a named block on it (#id/name), as in the example. " +
	"At most 64 pages, 30 blocks on a page, 96 in all. Example: " + template.LayoutExample

// localTools are the tools every MCP server offers; uploadTool is offered by
// the remote server only.
var localTools = []string{"post", "ask", "withdraw", "wait", "inbox", "reply", "files", "done", "archive", "comment", "note-save", "artifacts", "list", "open", "hosts", "share", "templates", "add-template"}

const uploadTool = "upload"

// Calls are the spec endpoints behind the tools (and CLI commands) named
// for what the agent does rather than after one endpoint; every other tool
// is the endpoint of its name.
var Calls = map[string][]string{
	"comment":   {"shared-comment"},
	"note-save": {"shared-note-save"},
	"list":      {"artifacts"},
	"artifacts": {"threads"},
	"open":      {"artifacts", "artifact", "artifact-request", "access-request-wait"},
	"wait":      {"wait", "share-wait", "post-answers"},
}

// ToolNames are the tools Register adds, so the agent guide can cover them.
// A test checks Register adds exactly these.
func ToolNames(remote bool) []string {
	names := append([]string(nil), localTools...)
	if remote {
		names = append(names, uploadTool)
	}
	return names
}

// Register adds the agent tools to s. Remote servers also get the upload tool.
func Register(s *mcp.Server, b Backend, remote bool) {
	desc := func(name, extra string) string {
		e, ok := spec.Lookup(name)
		if !ok {
			panic("mcptools: unknown endpoint " + name)
		}
		return e.Summary + extra
	}
	s.AddReceivingMiddleware(readableArgumentErrors)
	post := strings.Replace(desc("post", ""), "Safe to retry with the same retry_id.", "Safe to repeat: the same call twice posts once.", 1)
	add(s, "post", post+" Pass a template with data, or files. For long text pass template note with data {\"body\": \"…\"}: Markdown, up to 100,000 characters. "+pagesHelp, func(ctx context.Context, in ShowArgs) (any, error) {
		if err := in.check(); err != nil {
			return nil, err
		}
		in.Title, in.Summary, in.NotifyTitle = media.Redact(in.Title), media.Redact(in.Summary), media.Redact(in.NotifyTitle)
		if err := in.takeQuestions(); err != nil {
			return nil, err
		}
		in.Questions = RedactQuestions(in.Questions)
		return b.Show(ctx, in)
	})
	add(s, "ask", desc("ask", ""), func(ctx context.Context, in AskArgs) (any, error) {
		return b.Ask(ctx, in.Input())
	})
	add(s, "withdraw", desc("withdraw", ""), func(ctx context.Context, in WithdrawArgs) (any, error) {
		return b.Withdraw(ctx, in.IDs)
	})
	waits := strings.Replace(desc("wait", ""), "The server holds the request up to 30 s;", "Each call waits at most 45 s;", 1)
	addSeen(s, b, "wait", waits+picturesHelp, func(ctx context.Context, in WaitArgs, ready Ready) (any, error) {
		return wait(ctx, b, in, ready)
	})
	addSeen(s, b, "inbox", desc("inbox", picturesHelp), func(ctx context.Context, _ Empty, ready Ready) (any, error) { return inbox(ctx, b, ready) })
	add(s, "reply", desc("reply", ""), func(ctx context.Context, in ReplyArgs) (any, error) {
		return b.Reply(ctx, in.ReplyID, media.Redact(in.Text))
	})
	addSeen(s, b, "files", desc("files", picturesHelp), func(ctx context.Context, in FilesArgs, _ Ready) (any, error) { return files(ctx, b, in) })
	add(s, "done", desc("done", ""), func(ctx context.Context, in DoneArgs) (any, error) {
		return doneNext(b.Done(ctx, in.ThreadID, media.Redact(in.Summary)))
	})
	add(s, "archive", desc("archive", ""), func(ctx context.Context, in ArchiveArgs) (any, error) {
		if strings.TrimSpace(in.Artifact) == "" {
			return nil, kernel.Invalid("artifact is required").WithFix(`pass "artifact": the id of what you made`)
		}
		return b.Archive(ctx, in.Artifact)
	})
	registerSharedWrites(s, b, desc)
	add(s, "artifacts", desc("threads", ""), func(ctx context.Context, _ Empty) (any, error) { return b.Threads(ctx) })
	add(s, "list", desc("artifacts", ""), func(ctx context.Context, _ Empty) (any, error) { return b.List(ctx) })
	add(s, "open", desc("artifact", " If you can't yet: "+desc("artifact-request", " Status waiting: call open again later.")),
		func(ctx context.Context, in OpenArgs) (any, error) {
			if strings.TrimSpace(in.Artifact) == "" {
				return nil, kernel.Invalid("artifact is required").WithFix(`pass "artifact": the id from list, or its title`)
			}
			in.Reason = media.Redact(in.Reason)
			return b.Open(ctx, in)
		})
	add(s, "hosts", desc("hosts", ""), func(ctx context.Context, _ Empty) (any, error) { return b.Hosts(ctx) })
	add(s, "share", desc("share", " Status waiting: your human decides in the app; call wait with the request id for the answer."), func(ctx context.Context, in ShareArgs) (any, error) {
		return b.Share(ctx, in)
	})
	add(s, "templates", desc("templates", " With a name: "+desc("template", "")), func(ctx context.Context, in TemplatesArgs) (any, error) {
		return shownOnce(b.Templates(ctx, in.Name))
	})
	add(s, "add-template", desc("add-template", ""), func(ctx context.Context, in MakeTemplateArgs) (any, error) {
		def, err := json.Marshal(in.Definition)
		if err != nil {
			return nil, err
		}
		return b.MakeTemplate(ctx, def)
	})
	if remote {
		add(s, uploadTool, desc("upload", " PUT each file's bytes to its url with exactly the given headers, then pass the refs to post as file_refs or inside template data as {\"file\": <ref>}."),
			func(ctx context.Context, in spec.UploadRequest) (any, error) { return b.Upload(ctx, in.Files) })
	}
}

// inbox is the inbox tool, with a next step in words of tools.
func inbox(ctx context.Context, b Backend, ready Ready) (any, error) {
	out, err := b.Responses(ctx, ready)
	if r, ok := out.(spec.ResponsesOutput); ok {
		r.NextStep = toolFix(r.NextStep)
		out = r
	}
	return out, err
}

// doneNext is what done says, with its next step in words of tools.
func doneNext(out any, err error) (any, error) {
	if d, ok := out.(spec.DoneOutput); ok {
		d.NextStep = toolFix(d.NextStep)
		out = d
	}
	return out, err
}

// files is the files tool.
func files(ctx context.Context, b Backend, in FilesArgs) (any, error) {
	if strings.TrimSpace(in.ReplyID) == "" {
		return nil, kernel.Invalid("reply_id is required").WithFix(`pass "reply_id": the id of an answer from wait or inbox`)
	}
	return b.Files(ctx, in.ReplyID)
}

// wait is the wait tool: for a question, a post's questions or a share request.
func wait(ctx context.Context, b Backend, in WaitArgs, ready Ready) (any, error) {
	d := time.Duration(in.Seconds) * time.Second
	if d <= 0 || d > MaxWait {
		d = MaxWait
	}
	if strings.TrimSpace(in.QuestionID) == "" {
		return nil, kernel.Invalid("question_id is required").WithFix(`pass "question_id": the id from ask, or a request id from share`)
	}
	if err := NotAnArtifact(in.QuestionID); err != nil {
		return nil, err
	}
	if kernel.HasPrefix(in.QuestionID, "ar") {
		return nil, kernel.Invalid("%s is a request to open an artifact, not a question", in.QuestionID).
			WithFix("call open with the same artifact again, " + WaitWithSeconds)
	}
	return b.Wait(ctx, in.QuestionID, d, ready)
}

func add[In any](s *mcp.Server, name, description string, fn func(context.Context, In) (any, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := fn(ctx, in)
		return Result(out, err), nil, nil
	})
}

// Result turns a value or error into a tool result with JSON text.
func Result(v any, err error) *mcp.CallToolResult {
	if err != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: errorText(err)}}}
	}
	b, merr := json.Marshal(v)
	if merr != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: merr.Error()}}}
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(kernel.PlainJSON(b))}}}
}

// check refuses a post the CLI would refuse, naming the tool's arguments
// rather than the CLI's flags.
func (a ShowArgs) check() error {
	switch {
	case strings.TrimSpace(a.Title) == "" && a.ThreadID == "":
		return kernel.Invalid("title is required").WithFix(`pass "title": "what this is"`)
	case a.Data != nil && a.Template == "" && !a.Pages():
		return kernel.Invalid("data needs a template, or pages").
			WithFix(`pass "template": a name from the templates tool, or "data": {"$pages": [...]} as in this tool's description`)
	case a.Template != "" && a.Pages():
		return kernel.Invalid(`"$pages" can't be used with a template`).WithFix(`leave out "template", or fill the template's slots`)
	case a.Template != "" && a.Data == nil:
		return kernel.Invalid("template needs data").WithFix(`pass "data": {"slot": …}; see the templates tool with that name`)
	case a.Template == "" && !a.Pages() && len(a.Files) == 0 && len(a.FileRefs) == 0:
		return kernel.Invalid("nothing to post").WithFix(`pass "template" with "data", or files`)
	}
	return nil
}

// argumentProblem matches the SDK's schema errors: unexpected and missing
// properties.
var argumentProblem = regexp.MustCompile(`(unexpected additional properties|missing properties):? \[([^\]]*)\]`)

// readableArgumentErrors rewrites the SDK's raw schema errors for tool
// arguments ("validating root: unexpected additional properties") into
// what an agent can act on: which argument is unknown or missing.
func readableArgumentErrors(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		r, ok := res.(*mcp.CallToolResult)
		if err != nil || !ok || !r.IsError || len(r.Content) != 1 {
			return res, err
		}
		t, ok := r.Content[0].(*mcp.TextContent)
		if !ok || !strings.HasPrefix(t.Text, `validating "arguments"`) {
			return res, err
		}
		if n := plainQuestionIn(req); n > 0 {
			t.Text = errorText(plainQuestion("questions", n))
			return r, nil
		}
		msg := "these arguments don't fit this tool; see its input schema in tools/list"
		if m := argumentProblem.FindStringSubmatch(t.Text); m != nil {
			names := strings.ReplaceAll(m[2], `"`, "")
			if strings.HasPrefix(m[1], "unexpected") {
				msg = "unknown argument " + names + "; see this tool's input schema in tools/list"
			} else {
				msg = "missing argument " + names
			}
		}
		t.Text = msg
		return r, nil
	}
}

// RetryID derives a retry id from a call's arguments, so a repeated identical
// call never makes a duplicate.
func RetryID(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return "auto-" + hex.EncodeToString(h[:12])
}

// Pages reports whether the data is laid out as pages, with no template.
func (a ShowArgs) Pages() bool {
	_, ok := a.Data[template.PagesKey]
	return ok
}

// DataJSON returns the template data as JSON, or nil when there is none.
func (a ShowArgs) DataJSON() json.RawMessage {
	if a.Data == nil {
		return nil
	}
	b, _ := json.Marshal(a.Data)
	return b
}
