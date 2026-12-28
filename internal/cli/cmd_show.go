package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/artifactlang"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func cmdShow(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("post", args)
	if err != nil {
		return err
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	qs, err := a.takeQuestions(f)
	if err != nil {
		return err
	}
	if err := c.canAsk(ctx, qs); err != nil {
		return err
	}
	in, warnings, cleanup, err := a.buildShow(ctx, c, f, nil)
	defer cleanup()
	if err != nil {
		return err
	}
	c.withQuestions(&in, qs, f.str("retry-id") == "")
	out, err := c.sendPost(ctx, in, 0)
	if err != nil {
		return err
	}
	warnings = append(warnings, out.Warnings...)
	if !a.JSON {
		for _, w := range warnings {
			fmt.Fprintf(a.errText(), "cadenza: warning: %s\n", w)
		}
		warnings, out.Warnings = nil, nil
	}
	res, err := withWarnings(posted{ShowOutput: out, Next: questionsNext(out)}, warnings)
	if err != nil {
		return err
	}
	return a.print(res)
}

// posted is what `cadenza post` prints: where the post landed and, when it
// asked something (a review, or the options template), what to do next.
type posted struct {
	spec.ShowOutput
	Next string `json:"next,omitempty"`
}

// Only use single identifier words in command hints, including shorter ids from older servers.
func hintID(id string) bool { return safePathPart(id) && id[0] != '-' }

// postNext is waitNext for a post; an earlier post returned again, whose
// question is closed, has nothing to wait for.
func postNext(out spec.ShowOutput) string {
	if !hintID(out.QuestionID) {
		return ""
	}
	if out.QuestionStatus == "" {
		return waitNext(out.QuestionID)
	}
	next := "this is your earlier post again, nothing new was stored; its question " + out.QuestionID + " is already " + out.QuestionStatus
	switch out.QuestionStatus {
	case spec.QuestionAnswered:
		next += ": `cadenza wait " + out.QuestionID + "` prints the answer again"
	case spec.QuestionDismissed:
		next += ": your human closed it without an answer"
	case spec.QuestionReplaced:
		next += ": a newer version or question took its place"
	case spec.QuestionWithdrawn, spec.QuestionOpen:
		// The status alone describes the question.
	default:
		return ""
	}
	return next + ". To post it once more, add --retry-id <new id>"
}

// waitNext tells the agent how to get the answer to question id, if any.
func waitNext(id string) string {
	if !hintID(id) {
		return ""
	}
	return "keep working; run `cadenza wait " + id + "` in the background to get the answer"
}

// buildShow turns flags, files and refs (files already uploaded) into a
// ShowInput, converting and uploading every file first.
func (a *App) buildShow(ctx context.Context, c *client, f *flags, refs []media.FileRef) (spec.ShowInput, []string, func(), error) {
	noop := func() {}
	in := spec.ShowInput{Lang: f.str("lang"), Title: media.Redact(f.str("title")), Summary: media.Redact(f.str("summary")), ThreadID: a.artifactFlag(f),
		NewThread: f.bool("new"), Notify: media.Redact(f.str("notify-title")), Review: f.bool("review"), RetryID: f.str("retry-id")}
	if in.Title == "" {
		return in, nil, noop, kernel.Invalid("--title is required").WithFix(`pass --title "what this is"`)
	}
	if err := c.canSetLanguage(ctx, in.Lang); err != nil {
		return in, nil, noop, err
	}
	name, paths, tmplData, def, err := a.showData(ctx, c, f)
	if err != nil {
		return in, nil, noop, err
	}
	if err := checkSummary(in.Summary); err != nil {
		return in, nil, noop, err
	}
	filePaths := f.pos
	if name == "" && len(filePaths) == 0 && len(refs) == 0 {
		return in, nil, noop, kernel.Invalid("nothing to show").WithFix("pass --template with --data, pages (see cadenza post --help), or one or more files")
	}
	files, warnings, cleanup, err := a.prepareFiles(ctx, c, append(append([]string{}, paths...), filePaths...))
	if err != nil {
		return in, nil, noop, err
	}
	byPath := map[string]prepared{}
	for _, p := range files {
		byPath[p.path] = p
	}
	// Everything that can be refused is, before a file leaves this computer.
	fileText, err := textFiles(filePaths, byPath)
	if err != nil {
		return in, nil, cleanup, err
	}
	if err := slotFiles(paths, byPath); err != nil {
		return in, nil, cleanup, err
	}
	if name != "" {
		slots, err := c.slotRefs(ctx, paths, byPath)
		if err != nil {
			return in, nil, cleanup, err
		}
		replace, version := def.ReplacePaths, def.Version
		if name == template.LayoutName {
			replace, version = template.ReplaceLayoutPaths, template.LayoutVersion
		}
		data, err := replace(tmplData, slots)
		if err != nil {
			return in, nil, cleanup, err
		}
		if data, warnings, err = c.knownAlt(ctx, def, data, warnings); err != nil {
			return in, nil, cleanup, err
		}
		data, warnings = redactData(data, warnings)
		in.Attachments = append(in.Attachments, spec.Attachment{Template: name, Version: version, Data: data})
	}
	addPlainFiles(&in, filePaths, byPath)
	if err := addText(&in, fileText, files); err != nil {
		return in, nil, cleanup, err
	}
	for i := range refs {
		in.Attachments = append(in.Attachments, spec.Attachment{File: &refs[i]})
	}
	if len(in.Attachments) == 0 {
		return in, nil, cleanup, kernel.Invalid("nothing to show besides text").WithFix("add a template or a file")
	}
	if len(in.Attachments) > spec.MaxAttachments {
		return in, nil, cleanup, kernel.Invalid("a post needs 1 to %d attachments, got %d", spec.MaxAttachments, len(in.Attachments)).
			WithFix("run `cadenza post` with fewer files, or split them across posts")
	}
	c.sent = files
	if _, err := c.upload(ctx, files); err != nil {
		return in, nil, cleanup, err
	}
	if in.RetryID == "" {
		in.RetryID = spec.PostRetryID(c.sess.ID, in)
	}
	return in, warnings, cleanup, nil
}

// Older servers silently ignore a language, so check before preparing files.
func (c *client) canSetLanguage(ctx context.Context, lang string) error {
	if lang == "" {
		return nil
	}
	if err := artifactlang.Check(lang); err != nil {
		return err
	}
	v, err := c.version(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(v.Features, spec.FeatureArtifactLang) {
		return kernel.Invalid("this server (%s) is too old to save the artifact language; nothing was sent", v.Server).
			WithFix("omit lang (--lang on the command line) or update the server")
	}
	return nil
}

// showData reads --data and checks it: a filled template when --template names
// one, pages when the data holds them. It returns the attachment's template
// name, the local files the data points at, the data and the definition.
func (a *App) showData(ctx context.Context, c *client, f *flags) (string, []string, json.RawMessage, template.Definition, error) {
	var def template.Definition
	name := f.str("template")
	if name == "" && f.str("data") == "" {
		return "", nil, nil, def, nil
	}
	raw, err := a.readData(f.str("data"))
	if err != nil {
		return "", nil, nil, def, err
	}
	if name == "" {
		if !template.IsLayout(raw) {
			return "", nil, nil, def, kernel.Invalid("--data needs --template, or pages").
				WithFix(`pass --template <name>, or data with "$pages"; see cadenza post --help`)
		}
		res, err := c.checkLayout(ctx, raw)
		if err != nil {
			return "", nil, nil, def, err
		}
		return template.LayoutName, localPaths(res), raw, def, nil
	}
	if template.IsLayout(raw) {
		return "", nil, nil, def, kernel.Invalid("%q can't be used with --template", template.PagesKey).
			WithFix("leave out --template, or fill the template's slots")
	}
	if def, err = c.definition(ctx, name); err != nil {
		return "", nil, nil, def, err
	}
	res, err := def.Validate(raw, template.Local)
	if kernel.Is(err, kernel.KindInvalid) {
		// The server takes the fields of the block versions in use too.
		now := def.WithBlocks(c.blockLookup(ctx))
		if r, e := now.Validate(raw, template.Local); e == nil {
			def, res, err = now, r, nil
		}
	}
	if err != nil {
		return "", nil, nil, def, mcptools.TemplateRefusal(err, c.filled)
	}
	return name, localPaths(res), raw, def, nil
}

// localPaths are the local files filled data names, in order.
func localPaths(res template.Result) []string {
	paths := make([]string, 0, len(res.Paths))
	for _, lf := range res.Paths {
		paths = append(paths, lf.Path)
	}
	return paths
}

// pagesSince is the first server release that shows pages.
const pagesSince = "0.3.5"

// checkLayout checks pages laid out with no template, before anything is
// uploaded. A server from before pages would refuse them only after the
// upload, as an unknown template: it is asked for its version first.
func (c *client) checkLayout(ctx context.Context, raw json.RawMessage) (template.Result, error) {
	l, err := template.ParseLayoutWith(raw, c.blockLookup(ctx))
	if err != nil {
		return template.Result{}, err
	}
	res, err := l.Validate(template.Local)
	if err != nil {
		return template.Result{}, err
	}
	v, err := c.version(ctx)
	if err != nil {
		return template.Result{}, err
	}
	if spec.VersionOlder(v.Server, pagesSince) && !spec.FromCommit(v.Server) {
		server := v.Server
		if !spec.ValidVersion(server) {
			server = "an unknown version"
		}
		return template.Result{}, kernel.Invalid("this server (%s) can't show pages", server).
			WithFix("ask whoever runs the server to upgrade it to %s or newer, or post a template or files", pagesSince)
	}
	return res, nil
}

// definition finds a template: built-ins locally, custom ones from the server.
func (c *client) definition(ctx context.Context, name string) (template.Definition, error) {
	if d, ok := template.Builtin(name); ok {
		return d, nil
	}
	var info spec.TemplateInfo
	if err := c.call(ctx, "template", map[string]string{"name": name}, nil, nil, &info); err != nil {
		return template.Definition{}, err
	}
	c.filled = info
	if info.Kind == "block" {
		b, err := template.StoredBlock(name, info.Definition)
		if err != nil {
			return template.Definition{}, err
		}
		return template.SingleBlock(name, info.Version, func(string) (*template.CustomBlock, int, bool) { return &b, info.Version, true }), nil
	}
	inUse, kept := c.blockLookup(ctx), map[string]*template.CustomBlock{}
	for _, b := range info.Blocks {
		if block, err := template.StoredBlock(b.Name, b.Definition); err == nil {
			kept[b.Name] = &block
		}
	}
	d, err := template.StoredDefinition(info.Definition, func(name string) (*template.CustomBlock, int, bool) {
		if b := kept[name]; b != nil {
			return b, 0, true
		}
		return inUse(name)
	})
	if err != nil {
		return template.Definition{}, err
	}
	d.Version = info.Version
	return d, nil
}

// readData reads --data: inline JSON, @file, or - for stdin.
func (a *App) readData(v string) (json.RawMessage, error) {
	if v == "" {
		return nil, kernel.Invalid("--template needs --data").WithFix(`pass --data '{"slot": …}' or --data @file.json; see cadenza templates <name>`)
	}
	return a.readJSON("--data", v, "check quotes and commas; pass a file with --data @file.json")
}

// readJSON reads the JSON of flag: inline, @file, or - for stdin. fix is for
// text that is not JSON.
func (a *App) readJSON(flag, v, fix string) (json.RawMessage, error) {
	var b []byte
	var err error
	switch {
	case v == "-":
		b, err = io.ReadAll(io.LimitReader(a.Stdin, 1<<20))
	case strings.HasPrefix(v, "@"):
		b, err = os.ReadFile(a.abs(v[1:]))
	default:
		b = []byte(v)
	}
	if err != nil {
		return nil, kernel.Invalid("reading %s: %v", flag, err).WithFix("check the path after %s @", flag)
	}
	if b, err = utf8JSON(flag, b); err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, kernel.Invalid("%s is not valid JSON", flag).WithFix("%s", fix)
	}
	return json.RawMessage(b), nil
}

// redactJSON hides secret-looking text inside template data, keeping it valid JSON.
func redactJSON(data json.RawMessage) json.RawMessage { return media.RedactJSON(data) }

// redactData hides secrets in template data and says so: the agent wrote that
// text and would not see the change otherwise.
func redactData(data json.RawMessage, warnings []string) (json.RawMessage, []string) {
	shown := redactJSON(data)
	if !bytes.Equal(shown, data) {
		warnings = append(warnings, "--data: hid secret-looking text; it shows as [redacted …], so check the post reads right")
	}
	return shown, warnings
}

// retryID makes the same call produce the same id, so retrying is safe. Give
// it the whole input: a field left out is lost when only that field changed.
func retryID(parts ...any) string {
	b, _ := json.Marshal(parts)
	h := sha256.Sum256(b)
	return "cli-" + hex.EncodeToString(h[:12])
}

// withWarnings adds a "warnings" field to an output that encodes as a JSON
// object. Anything else is a programming error: the warnings would be lost.
func withWarnings(v any, warnings []string) (any, error) {
	if len(warnings) == 0 {
		return v, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("add warnings: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return nil, fmt.Errorf("add warnings: %T is not a JSON object, so %d warnings would be lost", v, len(warnings))
	}
	m["warnings"] = warnings
	return m, nil
}

// artifactFlag is --artifact, or the old --thread with a notice.
func (a *App) artifactFlag(f *flags) string {
	artifact := f.str("artifact")
	if artifact == "" && f.str("thread") != "" {
		a.deprecated("--thread", "--artifact")
		artifact = f.str("thread")
	}
	return artifact
}

// checkSummary refuses a summary the server would.
func checkSummary(summary string) error {
	if utf8.RuneCountInString(summary) <= spec.MaxSummary {
		return nil
	}
	return kernel.Invalid("the summary is longer than %d characters", spec.MaxSummary).
		WithFix("shorten it, or put the full text in a Markdown file and post that file too")
}

// slotFiles refuses text files in template slots that need a file.
func slotFiles(paths []string, byPath map[string]prepared) error {
	for _, p := range paths {
		if byPath[p].Inline {
			return kernel.Invalid("%s is text, but a template slot needs a file", p).
				WithFix("put text straight into the slot's JSON instead of a file path")
		}
	}
	return nil
}

// textFiles is the text files among paths as one text. It refuses a source
// that needs a template, and more text than one post holds.
func textFiles(paths []string, byPath map[string]prepared) (string, error) {
	var texts []string
	for _, p := range paths {
		pf := byPath[p]
		switch {
		case pf.Inline && pf.Source == media.SourceText:
			texts = append(texts, pf.Text)
		case pf.Inline:
			return "", kernel.Invalid("%s is a %s source, which needs a template", p, pf.Source).
				WithFix("put it in a template slot: diagrams use {\"mermaid\": \"…\"}, charts take the Vega-Lite spec; e.g. the plan or data-report template")
		}
	}
	text := strings.Join(texts, "\n\n")
	if n := utf8.RuneCountInString(text); n > template.MaxDocumentChars {
		return "", kernel.Invalid("the text is %d characters; one post holds %d", n, template.MaxDocumentChars).WithFix("%s", template.DocumentFix)
	}
	return text, nil
}

// addPlainFiles attaches the uploaded files that need no template.
func addPlainFiles(in *spec.ShowInput, paths []string, byPath map[string]prepared) {
	for _, p := range paths {
		if pf := byPath[p]; !pf.Inline {
			ref := pf.ref()
			in.Attachments = append(in.Attachments, spec.Attachment{File: &ref})
		}
	}
}

// addText adds text files to the summary. With nothing else to show, or
// when the summary can't hold them, they are a note. Both show the pictures
// among files.
func addText(in *spec.ShowInput, text string, files []prepared) error {
	in.Summary, text = nameSentPictures(in.Summary, files), nameSentPictures(text, files)
	if text == "" {
		return nil
	}
	if len(in.Attachments) > 0 {
		summary := text
		if in.Summary != "" {
			summary = in.Summary + "\n\n" + text
		}
		if utf8.RuneCountInString(summary) <= spec.MaxSummary {
			in.Summary = summary
			return nil
		}
	}
	data, err := json.Marshal(map[string]string{"body": text})
	if err != nil {
		return err
	}
	in.Attachments = append(in.Attachments, spec.Attachment{Template: "note", Version: template.BuiltinVersion, Data: data})
	return nil
}

// Ask once per custom name so pictures are uploaded only where the form
// asks for one. A string in an ordinary text field is never a local path.
func (c *client) blockLookup(ctx context.Context) template.BlockLookup {
	cache := map[string]*template.CustomBlock{}
	return func(name string) (*template.CustomBlock, int, bool) {
		if b, ok := cache[name]; ok {
			return b, 0, b != nil
		}
		cache[name] = nil
		var info spec.TemplateInfo
		if err := c.call(ctx, "template", map[string]string{"name": name}, nil, nil, &info); err != nil || info.Kind != "block" {
			return nil, 0, false
		}
		b, err := template.StoredBlock(name, info.Definition)
		if err != nil {
			return nil, 0, false
		}
		cache[name] = &b
		return &b, 0, true
	}
}
