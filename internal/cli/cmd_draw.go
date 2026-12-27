package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func cmdDraw(ctx context.Context, a *App, args []string) error {
	f, err := parseCommandFlags("draw", args)
	if err != nil {
		return err
	}
	if len(f.pos) != 3 {
		return kernel.Invalid("draw needs an artifact, version and changes").WithFix("cadenza draw ID VERSION changes.json")
	}
	v, err := strconv.Atoi(f.pos[1])
	if err != nil || v < 1 {
		return kernel.Invalid("use the version from cadenza open ID")
	}
	b, err := a.readData("@" + f.pos[2])
	if err != nil {
		return err
	}
	var in spec.DrawInput
	d := json.NewDecoder(bytes.NewReader(redactJSON(b)))
	d.DisallowUnknownFields()
	if err = d.Decode(&in); err != nil {
		return kernel.Invalid("check add, set and remove: %v", err)
	}
	in.BaseVersion = v
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	out, err := c.draw(ctx, f.pos[0], in)
	if err != nil {
		return err
	}
	return a.print(out)
}

func (c *client) draw(ctx context.Context, id string, in spec.DrawInput) (spec.NoteSaved, error) {
	var out spec.NoteSaved
	v, err := c.version(ctx)
	if err != nil {
		return out, err
	}
	if !slices.Contains(v.Features, spec.FeatureDrawings) {
		return out, kernel.Invalid("this server does not support drawings").WithFix("ask the administrator to update the server")
	}
	err = c.call(ctx, "draw", map[string]string{"id": id}, nil, in, &out)
	if err == nil {
		c.rememberVersion(id, out.Version)
	}
	return out, err
}

func (b *localBackend) Draw(ctx context.Context, id string, in spec.DrawInput) (any, error) {
	c, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	return c.draw(ctx, id, in)
}
