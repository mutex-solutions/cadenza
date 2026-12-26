package cli

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// cmdHosts lists the share hosts.
func cmdHosts(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("hosts", args)
	if err != nil {
		return err
	}
	if err := noArgs(f, "hosts"); err != nil {
		return err
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := cliSharer{c: c}.Hosts(ctx)
	if err != nil {
		return err
	}
	return a.print(out)
}

// cmdShare publishes a copy, or asks the owner to. Exit codes:
// 0 published, 2 waiting for the owner's OK, 3 not found or not allowed.
func cmdShare(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("share", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return kernel.Invalid("share needs one artifact id").WithFix("cadenza share t_… --to <host>")
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	in := mcptools.ShareArgs{Artifact: f.pos[0], To: f.str("to"), ToPerson: f.str("to-person"), Host: f.str("host"), Sync: f.bool("sync"), Reason: f.str("reason")}
	out, err := cliSharer{c: c}.Share(ctx, in)
	if err != nil {
		return a.openFailed(err)
	}
	res := shared{AgentShareOutput: out, Next: shareNext(out)}
	if out.Status == spec.ShareWaiting {
		return a.exit(res, spec.ExitWaiting)
	}
	return a.print(res)
}

// shared is what `cadenza share` prints: where the share stands and, when
// that is not the end of it, what comes next.
type shared struct {
	spec.AgentShareOutput
	Next string `json:"next,omitempty"`
}

func shareNext(out spec.AgentShareOutput) string {
	switch out.Status {
	case spec.ShareWaiting:
		return "your human must OK it; keep working and run `cadenza wait " + out.RequestID + "` in the background"
	case spec.CopyPending:
		return "sent; the person sees it once they accept copies from your human, and nothing tells you whether they did: carry on"
	}
	return ""
}

// waitShared is `cadenza wait pr_…`: 0 allowed (a public link is printed),
// 2 still waiting at the timeout, 3 the owner said no or there is no such
// request.
func (a *App) waitShared(ctx context.Context, c *client, id string, limit time.Duration, forever bool) error {
	out, err := c.waitShare(ctx, id, limit, forever)
	if err != nil {
		return a.openFailed(err)
	}
	switch out.Status {
	case spec.ShareWaiting:
		return a.exit(out, spec.ExitStillOpen)
	case spec.ShareDenied:
		return a.exit(out, spec.ExitDismissed)
	}
	return a.print(out)
}

// waitShare waits until the owner answers publish request id, or limit
// passes unless forever, one held call at a time, retrying transient poll
// failures with the same backoff and cap as wait.
func (c *client) waitShare(ctx context.Context, id string, limit time.Duration, forever bool) (spec.AgentShareOutput, error) {
	deadline := time.Now().Add(limit)
	retry := pollRetry{delay: waitRetryInitial}
	for {
		hold := serverWait
		if !forever {
			hold = min(hold, max(time.Until(deadline), 0))
		}
		q := url.Values{"timeout": {strconv.Itoa(int(hold.Round(time.Second) / time.Second))}}
		var out spec.AgentShareOutput
		if err := c.poll(ctx, "share-wait", id, q, &out, &out.Status); err != nil {
			if rerr := retry.fail(ctx, c.a, "wait poll", err, deadline, !forever); rerr != nil {
				return out, rerr
			}
			continue
		}
		retry.ok()
		if out.Status != spec.ShareWaiting || (!forever && !time.Now().Before(deadline)) {
			return out, nil
		}
	}
}

// cliSharer reaches the sharing calls over HTTP as the CLI's session.
type cliSharer struct{ c *client }

func (s cliSharer) Hosts(ctx context.Context) (spec.AgentHostList, error) {
	var out spec.AgentHostList
	return out, s.c.call(ctx, "hosts", nil, nil, nil, &out)
}

func (s cliSharer) Share(ctx context.Context, in mcptools.ShareArgs) (spec.AgentShareOutput, error) {
	var out spec.AgentShareOutput
	return out, s.c.call(ctx, "share", map[string]string{"id": in.Artifact}, nil, in.Input(), &out)
}
