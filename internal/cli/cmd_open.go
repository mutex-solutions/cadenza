package cli

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// openForever is how long `open --wait` with no timeout waits: requests
// expire after a day, so waiting longer could never end otherwise.
const openForever = 24 * time.Hour

// cmdList prints what the session may see exists, marked read or ask.
func cmdList(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("list", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "list"); err != nil {
		return err
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := newOpener(c, 0, "").List(ctx)
	if err != nil {
		return err
	}
	return a.print(out)
}

// cmdOpen reads an artifact, or asks the owner for access to it. Exit
// codes: 0 readable, 2 waiting, 3 not allowed, not found or nobody answered
// in time, 5 unreachable.
func cmdOpen(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("open", args)
	if err != nil {
		return err
	}
	if len(f.pos) == 0 {
		return kernel.Invalid("open needs an artifact id or title").WithFix(`cadenza open t_… [--reason "why you need it"]`)
	}
	wait, err := openWait(f)
	if err != nil {
		return err
	}
	c, wait, err := a.openClient(ctx, f, wait)
	if err != nil {
		return err
	}
	o := newOpener(c, wait, f.str("before"))
	res, err := mcptools.OpenFor(ctx, o, mcptools.Ask{Ref: strings.Join(f.pos, " "), Reason: media.Redact(f.str("reason")),
		Edit: f.bool("edit"), Wait: wait})
	if err != nil {
		return a.openFailed(err)
	}
	if res.Content == nil {
		res.Next = strings.Replace(res.Next, mcptools.WaitWithSeconds, "with --wait", 1)
	}
	if res.Status == spec.OpenExpired {
		return a.exit(res, spec.ExitNotAllowed)
	}
	if res.Content == nil {
		return a.exit(res, spec.ExitWaiting)
	}
	shown, err := a.showOpened(ctx, o, res, f.bool("html"))
	if err != nil {
		return err
	}
	return a.print(shown)
}

// openWait is how long open waits for the owner: --wait with --timeout, or
// until the request expires. A --timeout alone means --wait too.
func openWait(f *flags) (time.Duration, error) {
	if !f.bool("wait") && f.str("timeout") == "" {
		return 0, nil
	}
	limit, forever, err := parseTimeout(f.str("timeout"))
	if forever {
		limit = openForever
	}
	return limit, err
}

// openClient is agentClient, or waitClient for an open that waits.
func (a *App) openClient(ctx context.Context, f *flags, wait time.Duration) (*client, time.Duration, error) {
	if wait > 0 {
		return a.waitClient(ctx, f, wait, false)
	}
	c, err := a.agentClient(ctx, f)
	return c, 0, err
}

// openFailed ends open, share and wait with exit 3, as for something not
// found, when it is not allowed: hidden and missing look the same.
func (a *App) openFailed(err error) error {
	if !kernel.Is(err, kernel.KindForbidden) {
		return err
	}
	a.fail(err)
	return &exitError{code: spec.ExitNotAllowed}
}

// cliOpener reaches artifacts over HTTP as the CLI's session. With a deadline
// a call that finds the server away is made again until then.
type cliOpener struct {
	c        *client
	deadline time.Time
	// before is the decisions_before the agent passed.
	before string
	// canEdit is what the server said about it in the last Read, nil when it
	// said nothing.
	canEdit *bool
}

// newOpener is a cliOpener for an open that waits up to wait, if at all.
func newOpener(c *client, wait time.Duration, before string) *cliOpener {
	if wait <= 0 {
		return &cliOpener{c: c, before: before}
	}
	return &cliOpener{c: c, deadline: time.Now().Add(wait), before: before}
}

func (o *cliOpener) call(ctx context.Context, name string, params map[string]string, query url.Values, in, out any) error {
	call := func() error { return o.c.call(ctx, name, params, query, in, out) }
	if o.deadline.IsZero() {
		return call()
	}
	return o.c.a.untilBack(ctx, "opening", o.deadline, true, call)
}

func (o *cliOpener) List(ctx context.Context) (spec.ArtifactList, error) {
	var out spec.ArtifactList
	return out, o.call(ctx, "artifacts", nil, url.Values{"originals": {"true"}}, nil, &out)
}

func (o *cliOpener) Read(ctx context.Context, id string) (spec.ArtifactContent, error) {
	var out artifactRead
	q := url.Values{"originals": {"true"}}
	if o.before != "" {
		q.Set("decisions_before", o.before)
	}
	err := o.call(ctx, "artifact", map[string]string{"id": id}, q, nil, &out)
	o.canEdit = out.canEdit
	return out.ArtifactContent, err
}

func (o *cliOpener) Request(ctx context.Context, id, reason string, edit bool) (spec.OpenRequestOutput, error) {
	var out spec.OpenRequestOutput
	return out, o.call(ctx, "artifact-request", map[string]string{"id": id}, url.Values{"originals": {"true"}}, spec.OpenRequestInput{Reason: reason, Edit: edit}, &out)
}

// RequestState waits for the owner's answer, one held call at a time,
// retrying transient poll failures with the same backoff and cap as wait.
func (o *cliOpener) RequestState(ctx context.Context, id string, d time.Duration) (spec.OpenRequestOutput, error) {
	deadline := time.Now().Add(d)
	if !o.deadline.IsZero() && o.deadline.Before(deadline) {
		deadline = o.deadline // what the calls before took counts too
	}
	retry := pollRetry{delay: waitRetryInitial}
	for {
		var out spec.OpenRequestOutput
		if err := o.c.poll(ctx, "access-request-wait", id, pollWindow{deadline, true, retry.deleted}, &out, &out.Status); err != nil {
			if rerr := retry.fail(ctx, o.c.a, "open wait poll", err, deadline, true); rerr != nil {
				return out, rerr
			}
			continue
		}
		retry.ok()
		if out.Status != spec.OpenWaiting || !time.Now().Before(deadline) {
			return out, nil
		}
	}
}

// opened is what `cadenza open` prints for a readable artifact: its latest
// version, and where its files were saved.
type opened struct {
	Drawing  string             `json:"drawing,omitempty"`
	Status   string             `json:"status"`
	Artifact spec.ArtifactEntry `json:"artifact"`
	Version  int                `json:"version"`
	Post     *spec.PostView     `json:"post,omitempty"`
	// QuestionPost is a post after that version that is only a question.
	QuestionPost *spec.PostView `json:"question_post,omitempty"`
	Files        []string       `json:"files,omitempty"`
	// CanEdit: `post --artifact <id>` adds a version. Decisions are what
	// your human already answered here: history, not a task.
	CanEdit   *bool           `json:"can_edit,omitempty"`
	Decisions []spec.Decision `json:"decisions,omitempty"`
	// DecisionsBefore gives the earlier ones: open --before.
	DecisionsBefore string `json:"decisions_before,omitempty"`
	Next            string `json:"next,omitempty"`
}

// mayEdit is whether the session may add versions, nil when the server doesn't
// say. One before 0.3.5 never does, not even for the session's own artifact;
// it doesn't name who made a version either. The next ones leave out a no.
func mayEdit(said *bool, posts []spec.PostView) *bool {
	if said == nil && len(posts) > 0 && posts[0].MadeBy != nil {
		return new(bool)
	}
	return said
}

// showOpened saves the latest version's files under
// .cadenza/artifacts/<id>/, then acknowledges the version so the inbox can
// tell of newer ones, and returns what to print. Only then the session knows
// the version: one it could not be given in full was not seen.
func (a *App) showOpened(ctx context.Context, o *cliOpener, res mcptools.Opened, html bool) (opened, error) {
	c, ct := o.c, res.Content
	out := opened{Status: res.Status, Artifact: ct.Artifact, Version: ct.Version, CanEdit: mayEdit(o.canEdit, ct.Posts), Decisions: ct.Decisions, DecisionsBefore: ct.DecisionsBefore, Next: res.Next}
	if len(ct.Posts) == 0 {
		return out, nil
	}
	latest := ct.Posts
	if !html {
		if err := mcptools.OmitHTML(latest); err != nil {
			return out, err
		}
	}
	out.Post = &latest[0]
	if len(latest) > 1 {
		out.QuestionPost = &latest[1]
	}
	dir, err := a.artifactDir(ct.Artifact.ID)
	if err != nil {
		return out, err
	}
	used := map[string]bool{}
	for i := range latest {
		for _, ref := range postFiles(latest[i]) {
			u, err := c.openedFile(ctx, ct.Artifact, ref.SHA256)
			if err != nil {
				return out, err
			}
			p, err := a.download(ctx, u.URL, dir, uniqueName(ref.Name, used))
			if err != nil {
				return out, err
			}
			out.Files = append(out.Files, p)
			if drawingSceneFile(ct.Artifact.Kind, ref) {
				b, err := os.ReadFile(a.abs(p))
				if err != nil {
					return out, err
				}
				out.Drawing = describeDrawing(b, ct.Version, ref.Drawing)
			}
		}
	}
	if ct.Artifact.SharedBy != "" {
		return out, nil
	}
	if err := c.call(ctx, "responses-ack", nil, nil, mcptools.OpenedVersion(ct), nil); err != nil {
		return out, err
	}
	c.rememberVersion(ct.Artifact.ID, ct.Version)
	return out, nil
}

// A shared file belongs to a particular original, not to the caller's
// account. Its hash alone never authorises a download.
func (c *client) openedFile(ctx context.Context, artifact spec.ArtifactEntry, hash string) (spec.FileURL, error) {
	var u spec.FileURL
	route, params := "file-url", map[string]string{"sha256": hash}
	if artifact.SharedBy != "" {
		route = "member-file"
		params["id"] = artifact.ID
	}
	return u, c.call(ctx, route, params, nil, nil, &u)
}

func drawingSceneFile(kind string, ref media.FileRef) bool {
	return kind == spec.KindDrawing && ref.Size <= drawing.MaxScene && strings.HasSuffix(strings.ToLower(ref.Name), ".excalidraw")
}

func describeDrawing(b []byte, v int, p *media.DrawingPictures) string {
	scene, _ := drawing.Read(b)
	n := scene.Count()
	kind := "shapes"
	if n == 1 {
		kind = "shape"
	}
	var w, h float64
	if p != nil && len(p.Box) == 4 {
		w, h = p.Box[2], p.Box[3]
	} else {
		w, h = scene.Dimensions()
	}
	return fmt.Sprintf("drawing · version %d · %d %s · %.0f×%.0f\n%s", v, n, kind, w, h, scene.Short())
}
