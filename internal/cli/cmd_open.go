package cli

import (
	"context"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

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
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := cliOpener{c: c}.List(ctx)
	if err != nil {
		return err
	}
	return a.print(out)
}

// cmdOpen reads an artifact, or asks the owner for access to it. Exit
// codes: 0 readable, 2 waiting, 3 not allowed or not found, 5 unreachable.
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
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	res, err := mcptools.Open(ctx, cliOpener{c: c}, strings.Join(f.pos, " "), media.Redact(f.str("reason")), wait)
	if err != nil {
		return a.openFailed(err)
	}
	if res.Status != spec.OpenReadable {
		return a.exit(res, spec.ExitWaiting)
	}
	shown, err := a.showOpened(ctx, c, res, f.bool("html"))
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

// openFailed ends open, share and wait with exit 3 when what they name is not
// found or not allowed (hidden and missing look the same); other errors as usual.
func (a *App) openFailed(err error) error {
	if !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindForbidden) {
		return err
	}
	a.fail(err)
	return &exitError{code: spec.ExitNotAllowed}
}

// cliOpener reaches artifacts over HTTP as the CLI's session.
type cliOpener struct{ c *client }

func (o cliOpener) List(ctx context.Context) (spec.ArtifactList, error) {
	var out spec.ArtifactList
	return out, o.c.call(ctx, "artifacts", nil, nil, nil, &out)
}

func (o cliOpener) Read(ctx context.Context, id string) (spec.ArtifactContent, error) {
	var out spec.ArtifactContent
	return out, o.c.call(ctx, "artifact", map[string]string{"id": id}, nil, nil, &out)
}

func (o cliOpener) Request(ctx context.Context, id, reason string) (spec.OpenRequestOutput, error) {
	var out spec.OpenRequestOutput
	return out, o.c.call(ctx, "artifact-request", map[string]string{"id": id}, nil, spec.OpenRequestInput{Reason: reason}, &out)
}

// RequestState waits for the owner's answer, one held call at a time,
// retrying transient poll failures with the same backoff and cap as wait.
func (o cliOpener) RequestState(ctx context.Context, id string, d time.Duration) (spec.OpenRequestOutput, error) {
	deadline := time.Now().Add(d)
	retry := pollRetry{delay: waitRetryInitial}
	for {
		hold := min(serverWait, max(time.Until(deadline), 0))
		q := url.Values{"timeout": {strconv.Itoa(int(math.Ceil(hold.Seconds())))}}
		var out spec.OpenRequestOutput
		if err := o.c.poll(ctx, "access-request-wait", id, q, &out, &out.Status); err != nil {
			if !kernel.Is(err, kernel.KindUnavailable) {
				return out, err
			}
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
	Status   string             `json:"status"`
	Artifact spec.ArtifactEntry `json:"artifact"`
	Version  int                `json:"version"`
	Post     *spec.PostView     `json:"post,omitempty"`
	Files    []string           `json:"files,omitempty"`
}

// showOpened saves the latest version's files under
// .cadenza/artifacts/<id>/, then acknowledges the version so the inbox can
// tell of newer ones, and returns what to print.
func (a *App) showOpened(ctx context.Context, c *client, res mcptools.Opened, html bool) (opened, error) {
	ct := res.Content
	out := opened{Status: res.Status, Artifact: ct.Artifact, Version: ct.Version}
	if len(ct.Posts) == 0 {
		return out, nil
	}
	latest := ct.Posts[len(ct.Posts)-1:]
	if !html {
		if err := mcptools.OmitHTML(latest); err != nil {
			return out, err
		}
	}
	out.Post = &latest[0]
	dir, err := a.artifactDir(ct.Artifact.ID)
	if err != nil {
		return out, err
	}
	used := map[string]bool{}
	for _, ref := range postFiles(*out.Post) {
		var u spec.FileURL
		if err := c.call(ctx, "file-url", map[string]string{"sha256": ref.SHA256}, nil, nil, &u); err != nil {
			return out, err
		}
		p, err := a.download(ctx, u.URL, dir, uniqueName(ref.Name, used))
		if err != nil {
			return out, err
		}
		out.Files = append(out.Files, p)
	}
	return out, c.call(ctx, "responses-ack", nil, nil, mcptools.OpenedVersion(ct), nil)
}
