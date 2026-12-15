package cli

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// cmdHosts lists the share hosts (R29).
func cmdHosts(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("hosts", args)
	if err != nil {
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

// cmdShare publishes a copy, or asks the owner to (R29, R41). Exit codes:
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
	in := mcptools.ShareArgs{Artifact: f.pos[0], To: f.str("to"), ToPerson: f.str("to-person"), Host: f.str("host"), Sync: f.bool("sync")}
	out, err := cliSharer{c: c}.Share(ctx, in)
	if err != nil {
		return a.openFailed(err)
	}
	if out.Status == spec.ShareWaiting {
		return a.exit(out, spec.ExitWaiting)
	}
	return a.print(out)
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
