package cli

import (
	"context"
	"net/url"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func cmdPeople(ctx context.Context, a *App, args []string) error {
	return artifactActivity(ctx, a, "people", args)
}

func cmdTrace(ctx context.Context, a *App, args []string) error {
	return artifactActivity(ctx, a, "trace", args)
}

func artifactActivity(ctx context.Context, a *App, name string, args []string) error {
	f, err := parseCommandFlags(name, args)
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return kernel.Invalid("%s needs one artifact", name).WithFix("cadenza %s ID", name)
	}
	var before int64
	if raw := f.str("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			return kernel.Invalid("before needs a positive number").WithFix("use next from cadenza trace ID")
		}
	}
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	var out any
	if name == "people" {
		out, err = c.people(ctx, f.pos[0])
	} else {
		var t spec.Trace
		t, err = c.trace(ctx, f.pos[0], before)
		out = mcptools.ShownTraceOf(t)
	}
	if err != nil {
		return err
	}
	return a.print(out)
}

func (c *client) people(ctx context.Context, id string) (spec.ArtifactPeople, error) {
	var out spec.ArtifactPeople
	err := c.call(ctx, "artifact-people", map[string]string{"id": id}, nil, nil, &out)
	return out, err
}

func (c *client) trace(ctx context.Context, id string, before int64) (spec.Trace, error) {
	q := url.Values{}
	if before != 0 {
		q.Set("before", strconv.FormatInt(before, 10))
	}
	var out spec.Trace
	err := c.call(ctx, "trace", map[string]string{"id": id}, q, nil, &out)
	return out, err
}

func (b *localBackend) People(ctx context.Context, id string) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.people(ctx, id)
}

func (b *localBackend) Trace(ctx context.Context, id string, before int64) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.trace(ctx, id, before)
}
